package main

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/web3load/web3load/internal/chain/evm"
	"github.com/web3load/web3load/internal/scenario"
	"github.com/web3load/web3load/internal/wallet"
)

// keystorePasswordEnvVar lets a password be supplied without ever appearing
// in shell history or a process listing, which --password unavoidably does.
const keystorePasswordEnvVar = "WEB3LOAD_KEYSTORE_PASSWORD"

// resolvePassword prefers an explicit --password flag but falls back to
// keystorePasswordEnvVar; an empty result means "use a plaintext keystore".
func resolvePassword(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	return os.Getenv(keystorePasswordEnvVar)
}

func parseNativeAmount(text string) (*big.Int, error) {
	amount, ok := new(big.Int).SetString(text, 10)
	if !ok || amount.Sign() <= 0 {
		return nil, fmt.Errorf("--native must be a positive integer amount in wei, got %q", text)
	}
	return amount, nil
}

func newWalletsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "wallets", Short: "Generate and fund test wallets"}
	cmd.AddCommand(newWalletsGenerateCmd())
	cmd.AddCommand(newWalletsFundCmd())
	return cmd
}

func newWalletsGenerateCmd() *cobra.Command {
	var count int
	var out, password, chain string
	c := &cobra.Command{
		Use:   "generate",
		Short: "Generate N wallets into a keystore file",
		RunE: func(cmd *cobra.Command, args []string) error {
			generate := wallet.Generate
			switch chain {
			case scenario.ChainEVM:
			case scenario.ChainSolana:
				generate = wallet.GenerateSolana
			default:
				return fmt.Errorf("wallets generate: unsupported chain %q (use evm or solana)", chain)
			}
			ks, err := generate(count)
			if err != nil {
				return err
			}

			pw := resolvePassword(password)
			if pw != "" {
				if err := ks.SaveEncrypted(out, pw); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "generated %d wallets -> %s (encrypted, scrypt+AES-256-GCM)\n", len(ks.Wallets), out)
				return nil
			}

			if err := ks.Save(out); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "generated %d wallets -> %s\n", len(ks.Wallets), out)
			fmt.Fprintf(cmd.OutOrStdout(), "WARNING: this keystore is plaintext. Pass --password or set %s to encrypt it at rest — see docs/security.md.\n", keystorePasswordEnvVar)
			return nil
		},
	}
	c.Flags().IntVar(&count, "count", 10, "number of wallets to generate")
	c.Flags().StringVar(&chain, "chain", scenario.ChainEVM, "wallet chain (evm or solana)")
	c.Flags().StringVar(&out, "out", "wallets.json", "output keystore path")
	c.Flags().StringVar(&password, "password", "", "encrypt the keystore with this password (prefer "+keystorePasswordEnvVar+" over this flag to avoid it landing in shell history)")
	return c
}

func newWalletsFundCmd() *cobra.Command {
	var walletsPath, rpcURL, fromKey, native, password string
	var chainID int64
	var timeout time.Duration
	c := &cobra.Command{
		Use:   "fund",
		Short: "Fund every wallet in a keystore with native currency from a funder key",
		RunE: func(cmd *cobra.Command, args []string) error {
			ks, err := wallet.LoadAny(walletsPath, resolvePassword(password))
			if err != nil {
				return err
			}
			for _, w := range ks.Wallets {
				if w.SolanaAddress != "" {
					return fmt.Errorf("wallets fund: use the Solana CLI to fund Solana test wallets")
				}
			}
			amount, err := parseNativeAmount(native)
			if err != nil {
				return err
			}

			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			adapter, err := evm.Dial(ctx, rpcURL, chainID)
			if err != nil {
				return err
			}

			results := wallet.Fund(ctx, adapter, fromKey, ks.Wallets, amount, timeout)
			var failed int
			for _, r := range results {
				if r.Err != nil {
					failed++
					fmt.Fprintf(cmd.OutOrStdout(), "FAIL  %s: %v\n", r.Address.Hex(), r.Err)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "funded %d/%d wallets\n", len(results)-failed, len(results))
			if failed > 0 {
				return fmt.Errorf("%d wallets failed to fund", failed)
			}
			return nil
		},
	}
	c.Flags().StringVar(&walletsPath, "wallets", "wallets.json", "keystore file to fund")
	c.Flags().StringVar(&rpcURL, "rpc-url", "http://127.0.0.1:8545", "EVM RPC endpoint")
	c.Flags().Int64Var(&chainID, "chain-id", 31337, "expected chain id (refuses to run on a mismatch)")
	c.Flags().StringVar(&fromKey, "from", "", "funder private key (hex, 0x-prefixed)")
	c.Flags().StringVar(&native, "native", "1000000000000000000", "amount to send to each wallet, in wei")
	c.Flags().DurationVar(&timeout, "confirm-timeout", 30*time.Second, "per-transfer confirmation timeout")
	c.Flags().StringVar(&password, "password", "", "password for an encrypted keystore (or set "+keystorePasswordEnvVar+")")
	_ = c.MarkFlagRequired("from")
	return c
}
