# Solana workloads

Web3Load can read a Solana wallet balance and send native SOL transfers using the existing load models. Set `target.chain: solana` and pin `target.genesis_hash` to the hash of the intended cluster. Web3Load checks it over RPC before running any steps.

Amounts and balances are integer lamports. One SOL is 1,000,000,000 lamports. `safety.max_spend_per_wallet_native` limits the value of each transfer, in lamports. The EVM chain ID and gas-price settings do not apply to Solana.

## Local validator

Start `solana-test-validator`, then generate two Solana wallets and inspect only their public addresses.

```sh
web3load wallets generate --chain solana --count 2 --out solana-wallets.json
jq -r '.wallets[].solana_address' solana-wallets.json
solana genesis-hash --url http://127.0.0.1:8899
solana airdrop 2 <first-public-address> --url http://127.0.0.1:8899
```

To inspect the addresses with `jq`, use an unencrypted keystore with disposable local keys. Also fund the second wallet if using it in another scenario. For routine keystore handling, see [Key storage](security.md#private-keys).

Copy `examples/solana_native_transfer.yaml`. Set `target.genesis_hash` to the hash above and `variables.receiver` to the second public address. The example uses the first wallet in the keystore as its sender.

```sh
web3load validate examples/solana_native_transfer.yaml
web3load run examples/solana_native_transfer.yaml --wallets solana-wallets.json --dry-run
web3load run examples/solana_native_transfer.yaml --wallets solana-wallets.json --out solana-results.json
solana balance <second-public-address> --url http://127.0.0.1:8899 --lamports
```

Dry runs fetch a recent blockhash and sign the transaction locally without calling `sendTransaction`. Live transfers use RPC preflight and, when `wait_for_confirmation: true`, wait for confirmed or finalized status. Each transfer includes a unique memo, so transactions with identical parameters and the same blockhash still have distinct signatures. A submission error keeps the local signature to prevent retries from signing a second transfer.

SPL token actions, arbitrary program instructions, and automated Solana funding are outside this initial implementation. The existing controller and worker reuse the Solana adapter, with the same [trusted-network requirement](distributed.md#security-no-transport-encryption-or-auth) as EVM workloads.
