# Sample report — mock EVM native transfers

This is a real Web3Load run, not a mock-up: the console output, JSON, HTML
report, and the numbers below were produced by the committed scenario
[`mock_evm_transfer.yaml`](mock_evm_transfer.yaml) against the deterministic
local RPC server in [`examples/mock-rpc`](mock-rpc). No Anvil, testnet, or
external RPC was used.

> **Scope of these numbers.** The target is a small Go mock server on
> loopback that validates signatures and nonce order but does **not** execute
> EVM bytecode. These results show Web3Load measuring a transaction flow
> end-to-end; they are not a benchmark of any real blockchain or RPC
> provider.

> **Recorded before the cancellation fix.** This run predates the change that
> leaves end-of-run cancellations out of the report: the 16 `rpc_errors` and
> the 99.98% success rate include in-flight steps cancelled at the 20 s
> deadline. Current builds do not count those steps in the totals (see
> [Interpreting results](../docs/interpreting-results.md#success-rate-error-classes-and-the-end-of-run-tail)).

## What was run

```text
go build -o bin/web3load ./cmd/web3load
go build -o bin/mock-rpc ./examples/mock-rpc
./bin/web3load wallets generate --count 16 --out bin/mock-wallets.json
./bin/mock-rpc --addr 127.0.0.1:8545 --receipt-delay 0ms
./bin/web3load run examples/mock_evm_transfer.yaml \
  --wallets bin/mock-wallets.json \
  --out examples/results/mock-transfer-sample.json \
  --html examples/results/mock-transfer-sample.html \
  --progress-interval 0s
```

The whole sequence (demo + VU sweep + chart generation) is automated by
[`scripts/reproduce_mock_benchmarks.py`](../scripts/reproduce_mock_benchmarks.py);
regenerate just this report with:

```bash
python scripts/reproduce_mock_benchmarks.py --skip-sweep
```

| | |
|---|---|
| Date | 2026-12-16 02:52 local (America/Chicago) |
| Host | Windows 11 Pro (10.0.26300), AMD Ryzen AI 7 445 (6 cores / 12 threads), 31.2 GB RAM |
| Toolchain | Go 1.26.7 windows/amd64 |
| Source | base revision `78160b0` plus the mock-RPC, docs, and EVM HTTP connection-pooling changes in this update |
| Scenario | `constant` load, 16 VUs, 20 s, 16 wallets |
| Workload | one `transfer` of `1000000000000000` wei (0.001 native token) per iteration to `0x…dEaD`, `wait_for_confirmation: true` |
| Mock configuration | chain id 31337, base fee 1 gwei, tip 1 gwei, `--receipt-delay 0ms` (receipt immediately available, like an automining dev node) |
| Safety limits | `max_spend_per_wallet_native` 0.01 token, `max_gas_price_gwei` 100, `allowed_chain_ids: [31337]` |

## Console output

Captured verbatim in
[`results/mock-transfer-sample.console.txt`](results/mock-transfer-sample.console.txt):

```text
running "mock_evm_transfer" (EVM chain id 31337)...

Web3 Load Test
────────────────────────────

Duration                      20.0 s
Transactions                  95,863
Throughput                 4,793 TPS

Success rate                  99.98%

RPC latency
  p50                           0 ms
  p95                           2 ms
  p99                           4 ms

Transaction latency
  p50                           0 ms
  p95                           2 ms
  p99                           3 ms

Gas
  average                     21,000
  p95                         21,000

Reverted transactions              0
Nonce errors                       0
RPC errors                        16

[PASS] transaction_success_rate > 99%
[PASS] rpc_p95 < 500ms
[PASS] confirmation_p95 < 5s
[PASS] nonce_errors == 0
```

The console rounds durations to whole milliseconds. Exact values from
[`results/mock-transfer-sample.json`](results/mock-transfer-sample.json)
(durations stored in nanoseconds, shown here in milliseconds):

| Metric | Measured value |
|---|---:|
| Duration | 20.001 s |
| Total steps (`total_transactions`) | 95,863 |
| Throughput | 4,792.83 TPS |
| Success rate | 99.9833 % |
| RPC submit latency p50 / p95 / p99 | 0.78 / 2.35 / 4.12 ms |
| Confirmation latency p50 / p95 / p99 | 0.70 / 2.06 / 3.73 ms |
| Gas used average / p95 | 21,000 / 21,000 |
| Reverted / nonce errors / RPC errors | 0 / 0 / 16 |
| Assertions | 4 / 4 passed (exit code 0) |

## HTML report

The same result rendered by `--html` as a self-contained page
([`results/mock-transfer-sample.html`](results/mock-transfer-sample.html),
no external assets). Screenshot:

![Web3Load HTML report for the mock_evm_transfer sample run](../assets/screenshots/sample-report.png)

## Reading the result

- **Throughput and counts.** Each iteration is one `transfer` step. With one
  step per iteration, the 95,863 counted steps are 95,863 transfer attempts
  (95,847 successful + 16 cancelled at shutdown). Web3Load counts a step as
  `total_transactions` even though read-only actions such as `get_balance`
  would also be counted; the name reflects the transaction-oriented flows it
  was built for.
- **Submission vs confirmation.** The mock exposes the receipt immediately,
  so confirmation latency is only slightly larger than submission latency.
  Against a real chain with a block time of seconds, these two series
  diverge sharply — that is the distinction Web3Load is built to expose.
- **The 16 RPC errors are a shutdown artifact, not rejected transactions.**
  The stderr log
  ([`results/mock-transfer-sample.stderr.log`](results/mock-transfer-sample.stderr.log))
  shows every warning is a `context deadline exceeded` error on an in-flight
  RPC call at the 20 s mark: one cancelled step per active VU. The mock
  accepted every transaction it received. This tail is why the scenario
  asserts a success-rate floor above 99% but does not assert
  `rpc_errors == 0`; see
  [Interpreting results](../docs/interpreting-results.md#success-rate-error-classes-and-the-end-of-run-tail).
- **Gas.** Every native transfer reports 21,000 gas because both Web3Load
  and the mock use the intrinsic cost of a plain value transfer. Contract
  actions would report gas from receipts instead.

## Reproducing

`python scripts/reproduce_mock_benchmarks.py` rebuilds the binaries,
regenerates throwaway wallets into `bin/` (gitignored), starts its own mock
RPC process, writes all files under `examples/results/`, and re-renders
`assets/charts/`. Because the load generator, mock server, and chart
renderer share one host, absolute values vary between runs and machines;
the committed JSON and charts are one recorded run.
