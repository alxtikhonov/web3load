# Chain adapters

`internal/chain.Adapter` is the EVM transaction-engine interface. It
models EVM addresses, account nonces, gas estimation, and receipts.
Chain selection happens in `action.Connect`. The load engine schedules
steps and records results through the shared action interface.

```go
type Adapter interface {
	ChainID(ctx context.Context) (*big.Int, error)
	BalanceAt(ctx context.Context, addr common.Address) (*big.Int, error)
	NonceAt(ctx context.Context, addr common.Address) (uint64, error)
	EstimateGas(ctx context.Context, req TxRequest) (uint64, error)
	SuggestFees(ctx context.Context) (tipCap, feeCap *big.Int, err error)
	SignTx(req TxRequest, tipCap, feeCap *big.Int, privateKeyHex string) (*SignedTx, error)
	SendRawTransaction(ctx context.Context, raw []byte) (common.Hash, error)
	TransactionReceipt(ctx context.Context, hash common.Hash) (*Receipt, error)
	Call(ctx context.Context, req TxRequest) ([]byte, error)
}
```

`internal/chain/evm` (v0.1) implements this on top of
`go-ethereum/ethclient`, building EIP-1559 (`DynamicFeeTx`) transactions.

## Solana

`internal/chain/solana` handles the cluster's genesis hash, base58 public
addresses, Ed25519 signatures, recent blockhashes, and confirmation status.
Its native transfers and balance queries return the same action results
used by the load engine and reporters. See [Solana workloads](solana.md).
