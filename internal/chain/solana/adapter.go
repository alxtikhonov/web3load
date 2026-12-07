// Package solana implements Solana RPC and native SOL transfers.
package solana

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	sdk "github.com/gagliardetto/solana-go"
	"github.com/gagliardetto/solana-go/programs/system"
	"github.com/gagliardetto/solana-go/rpc"
)

const (
	commitment     = rpc.CommitmentConfirmed
	confirmTimeout = 60 * time.Second
	confirmPoll    = 500 * time.Millisecond
)

type Adapter struct {
	client *rpc.Client
}

func Dial(ctx context.Context, endpoint, expectedGenesis string) (*Adapter, error) {
	want, err := sdk.HashFromBase58(expectedGenesis)
	if err != nil {
		return nil, fmt.Errorf("solana: invalid expected genesis hash")
	}
	client := rpc.New(endpoint)
	got, err := client.GetGenesisHash(ctx)
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("solana: get genesis hash: %w", err)
	}
	if got != want {
		_ = client.Close()
		return nil, fmt.Errorf("solana: genesis hash mismatch: expected %s, RPC reports %s", want, got)
	}
	return &Adapter{client: client}, nil
}

func (a *Adapter) Close() { _ = a.client.Close() }

func (a *Adapter) Balance(ctx context.Context, address sdk.PublicKey) (uint64, error) {
	result, err := a.client.GetBalance(ctx, address, commitment)
	if err != nil {
		return 0, fmt.Errorf("solana: get balance: %w", err)
	}
	if result == nil {
		return 0, fmt.Errorf("solana: missing balance response")
	}
	return result.Value, nil
}

type Outcome struct {
	Signature      string
	RevertReason   string
	SubmitLatency  time.Duration
	ConfirmLatency time.Duration
}

func (a *Adapter) Transfer(ctx context.Context, key sdk.PrivateKey, to sdk.PublicKey, lamports uint64, wait, dryRun bool) (Outcome, error) {
	var out Outcome
	recent, err := a.client.GetLatestBlockhash(ctx, commitment)
	if err != nil {
		return out, fmt.Errorf("solana: get latest blockhash: %w", err)
	}
	if recent == nil || recent.Value == nil {
		return out, fmt.Errorf("solana: missing recent blockhash")
	}
	tx, err := signTransfer(key, to, lamports, recent.Value.Blockhash)
	if err != nil {
		return out, err
	}
	signature := tx.Signatures[0]
	if dryRun {
		out.Signature = signature.String()
		return out, nil
	}

	// Record the local signature before the RPC call. A transport error can
	// arrive after submission, so the load engine must not sign a new transfer.
	out.Signature = signature.String()
	submitStart := time.Now()
	sent, err := a.client.SendTransactionWithOpts(ctx, tx, rpc.TransactionOpts{
		PreflightCommitment: commitment,
	})
	out.SubmitLatency = time.Since(submitStart)
	if err != nil {
		return out, fmt.Errorf("solana: send transaction: %w", err)
	}
	if sent != signature {
		return out, fmt.Errorf("solana: RPC returned a different transaction signature")
	}
	if !wait {
		return out, nil
	}

	confirmStart := time.Now()
	out.RevertReason, err = a.waitForConfirmation(ctx, signature)
	out.ConfirmLatency = time.Since(confirmStart)
	return out, err
}

func signTransfer(key sdk.PrivateKey, to sdk.PublicKey, lamports uint64, blockhash sdk.Hash) (*sdk.Transaction, error) {
	from := key.PublicKey()
	// Identical transfers within one blockhash would otherwise have identical
	// signatures, causing independent load-test iterations to be deduplicated.
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, fmt.Errorf("solana: generate transfer memo: %w", err)
	}
	tx, err := sdk.NewTransaction([]sdk.Instruction{
		system.NewTransferInstruction(lamports, from, to).Build(),
		sdk.NewInstruction(sdk.MemoProgramID, nil, []byte(hex.EncodeToString(nonce[:]))),
	}, blockhash, sdk.TransactionPayer(from))
	if err != nil {
		return nil, fmt.Errorf("solana: build transfer: %w", err)
	}
	if _, err := tx.Sign(func(address sdk.PublicKey) *sdk.PrivateKey {
		if address == from {
			return &key
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("solana: sign transfer: %w", err)
	}
	return tx, nil
}

func (a *Adapter) waitForConfirmation(ctx context.Context, sig sdk.Signature) (string, error) {
	confirmCtx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	ticker := time.NewTicker(confirmPoll)
	defer ticker.Stop()

	for {
		statuses, err := a.client.GetSignatureStatuses(confirmCtx, false, sig)
		if err != nil && !errors.Is(err, rpc.ErrNotFound) && confirmCtx.Err() == nil {
			return "", fmt.Errorf("solana: get signature status: %w", err)
		}
		if statuses != nil && len(statuses.Value) > 0 {
			status := statuses.Value[0]
			if status != nil && (status.ConfirmationStatus == rpc.ConfirmationStatusConfirmed || status.ConfirmationStatus == rpc.ConfirmationStatusFinalized) {
				if status.Err != nil {
					return fmt.Sprint(status.Err), nil
				}
				return "", nil
			}
		}
		select {
		case <-confirmCtx.Done():
			return "", fmt.Errorf("solana: transaction %s not confirmed within %s: %w", sig, confirmTimeout, confirmCtx.Err())
		case <-ticker.C:
		}
	}
}
