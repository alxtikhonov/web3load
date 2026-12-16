# Examples

Everything in `examples/` is runnable against a local EVM node or the
built-in deterministic mock RPC. Start with the mock demo if you do not have
Anvil installed; use the Anvil walkthrough when you want real EVM execution,
gas accounting, and reverts.

## 1. Reproducible local demo (no node required)

This is the path used for the committed
[sample report](../examples/sample-report.md) and
[charts](../assets/charts/throughput.svg).

```bash
# terminal 1: deterministic mock EVM JSON-RPC on 127.0.0.1:8545
go run ./examples/mock-rpc --addr 127.0.0.1:8545
```

```bash
# terminal 2: throwaway wallets + the demo scenario
go run ./cmd/web3load wallets generate --count 16 --out wallets.json
go run ./cmd/web3load validate examples/mock_evm_transfer.yaml
go run ./cmd/web3load run examples/mock_evm_transfer.yaml \
  --wallets wallets.json \
  --out results.json \
  --html report.html
```

Or do the whole thing (demo + 7-level VU sweep + charts) with one command:

```bash
python scripts/reproduce_mock_benchmarks.py
```

What the mock does and does not do is described in
[`examples/mock-rpc`](../examples/mock-rpc/main.go) and
[Architecture](architecture.md#transaction-engine-and-chain-adapters). In
short: it validates signatures and nonce order, returns successful receipts,
and does not execute EVM bytecode. Never reuse a local keystore on a real
network.

## 2. Real EVM execution with Anvil

```bash
# terminal 1
anvil
```

```bash
# terminal 2
go run ./cmd/web3load wallets generate --count 20 --out wallets.json
go run ./cmd/web3load wallets fund \
  --wallets wallets.json \
  --from 0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80 \
  --native 1000000000000000000
go run ./cmd/web3load run examples/native_transfer.yaml \
  --wallets wallets.json \
  --out results.json \
  --html report.html
```

`--from` is Anvil's well-known default account #0. It is public test
material — never use it, or any key committed to a repository, on a network
holding real funds. `examples/native_transfer.yaml` expects chain id 31337
and 20 wallets; `wallets fund` needs the same `--rpc-url` and `--chain-id`
defaults Anvil provides.

## Scenario index

| File | Load model | Wallets | What it demonstrates |
|---|---|---:|---|
| [`native_transfer.yaml`](../examples/native_transfer.yaml) | `constant`, 20 VUs / 30 s | 20 | Balance read + native transfer with confirmation, assertions, spend and chain-id safety |
| [`mock_evm_transfer.yaml`](../examples/mock_evm_transfer.yaml) | `constant`, 16 VUs / 20 s | 16 | CI-friendly demo against [`mock-rpc`](../examples/mock-rpc); asserts success rate, RPC p95, confirmation p95, nonce errors |
| [`erc20_load.yaml`](../examples/erc20_load.yaml) | `ramping`, 10 → 100 VUs | 1,000 | `approve` + `erc20_transfer` with confirmation and gas assertion; replace token/spender with your deployed contracts |
| [`dex_swap_contract_call.yaml`](../examples/dex_swap_contract_call.yaml) | `ramping`, up to 1,000 VUs | 5,000 | Full Uniswap V2 swap through `approve` + generic `contract_call` with an ABI file; addresses are mainnet values intended for a fork |
| [`arrival_rate_test.yaml`](../examples/arrival_rate_test.yaml) | `arrival-rate`, 50/s, `max_vus: 300`, 2 min | 300 | Open-model load: start iterations at a fixed rate regardless of duration |
| [`spike_test.yaml`](../examples/spike_test.yaml) | `spike`, 10 → 500 → 10 VUs | 500 | Sudden burst and recovery; internally resolves to three stages |
| [`stress_test.yaml`](../examples/stress_test.yaml) | `stress`, 20 → 500 VUs in steps of 50 | 500 | Staircase to find where latency or success rate degrades |
| [`soak_test.yaml`](../examples/soak_test.yaml) | `soak`, 50 VUs / 4 h | 50 | Long endurance run with a think pause; pair with `--progress-interval` |
| [`plugin_deadline.yaml`](../examples/plugin_deadline.yaml) | `constant`, 1 VU / 5 s | 1 | Custom step via the `deadline` subprocess plugin; no chain transaction required |
| [`solana_native_transfer.yaml`](../examples/solana_native_transfer.yaml) | `constant`, 1 VU / 15 s | 1 | Solana balance read + native SOL transfer; requires `solana-test-validator` and real genesis hash/receiver |

Supporting files:

- [`abis/UniswapV2Router.json`](../examples/abis/UniswapV2Router.json) — ABI
  used by the swap example's `contract_call`.
- [`plugins/deadline`](../examples/plugins/deadline) — returns a future Unix
  timestamp; fills the DSL's lack of `${now + 300}` relative-time
  expressions.
- [`plugins/native_transfer`](../examples/plugins/native_transfer) — example
  plugin that returns a transaction specification for the host to sign.
- [`sample-report.md`](../examples/sample-report.md) and
  [`results/`](../examples/results) — measured output from the mock demo and
  VU sweep, with the commands that produced them.

The full scenario schema, variable substitution, step fields, retry
semantics, and assertion grammar are documented in
[the DSL reference](dsl-reference.md). For Solana specifics see
[Solana workloads](solana.md).

## Load-model snippets

```yaml
load:
  type: stress
  start: 20
  step: 50
  stage_duration: 1m
  max: 500
```

```yaml
load:
  type: arrival-rate
  rate: 50
  time_unit: 1s
  max_vus: 300
  duration: 2m
```

```yaml
steps:
  - action: get_balance
    save_as: balance_before
    retry:
      max_attempts: 3
      base_delay: 200ms

  - action: transfer
    to: ${recipient}
    amount: "1000000000000000"
    wait_for_confirmation: true
```

## Plugins

```bash
go build -o deadline ./examples/plugins/deadline
go run ./cmd/web3load run examples/plugin_deadline.yaml --plugin deadline=./deadline
```

The plugin protocol (one JSON line in, one JSON line out; host signs
transactions; plugins never see private keys) is described in
[Plugins](plugins.md).

## Distributed mode

```bash
# controller: waits for 3 workers, shards wallets and load, aggregates results
go run ./cmd/web3load controller run examples/native_transfer.yaml \
  --wallets wallets.json --workers 3 --listen :7700

# each worker, on a trusted network
go run ./cmd/web3load worker --controller http://<controller-host>:7700
```

See [Distributed mode](distributed.md). Controller/worker traffic is
unencrypted and unauthenticated and carries wallet keys in assignment
responses; do not expose it to untrusted networks.

## CI/CD and results

- [CI/CD integration](ci-cd.md) — the load-smoke GitHub Actions workflow and
  generic pipeline snippets.
- [Benchmarks](benchmarks.md) and [Interpreting results](interpreting-results.md)
  — what the committed numbers mean, how they were produced, and how to
  design thresholds.
- [Observability](observability.md) — Prometheus metrics, OpenTelemetry
  tracing, structured logs, and progress snapshots.
