// Command mock-rpc is a small, deterministic EVM JSON-RPC server for
// exercising Web3Load when no real EVM node (Anvil, Hardhat, a testnet) is
// available. It is the engine behind the reproducible local scenario in
// examples/mock_evm_transfer.yaml and the numbers in docs/benchmarks.md.
//
// It is NOT a blockchain and does not execute EVM bytecode. It implements
// only the JSON-RPC surface the Web3Load EVM adapter touches for a native
// transfer scenario:
//
//	eth_chainId, net_version, eth_blockNumber, eth_getBalance,
//	eth_getTransactionCount, eth_getBlockByNumber, eth_maxPriorityFeePerGas,
//	eth_gasPrice, eth_estimateGas, eth_call, eth_sendRawTransaction,
//	eth_getTransactionReceipt
//
// A signed transaction is accepted only if its signature recovers to a
// sender and its nonce is exactly the sender's next expected nonce. Every
// accepted transaction is "mined" after --receipt-delay (0 by default, like
// an automining development node) with status 0x1 and is then reported by
// eth_getTransactionReceipt. That fixed delay is the only simulated part:
// all latency and throughput numbers are measured by Web3Load over real
// loopback HTTP against this server.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	defaultChainID   = 31337 // same chain id Anvil/Hardhat use
	defaultBaseFee   = 1_000_000_000
	defaultTip       = 1_000_000_000
	defaultBalance   = "1000000000000000000000" // 1000 ETH
	defaultGasLimit  = 21_000
	contractGasLimit = 100_000
	maxRequestBytes  = 4 << 20
)

// Config controls the mock chain's fixed parameters.
type Config struct {
	ChainID      int64
	BaseFeeWei   *big.Int
	TipWei       *big.Int
	BalanceWei   *big.Int
	ReceiptDelay time.Duration
}

func defaultConfig() Config {
	balance, _ := new(big.Int).SetString(defaultBalance, 10)
	return Config{
		ChainID:      defaultChainID,
		BaseFeeWei:   big.NewInt(defaultBaseFee),
		TipWei:       big.NewInt(defaultTip),
		BalanceWei:   balance,
		ReceiptDelay: 0,
	}
}

type pendingReceipt struct {
	readyAt time.Time
	receipt rpcReceipt
}

// Server is an http.Handler holding the mock chain state. All state is
// guarded by mu so the server is safe for concurrent Web3Load VUs.
type Server struct {
	cfg Config

	mu        sync.Mutex
	nextNonce map[common.Address]uint64
	receipts  map[common.Hash]pendingReceipt
	block     uint64
}

func NewServer(cfg Config) *Server {
	def := defaultConfig()
	if cfg.ChainID == 0 {
		cfg.ChainID = def.ChainID
	}
	if cfg.BaseFeeWei == nil {
		cfg.BaseFeeWei = def.BaseFeeWei
	}
	if cfg.TipWei == nil {
		cfg.TipWei = def.TipWei
	}
	if cfg.BalanceWei == nil {
		cfg.BalanceWei = def.BalanceWei
	}
	return &Server{
		cfg:       cfg,
		nextNonce: make(map[common.Address]uint64),
		receipts:  make(map[common.Hash]pendingReceipt),
		block:     1,
	}
}

