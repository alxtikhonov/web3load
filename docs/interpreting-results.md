# Interpreting results

This guide explains what each Web3Load output means and how to turn a run
into a defensible conclusion. The worked numbers come from the committed
[sample report](../examples/sample-report.md).

## Where the results appear

- **stdout**: run banner, console summary, and `[PASS]`/`[FAIL]` assertion
  lines. `--out file.json` writes the raw result; `--html file.html` writes
  a self-contained HTML page.
- **stderr**: structured logs (`--log-level`, `--log-format`), step failure
  warnings, nonce resyncs, stage changes, and progress snapshots.
- **optional integrations**: Prometheus gauges at `--metrics-addr` and
  OpenTelemetry spans at `--otel-endpoint`. Grafana setup is in
  [`deploy/grafana`](../deploy/grafana/README.md).

`web3load report results.json` re-renders the console summary from a saved
JSON file; `--html` on `report` also re-renders the HTML page (without the
assertion section, because assertion outcomes are not stored in
`report.Result`).

## JSON fields

`web3load run --out` writes a single `report.Result`:

```json
{
  "scenario_name": "mock_evm_transfer",
  "duration": 20001343000,
  "total_transactions": 95863,
  "throughput_tps": 4792.82816158895,
  "success_rate": 99.98330951461982,
  "rpc_latency": { "p50": 782900, "p95": 2354200, "p99": 4124900 },
  "transaction_latency": { "p50": 701900, "p95": 2058900, "p99": 3727300 },
  "gas": { "average": 21000, "p95": 21000 },
  "reverted_transactions": 0,
  "nonce_errors": 0,
  "rpc_errors": 16
}
```

| Field | Meaning |
|---|---|
| `scenario_name` | `scenario.name` from the YAML |
| `duration` | Wall-clock time since the collector was created, **in nanoseconds** (`time.Duration` JSON encoding). The console rounds to the nearest unit. |
| `total_transactions` | Every recorded step outcome: successful steps + reverted steps + all errors. A step is one executed action, including read-only actions such as `get_balance`; `think` pauses are not steps. |
| `throughput_tps` | `total_transactions / duration.Seconds()`. Failed and cancelled steps count as attempts; it is not "confirmed transactions per second". |
| `success_rate` | `successful_steps / total_transactions * 100`. Reverted transactions and errors count against it. |
| `rpc_latency` | Percentiles of **submission** latency: from just before `eth_sendRawTransaction` (or the submit call) until the RPC responds. Read-only actions and failures before submission contribute no sample. |
| `transaction_latency` | Percentiles of **confirmation** latency: from the start of receipt polling after a successful submission until a receipt is returned. Only present with `wait_for_confirmation: true`. |
| `gas.average`, `gas.p95` | Mean and p95 of gas used reported by receipts of confirmed transactions. Unconfirmed or reverted-before-receipt steps contribute nothing. |
| `reverted_transactions` | Steps whose transaction was mined with receipt status `0` (revert). |
| `nonce_errors` | Errors whose message contains `nonce too low` or `nonce too high`. |
| `rpc_errors` | All other errors: RPC transport failures, fee/gas estimation errors, signing errors, and context cancellation/deadline errors. |

Latency percentiles are computed by sorting the samples and taking the
element at index `floor(len(samples) * p / 100)` (clamped to the last
element). In other words p95 means the 95th-percentile sample, not an
interpolated quantile. With very few samples, percentiles are coarse; a p99
with fewer than 100 samples is effectively the maximum.

## Submission latency vs confirmation latency

This is the distinction generic HTTP load tools do not model:

- **Submission (`rpc_latency`, `rpc_p*`)** answers "how fast did the RPC
  accept the transaction?" A `200 OK` or returned hash does not mean the
  transaction executed.
- **Confirmation (`transaction_latency`, `confirmation_p*`)** answers "how
  long until it was included and executed?" It includes polling granularity
  (Web3Load polls every 500 ms) and the chain's block production time.

In the mock sample both are sub-millisecond to a few milliseconds because the
mock hands back a receipt immediately; confirmation stays close to
submission. On a real network, submission may be 10–100 ms while
confirmation is seconds. Report both, and choose the one that matches the
user-visible question.

## Success rate, error classes, and the end-of-run tail

At the end of every run the load engine cancels the run context, which
cancels HTTP requests that are still in flight. Each cancelled step is
recorded as an error — typically `context deadline exceeded` — and lands in
`rpc_errors`, lowering `success_rate`. This is expected shutdown behavior,
not a node fault. In the 20 s sample, all 16 VUs were inside a step at the
deadline, so 16 of 95,879 attempts failed: 99.9833% success.

How much this distorts a result depends on how many attempts complete:

