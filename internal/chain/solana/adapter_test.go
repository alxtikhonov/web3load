package solana

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/gagliardetto/solana-go"
	"github.com/gagliardetto/solana-go/rpc"
)

func TestTransfer(t *testing.T) {
	key, err := sdk.NewRandomPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	recipient := sdk.PublicKey{7}
	blockhash := sdk.Hash{2}
	genesis := sdk.Hash{3}

	for _, test := range []struct {
		name         string
		dryRun       bool
		wait         bool
		rejected     bool
		onChainError bool
	}{
		{name: "dry run", dryRun: true, wait: true},
		{name: "submit without confirmation"},
		{name: "confirmed", wait: true},
		{name: "failed on chain", wait: true, onChainError: true},
		{name: "ambiguous submission", rejected: true, wait: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var submissions, polls atomic.Int32
			server := mockRPC(t, func(method string, params []json.RawMessage) any {
				switch method {
				case "getGenesisHash":
					return genesis.String()
				case "getLatestBlockhash":
					return map[string]any{"value": map[string]any{"blockhash": blockhash.String(), "lastValidBlockHeight": 100}}
				case "sendTransaction":
					submissions.Add(1)
					if test.rejected {
						return &rpcFailure{code: -32000, message: "RPC rejected the submission"}
					}
					return checkTransfer(t, params, key.PublicKey(), recipient, blockhash)
				case "getSignatureStatuses":
					polls.Add(1)
					var transactionError any
					if test.onChainError {
						transactionError = "InstructionError"
					}
					return map[string]any{"value": []any{map[string]any{"confirmationStatus": "confirmed", "err": transactionError}}}
				default:
					t.Errorf("unexpected RPC method: %s", method)
					return nil
				}
			})
			adapter, err := Dial(context.Background(), server.URL, genesis.String())
			if err != nil {
				t.Fatal(err)
			}
			defer adapter.Close()

			got, err := adapter.Transfer(context.Background(), key, recipient, 1_000_000, test.wait, test.dryRun)
			if (err != nil) != test.rejected {
				t.Fatalf("submission error = %v, want error: %v", err, test.rejected)
			}
			if _, err := sdk.SignatureFromBase58(got.Signature); err != nil {
				t.Fatalf("expected local signature, got %q: %v", got.Signature, err)
			}
			if gotRevert := got.RevertReason != ""; gotRevert != test.onChainError {
				t.Fatalf("revert reason = %q", got.RevertReason)
			}
			switch {
			case test.dryRun && (submissions.Load() != 0 || polls.Load() != 0):
				t.Fatal("dry run sent or polled a transaction")
			case !test.dryRun && submissions.Load() != 1:
				t.Fatalf("submissions = %d, want 1", submissions.Load())
			case test.wait && !test.dryRun && !test.rejected && polls.Load() != 1:
				t.Fatalf("polls = %d, want 1", polls.Load())
			case (!test.wait || test.rejected) && polls.Load() != 0:
				t.Fatalf("unexpected status polling: %d", polls.Load())
			}
		})
	}

	t.Run("identical transfers have distinct signatures", func(t *testing.T) {
		first, err := signTransfer(key, recipient, 1, blockhash)
		if err != nil {
			t.Fatal(err)
		}
		second, err := signTransfer(key, recipient, 1, blockhash)
		if err != nil {
			t.Fatal(err)
		}
		if first.Signatures[0] == second.Signatures[0] {
			t.Fatal("repeated transfers within a blockhash have identical signatures")
		}
	})
}

func TestDialRejectsWrongGenesisAndReadsBalance(t *testing.T) {
	genesis := sdk.Hash{4}
	address := sdk.PublicKey{1, 2, 3}
	server := mockRPC(t, func(method string, params []json.RawMessage) any {
		switch method {
		case "getGenesisHash":
			return genesis.String()
		case "getBalance":
			if len(params) != 2 || string(params[0]) != `"`+address.String()+`"` {
				t.Errorf("getBalance parameters = %s", params)
			}
			return map[string]any{"value": uint64(2_000_000_000)}
		default:
			t.Errorf("unexpected RPC method: %s", method)
			return nil
		}
	})
	ctx := context.Background()
	if _, err := Dial(ctx, server.URL, (sdk.Hash{5}).String()); err == nil || !strings.Contains(err.Error(), "genesis hash mismatch") {
		t.Fatalf("wrong cluster error = %v", err)
	}
	adapter, err := Dial(ctx, server.URL, genesis.String())
	if err != nil {
		t.Fatal(err)
	}
	defer adapter.Close()
	balance, err := adapter.Balance(ctx, address)
	if err != nil || balance != 2_000_000_000 {
		t.Fatalf("balance = %d, error = %v", balance, err)
	}
}

func checkTransfer(t *testing.T, params []json.RawMessage, sender, recipient sdk.PublicKey, blockhash sdk.Hash) string {
	t.Helper()
	var encoded string
	var opts rpc.TransactionOpts
	if len(params) != 2 || json.Unmarshal(params[0], &encoded) != nil || json.Unmarshal(params[1], &opts) != nil {
		t.Errorf("invalid sendTransaction parameters: %s", params)
		return ""
	}
	if opts.SkipPreflight || opts.PreflightCommitment != rpc.CommitmentConfirmed {
		t.Errorf("unexpected preflight options: %+v", opts)
	}
	tx, err := sdk.TransactionFromBase64(encoded)
	if err != nil {
		t.Errorf("decode submitted transaction: %v", err)
		return ""
	}
	if err := tx.VerifySignatures(); err != nil {
		t.Errorf("verify signatures: %v", err)
	}
	if tx.Message.RecentBlockhash != blockhash || len(tx.Message.Instructions) != 2 || len(tx.Message.AccountKeys) < 4 {
		t.Errorf("unexpected message layout: %+v", tx.Message)
		return ""
	}
	instruction := tx.Message.Instructions[0]
	keys := tx.Message.AccountKeys
	if len(instruction.Accounts) != 2 || keys[instruction.Accounts[0]] != sender || keys[instruction.Accounts[1]] != recipient ||
		keys[instruction.ProgramIDIndex] != sdk.SystemProgramID || len(instruction.Data) != 12 ||
		binary.LittleEndian.Uint32(instruction.Data[:4]) != 2 || binary.LittleEndian.Uint64(instruction.Data[4:]) != 1_000_000 {
		t.Errorf("unexpected SOL transfer instruction: %+v", instruction)
	}
	if keys[tx.Message.Instructions[1].ProgramIDIndex] != sdk.MemoProgramID {
		t.Error("missing memo to distinguish repeated transfers")
	}
	return tx.Signatures[0].String()
}

type rpcFailure struct {
	code    int
	message string
}

func mockRPC(t *testing.T, respond func(string, []json.RawMessage) any) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage
			Method string
			Params []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode RPC request: %v", err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		response := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if value := respond(req.Method, req.Params); value != nil {
			if failure, ok := value.(*rpcFailure); ok {
				response["error"] = map[string]any{"code": failure.code, "message": failure.message}
			} else {
				response["result"] = value
			}
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode RPC response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}