type rpcRequest struct {
	JSONRPC string            `json:"jsonrpc"`
	ID      json.RawMessage   `json:"id"`
	Method  string            `json:"method"`
	Params  []json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcReceipt struct {
	TransactionHash   common.Hash     `json:"transactionHash"`
	TransactionIndex  hexutil.Uint64  `json:"transactionIndex"`
	BlockHash         common.Hash     `json:"blockHash"`
	BlockNumber       hexutil.Uint64  `json:"blockNumber"`
	From              common.Address  `json:"from"`
	To                *common.Address `json:"to"`
	CumulativeGasUsed hexutil.Uint64  `json:"cumulativeGasUsed"`
	GasUsed           hexutil.Uint64  `json:"gasUsed"`
	ContractAddress   *common.Address `json:"contractAddress"`
	Logs              []types.Log     `json:"logs"`
	LogsBloom         types.Bloom     `json:"logsBloom"`
	Status            hexutil.Uint64  `json:"status"`
	EffectiveGasPrice *hexutil.Big    `json:"effectiveGasPrice"`
	Type              hexutil.Uint64  `json:"type"`
}

// rpcHeader carries every field go-ethereum's types.Header.UnmarshalJSON
// marks as required, plus the usual block metadata. Web3Load only reads
// BaseFeePerGas from it (in the EVM adapter's SuggestFees).
type rpcHeader struct {
	Number           hexutil.Uint64   `json:"number"`
	Hash             common.Hash      `json:"hash"`
	ParentHash       common.Hash      `json:"parentHash"`
	Nonce            types.BlockNonce `json:"nonce"`
	Sha3Uncles       common.Hash      `json:"sha3Uncles"`
	LogsBloom        types.Bloom      `json:"logsBloom"`
	TransactionsRoot common.Hash      `json:"transactionsRoot"`
	StateRoot        common.Hash      `json:"stateRoot"`
	ReceiptsRoot     common.Hash      `json:"receiptsRoot"`
	Miner            common.Address   `json:"miner"`
	Difficulty       *hexutil.Big     `json:"difficulty"`
	ExtraData        hexutil.Bytes    `json:"extraData"`
	GasLimit         hexutil.Uint64   `json:"gasLimit"`
	GasUsed          hexutil.Uint64   `json:"gasUsed"`
	Timestamp        hexutil.Uint64   `json:"timestamp"`
	BaseFeePerGas    *hexutil.Big     `json:"baseFeePerGas"`
	MixHash          common.Hash      `json:"mixHash"`
}

// ServeHTTP accepts a single JSON-RPC request or a JSON array batch.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "mock-rpc accepts JSON-RPC over HTTP POST only", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBytes))
	if err != nil {
		http.Error(w, "read request: "+err.Error(), http.StatusBadRequest)
		return
	}
	body = bytes.TrimSpace(body)
	w.Header().Set("Content-Type", "application/json")

	if len(body) > 0 && body[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(body, &batch); err != nil {
			_ = json.NewEncoder(w).Encode(errorResponse(nil, -32700, "parse error: "+err.Error()))
			return
		}
		out := make([]rpcResponse, 0, len(batch))
		for _, req := range batch {
			out = append(out, s.handle(req))
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		_ = json.NewEncoder(w).Encode(errorResponse(nil, -32700, "parse error: "+err.Error()))
		return
	}
	_ = json.NewEncoder(w).Encode(s.handle(req))
}

func errorResponse(id json.RawMessage, code int, message string) rpcResponse {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}}
}

func (s *Server) handle(req rpcRequest) rpcResponse {
	id := req.ID
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	result, rerr := s.dispatch(req.Method, req.Params)
	if rerr != nil {
		return rpcResponse{JSONRPC: "2.0", ID: id, Error: rerr}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return errorResponse(id, -32603, "encode result: "+err.Error())
	}
	if result == nil {
		// A JSON-RPC success with a null result (e.g. a pending receipt)
		// needs "result": null present, not omitted.
		raw = json.RawMessage("null")
	}
	return rpcResponse{JSONRPC: "2.0", ID: id, Result: raw}
}

