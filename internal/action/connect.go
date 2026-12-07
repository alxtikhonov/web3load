package action

import (
	"context"
	"fmt"

	"github.com/web3load/web3load/internal/chain/evm"
	"github.com/web3load/web3load/internal/chain/solana"
	"github.com/web3load/web3load/internal/scenario"
	"github.com/web3load/web3load/internal/txengine"
	"github.com/web3load/web3load/internal/wallet"
)

// Connect prepares the chain-specific dependencies shared by every step in a run.
func Connect(ctx context.Context, s *scenario.Scenario, wallets []wallet.Wallet, dryRun bool) (Deps, func(), error) {
	if s.Target.Chain == scenario.ChainSolana {
		for i, w := range wallets {
			if _, err := w.SolanaKey(); err != nil {
				return Deps{}, nil, fmt.Errorf("wallet %d: %w", i+1, err)
			}
		}
		adapter, err := solana.Dial(ctx, s.Target.RPCURL, s.Target.GenesisHash)
		if err != nil {
			return Deps{}, nil, err
		}
		return Deps{Solana: adapter, DryRun: dryRun, Safety: s.Safety}, adapter.Close, nil
	}
	for i, w := range wallets {
		if w.SolanaAddress != "" {
			return Deps{}, nil, fmt.Errorf("wallet %d: Solana wallets cannot be used on an EVM target", i+1)
		}
	}
	adapter, err := evm.Dial(ctx, s.Target.RPCURL, s.Target.ChainID)
	if err != nil {
		return Deps{}, nil, err
	}
	engine := txengine.New(adapter, wallet.NewNonceManager(adapter))
	engine.MaxGasPriceGwei = s.Safety.MaxGasPriceGwei
	engine.DryRun = dryRun
	return Deps{Adapter: adapter, Engine: engine, Safety: s.Safety}, adapter.Close, nil
}
