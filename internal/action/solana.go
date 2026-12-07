package action

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"time"

	sdk "github.com/gagliardetto/solana-go"

	"github.com/web3load/web3load/internal/scenario"
)

func solanaBalance(ctx context.Context, deps Deps, state *VUState) (Result, error) {
	address, err := sdk.PublicKeyFromBase58(state.Wallet.SolanaAddress)
	if err != nil {
		return Result{}, fmt.Errorf("get_balance: invalid Solana wallet address")
	}
	start := time.Now()
	balance, err := deps.Solana.Balance(ctx, address)
	result := Result{Success: err == nil, SubmitLatency: time.Since(start)}
	if err == nil {
		result.Value = strconv.FormatUint(balance, 10)
	}
	return result, err
}

func solanaTransfer(ctx context.Context, deps Deps, step scenario.Step, state *VUState) (Result, error) {
	amount, err := strconv.ParseUint(step.Amount, 10, 64)
	if err != nil || amount == 0 {
		return Result{}, fmt.Errorf("transfer: Solana amount must be a positive integer in lamports, got %q", step.Amount)
	}
	if err := checkSpendCap(deps.Safety, new(big.Int).SetUint64(amount)); err != nil {
		return Result{}, err
	}
	to, err := sdk.PublicKeyFromBase58(resolve(step.To, state))
	if err != nil {
		return Result{}, fmt.Errorf("transfer: invalid Solana recipient")
	}
	key, err := state.Wallet.SolanaKey()
	if err != nil {
		return Result{}, err
	}
	out, err := deps.Solana.Transfer(ctx, key, to, amount, step.WaitForConfirmation, deps.DryRun)
	return Result{
		Success:        err == nil && out.RevertReason == "",
		TxHash:         out.Signature,
		RevertReason:   out.RevertReason,
		SubmitLatency:  out.SubmitLatency,
		ConfirmLatency: out.ConfirmLatency,
	}, err
}