func (s *Server) dispatch(method string, params []json.RawMessage) (interface{}, *rpcError) {
	switch method {
	case "eth_chainId":
		return hexutil.Uint64(s.cfg.ChainID), nil
	case "net_version":
		return fmt.Sprintf("%d", s.cfg.ChainID), nil
	case "eth_blockNumber":
		return hexutil.Uint64(s.currentBlock()), nil
	case "eth_getBalance":
		if _, err := decodeAddress(params, 0); err != nil {
			return nil, &rpcError{Code: -32602, Message: "eth_getBalance: " + err.Error()}
		}
		return (*hexutil.Big)(s.cfg.BalanceWei), nil
	case "eth_getTransactionCount":
		addr, err := decodeAddress(params, 0)
		if err != nil {
			return nil, &rpcError{Code: -32602, Message: "eth_getTransactionCount: " + err.Error()}
		}
		s.mu.Lock()
		nonce := s.nextNonce[addr]
		s.mu.Unlock()
		return hexutil.Uint64(nonce), nil
	case "eth_getBlockByNumber":
		return s.header(), nil
	case "eth_maxPriorityFeePerGas":
		return (*hexutil.Big)(s.cfg.TipWei), nil
	case "eth_gasPrice":
		price := new(big.Int).Add(s.cfg.BaseFeeWei, s.cfg.TipWei)
		return (*hexutil.Big)(price), nil
	case "eth_estimateGas":
		if len(params) > 0 {
			var call struct {
				Data hexutil.Bytes `json:"data"`
			}
			if err := json.Unmarshal(params[0], &call); err == nil && len(call.Data) > 0 {
				return hexutil.Uint64(contractGasLimit), nil
			}
		}
		return hexutil.Uint64(defaultGasLimit), nil
	case "eth_call":
		return hexutil.Bytes{}, nil
	case "eth_sendRawTransaction":
		if len(params) < 1 {
			return nil, &rpcError{Code: -32602, Message: "eth_sendRawTransaction: missing raw transaction"}
		}
		var rawHex string
		if err := json.Unmarshal(params[0], &rawHex); err != nil {
			return nil, &rpcError{Code: -32602, Message: "eth_sendRawTransaction: params[0] must be a hex string"}
		}
		return s.sendRawTransaction(rawHex)
	case "eth_getTransactionReceipt":
		if len(params) < 1 {
			return nil, &rpcError{Code: -32602, Message: "eth_getTransactionReceipt: missing hash"}
		}
		var hash common.Hash
		if err := json.Unmarshal(params[0], &hash); err != nil {
			return nil, &rpcError{Code: -32602, Message: "eth_getTransactionReceipt: " + err.Error()}
		}
		s.mu.Lock()
		pending, ok := s.receipts[hash]
		s.mu.Unlock()
		if !ok || time.Now().Before(pending.readyAt) {
			return nil, nil // JSON null: not mined yet
		}
		return pending.receipt, nil
	default:
		return nil, &rpcError{Code: -32601, Message: fmt.Sprintf("mock-rpc does not implement %q", method)}
	}
}

func decodeAddress(params []json.RawMessage, idx int) (common.Address, error) {
	if len(params) <= idx {
		return common.Address{}, errors.New("missing address parameter")
	}
	var addr common.Address
	if err := json.Unmarshal(params[idx], &addr); err != nil {
		return common.Address{}, fmt.Errorf("invalid address: %w", err)
	}
	return addr, nil
}

func (s *Server) currentBlock() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.block
}

func (s *Server) header() rpcHeader {
	s.mu.Lock()
	block := s.block
	s.mu.Unlock()
	now := uint64(time.Now().Unix())
	zero := new(big.Int)
	blockHash := crypto.Keccak256Hash([]byte(fmt.Sprintf("web3load-mock-block-%d", block)))
	return rpcHeader{
		Number:           hexutil.Uint64(block),
		Hash:             blockHash,
		ParentHash:       crypto.Keccak256Hash([]byte(fmt.Sprintf("web3load-mock-block-%d", block-1))),
		Sha3Uncles:       common.HexToHash("0x1dcc4de8dec75d7aab85b567b6ccd41ad312451b948a7413f0a142fd40d49347"),
		TransactionsRoot: types.EmptyRootHash,
		StateRoot:        types.EmptyRootHash,
		ReceiptsRoot:     types.EmptyRootHash,
		Miner:            common.Address{},
		Difficulty:       (*hexutil.Big)(zero),
		ExtraData:        hexutil.Bytes{},
		GasLimit:         hexutil.Uint64(30_000_000),
		GasUsed:          hexutil.Uint64(0),
		Timestamp:        hexutil.Uint64(now),
		BaseFeePerGas:    (*hexutil.Big)(s.cfg.BaseFeeWei),
		MixHash:          common.Hash{},
	}
}

