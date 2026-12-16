package main

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// testKey is a publicly known throwaway key (Hardhat account #1). It holds
// no value and is used only to sign transactions against the in-process mock.
const testKey = "59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d"

func testServer(t *testing.T, receiptDelay time.Duration) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(NewServer(Config{
		ChainID:      31337,
		BaseFeeWei:   big.NewInt(1_000_000_000),
		TipWei:       big.NewInt(2_000_000_000),
		ReceiptDelay: receiptDelay,
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testClient(t *testing.T, srv *httptest.Server) *ethclient.Client {
	t.Helper()
	client, err := ethclient.Dial(srv.URL)
	if err != nil {
		t.Fatalf("dial mock: %v", err)
	}
	t.Cleanup(client.Close)
	return client
}

func signTransfer(t *testing.T, nonce uint64, chainID, tip, feeCap *big.Int, value int64) *types.Transaction {
	t.Helper()
	key, err := crypto.HexToECDSA(testKey)
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	to := common.HexToAddress("0x000000000000000000000000000000000000dEaD")
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     nonce,
		GasTipCap: tip,
		GasFeeCap: feeCap,
		Gas:       21_000,
		To:        &to,
		Value:     big.NewInt(value),
	})
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(chainID), key)
	if err != nil {
		t.Fatalf("sign tx: %v", err)
	}
	return signed
}

func waitReceipt(t *testing.T, client *ethclient.Client, hash common.Hash) *types.Receipt {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		receipt, err := client.TransactionReceipt(ctx, hash)
		if err == nil {
			return receipt
		}
		select {
		case <-ctx.Done():
			t.Fatalf("receipt for %s not available: %v", hash.Hex(), err)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// TestServerRPCFlow drives the mock through the same ethclient methods the
// Web3Load EVM adapter uses: chain id, balance, pending nonce, fee
// suggestion, latest header, send, and receipt polling.
func TestServerRPCFlow(t *testing.T) {
	srv := testServer(t, 20*time.Millisecond)
	client := testClient(t, srv)
	ctx := context.Background()
	chainID := big.NewInt(31337)

	gotChainID, err := client.ChainID(ctx)
	if err != nil || gotChainID.Cmp(chainID) != 0 {
		t.Fatalf("ChainID = %v, %v; want 31337", gotChainID, err)
	}
	balance, err := client.BalanceAt(ctx, common.HexToAddress("0x0000000000000000000000000000000000000001"), nil)
	if err != nil || balance.Sign() <= 0 {
		t.Fatalf("BalanceAt = %v, %v; want positive", balance, err)
	}
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress("0x0000000000000000000000000000000000000002"))
	if err != nil || nonce != 0 {
		t.Fatalf("initial PendingNonceAt = %d, %v; want 0", nonce, err)
	}
	tip, err := client.SuggestGasTipCap(ctx)
	if err != nil || tip.Cmp(big.NewInt(2_000_000_000)) != 0 {
		t.Fatalf("SuggestGasTipCap = %v, %v; want 2 gwei", tip, err)
	}
	head, err := client.HeaderByNumber(ctx, nil)
	if err != nil || head.BaseFee == nil || head.BaseFee.Cmp(big.NewInt(1_000_000_000)) != 0 {
		t.Fatalf("latest header base fee = %v, %v; want 1 gwei", head, err)
	}

	feeCap := new(big.Int).Add(tip, new(big.Int).Mul(head.BaseFee, big.NewInt(2)))
	tx := signTransfer(t, 0, chainID, tip, feeCap, 1_000_000_000_000_000)
	if err := client.SendTransaction(ctx, tx); err != nil {
		t.Fatalf("SendTransaction(nonce 0): %v", err)
	}
	receipt := waitReceipt(t, client, tx.Hash())
	if receipt.Status != types.ReceiptStatusSuccessful {
		t.Fatalf("receipt status = %d; want 1", receipt.Status)
	}
	if receipt.GasUsed != 21_000 {
		t.Fatalf("receipt gasUsed = %d; want 21000", receipt.GasUsed)
	}
	if receipt.BlockNumber == nil || receipt.BlockNumber.Sign() == 0 {
		t.Fatalf("receipt block number = %v; want > 0", receipt.BlockNumber)
	}

	key, err := crypto.HexToECDSA(testKey)
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	addr := crypto.PubkeyToAddress(key.PublicKey)
	next, err := client.PendingNonceAt(ctx, addr)
	if err != nil || next != 1 {
		t.Fatalf("PendingNonceAt after one tx = %d, %v; want 1", next, err)
	}

	// Reusing nonce 0 must be rejected with the message Web3Load's
	// nonce manager looks for when deciding to resync.
	replay := signTransfer(t, 0, chainID, tip, feeCap, 2_000_000_000_000_000)
	err = client.SendTransaction(ctx, replay)
	if err == nil || !strings.Contains(err.Error(), "nonce too low") {
		t.Fatalf("SendTransaction(reused nonce) error = %v; want nonce too low", err)
	}

	nextTx := signTransfer(t, 1, chainID, tip, feeCap, 1_000_000_000_000_000)
	if err := client.SendTransaction(ctx, nextTx); err != nil {
		t.Fatalf("SendTransaction(nonce 1): %v", err)
	}
	_ = waitReceipt(t, client, nextTx.Hash())

	// A transaction signed for a different chain must not be accepted.
	foreign := signTransfer(t, 0, big.NewInt(1), tip, feeCap, 1)
	if err := client.SendTransaction(ctx, foreign); err == nil {
		t.Fatal("SendTransaction(chain id 1) succeeded; want rejection")
	}

	// Unknown receipts are JSON null, which ethclient maps to NotFound.
	if _, err := client.TransactionReceipt(ctx, common.HexToHash("0xdeadbeef")); err == nil {
		t.Fatal("TransactionReceipt(unknown hash) succeeded; want not found")
	}
}

func TestBatchAndUnsupportedMethod(t *testing.T) {
	srv := testServer(t, 0)
	body := `[
		{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]},
		{"jsonrpc":"2.0","id":2,"method":"eth_blockNumber","params":[]},
		{"jsonrpc":"2.0","id":3,"method":"eth_accounts","params":[]}
	]`
	resp, err := http.Post(srv.URL, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST batch: %v", err)
	}
	defer resp.Body.Close()
	var out []rpcResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode batch response: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("batch response length = %d; want 3", len(out))
	}
	if string(out[0].Result) != `"0x7a69"` {
		t.Fatalf("eth_chainId result = %s; want 0x7a69", out[0].Result)
	}
	if out[1].Error != nil || len(out[1].Result) == 0 {
		t.Fatalf("eth_blockNumber response = %+v; want a result", out[1])
	}
	if out[2].Error == nil || out[2].Error.Code != -32601 {
		t.Fatalf("eth_accounts error = %+v; want code -32601", out[2].Error)
	}
}

func TestNewServerFillsDefaults(t *testing.T) {
	s := NewServer(Config{})
	if s.cfg.ChainID != defaultChainID || s.cfg.BaseFeeWei == nil || s.cfg.TipWei == nil || s.cfg.BalanceWei == nil {
		t.Fatalf("NewServer(Config{}) did not fill defaults: %+v", s.cfg)
	}
	if s.currentBlock() == 0 {
		t.Fatal("initial block number must be non-zero")
	}
}