- Fast iterations, long runs, and many VUs per wallet make the tail small
  (the sample's 16 / 95,879 ≈ 0.02%).
- Slow confirmed iterations, short runs, or `--receipt-delay`/block times
  around or above 500 ms make each VU spend most of its time inside a step.
  With 16 VUs and 20 s at roughly two iterations per second each, 16
  cancelled in-flight steps are ~2.5% of attempts — enough to fail a strict
  `transaction_success_rate > 99%` assertion.

Practical guidance:

- Prefer a success-rate floor (`transaction_success_rate > 99%`) plus
  targeted buckets (`nonce_errors == 0`, `reverted_transactions < N`) over
  `rpc_errors == 0` when steps wait for confirmation.
- Investigate any RPC errors whose stderr message is not
  `context deadline exceeded` (or `context canceled`). Those are genuine
  transport or RPC failures.
- Keep `--log-level warn` (the default level logs warnings) and inspect
  stderr when a run fails assertions.

In the sample's stderr,
[`examples/results/mock-transfer-sample.stderr.log`](../examples/results/mock-transfer-sample.stderr.log),
all 16 warnings are deadline cancellations during `suggest fees` or
`submit`; the mock rejected nothing.

## Reading the sample, line by line

From [`examples/sample-report.md`](../examples/sample-report.md):

- **95,863 steps in 20.001 s = 4,792.83 TPS.** Each step was one native
  transfer, so this is attempted transfers per second.
- **Success 99.98%.** 95,847 steps were accepted as successful; 16 were
  cancelled at shutdown. Reverted = 0 and nonce errors = 0 because the mock
  never reverts and Web3Load allocated nonces sequentially per wallet.
- **RPC p95 = 2.35 ms, p99 = 4.12 ms.** 95% of submissions completed within
  ~2.4 ms of being sent; the slowest 1% took up to ~4.1 ms. Loopback HTTP is
  fast, so these are small — the interesting part is the p99/p50 ratio
  (~5×) at load.
- **Confirmation p95 = 2.06 ms.** Receipt lookup added well under a
  millisecond on average because the mock made receipts available
  immediately.
- **Gas 21,000.** The intrinsic cost of a plain value transfer.
- **16 RPC errors.** Shutdown cancellations, one per VU, as explained above.
- **4/4 assertions passed**, so the command exited 0.

## Assertions as regression gates

Assertions use the grammar `<metric> <op> <value><unit?>`, with `op` one of
`> < >= <= ==` and unit `%`, `ms`, or `s`. Duration thresholds without a
unit are compared in milliseconds. The available metrics are:

`transaction_success_rate`, `rpc_p50`, `rpc_p95`, `rpc_p99`,
`confirmation_p50`, `confirmation_p95`, `confirmation_p99`, `gas_used_p95`,
`reverted_transactions`, `nonce_errors`, `rpc_errors`.

`web3load run` prints `[PASS]`/`[FAIL]` per assertion after the report and
exits non-zero if any fail, which is what makes the tool usable as a CI
gate. Keep thresholds derived from a recorded baseline with margin; see
[CI/CD integration](ci-cd.md).

## Caveats and common pitfalls

- **Mock numbers are not chain numbers.** A mock that returns receipts
  immediately cannot tell you how a real node behaves under mempool or block
  pressure. Its value is reproducibility, not realism.
- **Localhost shares CPU.** When the load generator and target run on the
  same machine, throughput saturates on local CPU and latency includes
  scheduler noise. This is visible in the sweep's non-monotonic 16-VU point.
- **Wallets must cover peak concurrency.** If `wallets.count` is below the
  peak VU count, VUs share wallets round-robin. Web3Load's nonce manager
  keeps allocations serialized per address, but multiple in-flight
  transactions from one wallet can interact with nonce ordering and
  replacement semantics on real networks. Set `wallets.count` to at least
  the peak VU target.
- **Distributed percentiles are an approximation.** Merged p50/p95/p99 in
  controller output is the maximum of worker percentiles; counts and error
  totals are exact. Aggregate raw worker JSON yourself if you need exact
  percentiles. See [Distributed mode](distributed.md#aggregation-is-an-approximation-for-latency).
- **Read-only steps count as transactions.** `get_balance` adds a step to
  `total_transactions` and `success_rate` with no latency sample. Mixed
  scenarios should be interpreted by step mix, not by the field name.
- **In-memory samples.** The collector stores every latency and gas sample
  in memory; very large or very long runs consume memory proportional to the
  number of completed steps.
- **Console rounding.** The console shows whole milliseconds and rounds
  throughput; use the JSON for exact values.
- **Record context with the numbers.** Commit or archive the scenario, the
  raw JSON, the host/Go/node versions, and whether the target was a mock, a
  local node, or a shared testnet. A TPS number without that context is not
  reproducible.