func (s *Server) sendRawTransaction(rawHex string) (interface{}, *rpcError) {
	raw, err := hexutil.Decode(rawHex)
	if err != nil {
		return nil, &rpcError{Code: -32602, Message: "eth_sendRawTransaction: invalid hex: " + err.Error()}
	}
	tx := new(types.Transaction)
	if err := tx.UnmarshalBinary(raw); err != nil {
		return nil, &rpcError{Code: -32000, Message: "invalid transaction: " + err.Error()}
	}
	signer := types.LatestSignerForChainID(big.NewInt(s.cfg.ChainID))
	from, err := types.Sender(signer, tx)
	if err != nil {
		return nil, &rpcError{Code: -32000, Message: "invalid transaction signature: " + err.Error()}
	}
	hash := tx.Hash()

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.receipts[hash]; exists {
		return nil, &rpcError{Code: -32000, Message: "already known"}
	}
	expected := s.nextNonce[from]
	switch {
	case tx.Nonce() < expected:
		return nil, &rpcError{Code: -32000, Message: "nonce too low"}
	case tx.Nonce() > expected:
		return nil, &rpcError{Code: -32000, Message: "nonce too high"}
	}
	s.nextNonce[from] = expected + 1
	s.block++
	blockNum := s.block
	blockHash := crypto.Keccak256Hash(hash.Bytes(), new(big.Int).SetUint64(blockNum).Bytes())

	gasUsed := uint64(defaultGasLimit)
	if len(tx.Data()) > 0 {
		gasUsed = contractGasLimit
	}
	effectiveGasPrice := new(big.Int).Add(s.cfg.BaseFeeWei, s.cfg.TipWei)
	receipt := rpcReceipt{
		TransactionHash:   hash,
		TransactionIndex:  hexutil.Uint64(0),
		BlockHash:         blockHash,
		BlockNumber:       hexutil.Uint64(blockNum),
		From:              from,
		To:                tx.To(),
		CumulativeGasUsed: hexutil.Uint64(gasUsed),
		GasUsed:           hexutil.Uint64(gasUsed),
		ContractAddress:   nil,
		Logs:              []types.Log{},
		LogsBloom:         types.Bloom{},
		Status:            hexutil.Uint64(1), // 0x1: success. The mock never reverts.
		EffectiveGasPrice: (*hexutil.Big)(effectiveGasPrice),
		Type:              hexutil.Uint64(tx.Type()),
	}
	s.receipts[hash] = pendingReceipt{
		readyAt: time.Now().Add(s.cfg.ReceiptDelay),
		receipt: receipt,
	}
	return hash.Hex(), nil
}

func main() {
	var (
		addr         string
		chainID      int64
		baseFeeWei   int64
		tipWei       int64
		receiptDelay time.Duration
	)
	flag.StringVar(&addr, "addr", "127.0.0.1:8545", "listen address")
	flag.Int64Var(&chainID, "chain-id", defaultChainID, "chain id reported by eth_chainId")
	flag.Int64Var(&baseFeeWei, "base-fee-wei", defaultBaseFee, "base fee per gas in the latest block, in wei")
	flag.Int64Var(&tipWei, "tip-wei", defaultTip, "priority fee per gas reported by eth_maxPriorityFeePerGas, in wei")
	flag.DurationVar(&receiptDelay, "receipt-delay", 0, "time a transaction stays pending before its receipt becomes available (0 = mine immediately, like an automining dev node)")
	flag.Parse()

	if baseFeeWei < 0 || tipWei < 0 {
		log.Fatal("mock-rpc: --base-fee-wei and --tip-wei must be non-negative")
	}
	if receiptDelay < 0 {
		log.Fatal("mock-rpc: --receipt-delay must be non-negative")
	}

	srv := NewServer(Config{
		ChainID:      chainID,
		BaseFeeWei:   big.NewInt(baseFeeWei),
		TipWei:       big.NewInt(tipWei),
		ReceiptDelay: receiptDelay,
	})
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("mock-rpc: listen on %s: %v", addr, err)
	}
	httpSrv := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Printf("mock-rpc listening on http://%s (chain id %d, base fee %d wei, tip %d wei, receipt delay %s)",
		ln.Addr(), chainID, baseFeeWei, tipWei, receiptDelay)
	log.Printf("mock-rpc is a deterministic development stand-in: it does not execute EVM bytecode and never produces reverted transactions")
	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("mock-rpc: serve: %v", err)
	}
}
