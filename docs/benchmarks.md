# Performance benchmarks

This page records what Web3Load measured in this repository's reproducible
local scenario. Every number comes from Web3Load's own JSON output from a
real run; raw results are committed under
[`examples/results/`](../examples/results/), and the charts are rendered
directly from those files by
[`scripts/generate_charts.py`](../scripts/generate_charts.py).

> **What this is and is not.** These runs target
> [`examples/mock-rpc`](../examples/mock-rpc): a small deterministic Go
> JSON-RPC server on loopback that validates signatures and nonce order and
> returns receipts but does not execute EVM bytecode. The numbers measure
> Web3Load's client-side flow against that stand-in. They are **not** a
> performance ranking of Ethereum, any L2, or any RPC provider, and they
> should not be quoted as blockchain throughput.

> **Recorded before the cancellation fix.** The runs below were recorded with
> a pre-v1.0 engine that counted in-flight steps cancelled at the run's
> deadline as `rpc_errors`; the success-rate figures and the 16 RPC errors
> include that tail. Current builds exclude end-of-run cancellations (see
> [Interpreting results](interpreting-results.md#success-rate-error-classes-and-the-end-of-run-tail)).

## Reproduce it

Requirements: Go 1.22+ and Python 3.9+ (standard library only). Nothing
leaves localhost and no credentials are needed.

```bash
python scripts/reproduce_mock_benchmarks.py
```

The script:

1. builds `bin/web3load` and `bin/mock-rpc` from this checkout;
2. starts `mock-rpc` on `127.0.0.1:8545` with `--receipt-delay 0ms`;
3. generates throwaway wallets into `bin/mock-wallets.json` (gitignored);
4. runs [`examples/mock_evm_transfer.yaml`](../examples/mock_evm_transfer.yaml)
   (16 VUs, 20 s) and saves `mock-transfer-sample.{json,html,console.txt}`;
5. runs one constant-VU scenario for each of 1, 2, 4, 8, 16, 32, 64 VUs for
   10 s each and writes `examples/results/sweep/vu-NNN.json`;
6. runs `scripts/generate_charts.py`, which rewrites
   `assets/charts/{throughput,latency,p95,p99}.svg` and prints the table
   below.

Useful variations:

```bash
# quick custom sweep; charts are re-rendered from the new results
python scripts/reproduce_mock_benchmarks.py --vus 1,4,16,64 --duration 8

# demo only (about 20 s), keeping the committed sweep and charts
python scripts/reproduce_mock_benchmarks.py --skip-sweep

# re-render charts only from existing examples/results/sweep/*.json
python scripts/reproduce_mock_benchmarks.py --charts-only

# slow receipts, to exercise confirmation polling instead of immediate mining
python scripts/reproduce_mock_benchmarks.py --receipt-delay 100ms   # sweep only; see note below
```

`--receipt-delay` is passed to the mock RPC server. With a delay around or
above Web3Load's 500 ms receipt poll interval, `wait_for_confirmation` steps
dominate each iteration and the demo's 99% success-rate assertion can fail
because in-flight steps cancelled at the 20 s deadline become a larger
fraction of a smaller total (16 VUs → about 32 iterations/s). Use
`--skip-demo` when experimenting with slow receipts.

## Environment for the committed run

| | |
|---|---|
| Date | 2026-12-16 (America/Chicago) |
| Machine | AMD Ryzen AI 7 445, 6 cores / 12 threads, 31.2 GB RAM, Windows 11 Pro (10.0.26300) |
| Go | go1.26.7 windows/amd64 |
| Target | `examples/mock-rpc` on `127.0.0.1:8545`, `--receipt-delay 0ms`, chain id 31337, base fee 1 gwei, tip 1 gwei |
| Client and server | same host, sharing CPU and loopback networking |
| Source | base revision `78160b0` plus the changes in this update (mock RPC, pooled EVM HTTP transport, docs, scripts) |

## Demo run (16 VUs, 20 s)

Scenario: `constant` load, 16 wallets, one native `transfer` per iteration
with `wait_for_confirmation: true`. Full console, JSON, and interpretation:
[`examples/sample-report.md`](../examples/sample-report.md).

| Metric | Value |
|---|---:|
| Iterations (`total_transactions`) | 95,863 |
| Duration | 20.001 s |
| Throughput | 4,792.83 TPS |
| Success rate | 99.9833 % |
| RPC latency p50 / p95 / p99 | 0.78 / 2.35 / 4.12 ms |
| Confirmation latency p50 / p95 / p99 | 0.70 / 2.06 / 3.73 ms |
| Gas average / p95 | 21,000 / 21,000 |
| Reverted / nonce errors / RPC errors | 0 / 0 / 16 |

The 16 RPC errors are one in-flight step per VU cancelled by the run's
context at the 20 s deadline (`context deadline exceeded` in
`examples/results/mock-transfer-sample.stderr.log`), not rejected
transactions.

## VU sweep (10 s per level)

Each level is a fresh Web3Load process using the same workload and the same
long-running mock server. Raw JSON is in
[`examples/results/sweep/`](../examples/results/sweep/); this table is
printed by `scripts/generate_charts.py` from those files. Latencies are
milliseconds; `RPC` is submission (send) latency and `Confirm` is the wait
for a receipt.

| VUs | Iterations | Duration (s) | Throughput (TPS) | Success (%) | RPC p50 | RPC p95 | RPC p99 | Confirm p50 | Confirm p95 | Confirm p99 |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 7,779 | 10.00 | 777.9 | 99.99 | 0.53 | 0.78 | 1.19 | 0.53 | 0.63 | 0.90 |
| 2 | 14,662 | 10.00 | 1,466.2 | 99.99 | 0.53 | 1.08 | 2.00 | 0.53 | 0.78 | 2.06 |
| 4 | 17,395 | 10.00 | 1,739.2 | 99.98 | 0.55 | 1.51 | 2.52 | 0.54 | 1.23 | 2.40 |
| 8 | 31,066 | 10.00 | 3,106.3 | 99.98 | 0.61 | 1.78 | 3.04 | 0.58 | 1.63 | 2.69 |
| 16 | 26,319 | 10.00 | 2,631.3 | 99.95 | 1.15 | 4.33 | 9.03 | 1.08 | 4.03 | 8.05 |
| 32 | 31,841 | 10.00 | 3,182.9 | 99.90 | 1.75 | 7.74 | 17.34 | 1.65 | 7.23 | 16.12 |
| 64 | 46,796 | 10.00 | 4,678.4 | 99.87 | 2.67 | 9.94 | 17.05 | 2.53 | 9.44 | 16.32 |

### Throughput

![Measured throughput vs offered VUs](../assets/charts/throughput.svg)

Throughput rises from 778 TPS at 1 VU to 4,678 TPS at 64 VUs — about 6× the
load for 64× the offered VUs. The generator is CPU-bound because it signs
every transaction, and the mock server shares the same machine. The 16-VU
level being lower than the 8-VU level (2,631 vs 3,106 TPS) is run-to-run
host noise on a single 10 s sample per level, not a cliff; the demo run at
the same 16 VUs, measured minutes later, reached 4,793 TPS.

### Median latency

![Median RPC submission and confirmation latency vs offered VUs](../assets/charts/latency.svg)

### p95 latency

![p95 RPC submission and confirmation latency vs offered VUs](../assets/charts/p95.svg)

### p99 latency

![p99 RPC submission and confirmation latency vs offered VUs](../assets/charts/p99.svg)

## Observations

- **Latency grows with concurrency.** RPC submit p99 increases from
  1.19 ms at 1 VU to 17.05 ms at 64 VUs, while p50 stays between 0.53 and
  2.67 ms. Tail latency, not the median, is the first clear signal of queueing
  on this loopback setup.
- **Confirmation tracks submission here.** The mock makes receipts available
  immediately, so confirmation latency is only slightly greater than
  submission latency. On a real chain with block times of seconds, the
  confirmation series is dominated by inclusion time and is the number that
  matters for user-facing flows.
- **Success rate is high, with a deterministic tail.** Success falls from
  99.99% to 99.87% as VUs increase because at the end of each 10 s run one
  in-flight step per VU is cancelled and counted as an RPC error, while total
  steps grow with throughput. Those errors are the `context deadline
  exceeded` warnings in the per-level stderr; they are not transaction
  rejections.
- **Single samples are noisy.** Every level is one 10 s run. Shared-host
  effects (background processes, CPU frequency, GC) at this scale are larger
  than the differences between adjacent low-VU levels. The demo (4,793 TPS)
  and the 16-VU sweep point (2,631 TPS) are the same workload and VU count
  measured minutes apart. Treat the shape (throughput up, tails up) as the
  result and exact TPS values as one sample.

## HTTP connection pooling change

Running the sweep uncovered a client-side problem that had nothing to do
with the mock: Go's default `http.Transport` keeps only two idle connections
per host. Beyond two concurrent VUs, connections were closed after requests
and reopened on the next call. A 5 s / 16-VU run against the mock left
~4,250 sockets in `TIME_WAIT` on this Windows host (dynamic port range
16,384), and a later run failed with
`connectex: Only one usage of each socket address ... normally permitted`
— ephemeral port exhaustion misclassified as RPC errors.

`internal/chain/evm/adapter.go` now uses an `http.Transport` cloned from the
default with `MaxIdleConns` and `MaxIdleConnsPerHost` set to 4096. In a
repeated 5 s / 16-VU A/B at the time, `TIME_WAIT` sockets after the run
dropped from 4,250 to 2. Throughput in that immediate A/B was about the same
(~610 TPS both), so the pooling change is a stability fix rather than the
cause of the higher later numbers; it removes TCP churn and the risk of
port exhaustion in longer local runs.

## How to benchmark a real chain instead

1. Point `target.rpc_url` at Anvil, Hardhat, a fork, a testnet, or your own
   node; set `target.chain_id` to the expected id (Web3Load refuses a
   mismatch) and keep `environment` out of `production`.
2. Run Web3Load and the node on separate machines or at least separate CPU
   budgets; otherwise the generator's signing load and the node compete for
   the same cores.
3. Prefer `wait_for_confirmation: true` and assertions on
   `confirmation_p95`/`confirmation_p99`; fire-and-forget runs only measure
   submission.
4. Run each level for minutes, repeat it, and report the spread — not one
   10 s sample.
5. Keep `safety.max_gas_price_gwei`, `safety.allowed_chain_ids`, and
   `safety.max_spend_per_wallet_native` set; use `--dry-run` first.

See [Interpreting results](interpreting-results.md) for definitions and
[Examples](examples.md) for the scenario index.
