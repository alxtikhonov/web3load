package scenario

import (
	"strings"
	"testing"
)

func TestSolanaScenarioValidation(t *testing.T) {
	const source = `version: "0.1"
target:
  chain: solana
  rpc_url: http://127.0.0.1:8899
  genesis_hash: "11111111111111111111111111111111"
  environment: local
scenario:
  name: local-solana
load:
  type: constant
  vus: 1
  duration: 1s
wallets:
  count: 1
steps:
  - action: get_balance
  - action: transfer
    to: "${wallet.address}"
    amount: "1000000"
safety:
  max_spend_per_wallet_native: "1000000"
`
	if _, err := ParseYAML([]byte(source)); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, old, replacement, want string }{
		{"missing genesis", `genesis_hash: "11111111111111111111111111111111"`, "", "target.genesis_hash"},
		{"evm chain ID", "chain: solana", "chain: solana\n  chain_id: 1", "target.chain_id"},
		{"evm action", "action: get_balance", "action: erc20_transfer", "unavailable on Solana"},
		{"invalid lamports", `amount: "1000000"`, `amount: "-1"`, "positive integer amount in lamports"},
		{"evm safety", "safety:", "safety:\n  allowed_chain_ids: [1]", "apply only to EVM"},
		{"invalid spend cap", `max_spend_per_wallet_native: "1000000"`, `max_spend_per_wallet_native: "foo"`, "integer amount in lamports"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseYAML([]byte(strings.Replace(source, test.old, test.replacement, 1)))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %v, want %q", err, test.want)
			}
		})
	}
}
