# Web3Load

![Web3Load — Blockchain Infrastructure Performance Testing](assets/cover.png)

[![CI](https://github.com/alxtikhonov/web3load/actions/workflows/ci.yml/badge.svg)](https://github.com/alxtikhonov/web3load/actions/workflows/ci.yml)
[![Load smoke](https://github.com/alxtikhonov/web3load/actions/workflows/load-smoke.yml/badge.svg)](https://github.com/alxtikhonov/web3load/actions/workflows/load-smoke.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/alxtikhonov/web3load)](https://goreportcard.com/report/github.com/alxtikhonov/web3load)
[![Go Reference](https://pkg.go.dev/badge/github.com/web3load/web3load.svg)](https://pkg.go.dev/github.com/web3load/web3load)
![Go version](https://img.shields.io/github/go-mod/go-version/alxtikhonov/web3load)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Status](https://img.shields.io/badge/status-v0.3-blue)

**Load testing for blockchain infrastructure — the way k6 does it for APIs.**

Web3Load is an open-source, single-binary load testing framework built for
Web3: RPC nodes, smart contracts, and real user flows like swaps, mints, and
transfers — not generic HTTP requests wearing a blockchain costume.

Wallets, nonces, gas, and transaction confirmation are first-class concepts
in the scenario language and the execution engine, not something you script
by hand on top of ethers.js/web3.py every time.

## Problem Statement

Load-testing a blockchain backend is not the same as load-testing a REST API.
A generic HTTP load generator can time a POST to an RPC endpoint, but it has
no concept of:

- a transaction being **submitted** versus **confirmed** — the RPC returning a
  hash says nothing about inclusion, gas used, or whether the transaction
  reverted;
- **nonce management** across many concurrent wallets, where one collision
  makes every later transaction from that wallet fail;
- **gas estimation, fee caps, and spend limits** that must be enforced before
  anything is broadcast;
- **keystores and signing** that keep private keys out of test scripts and
  logs;
- realistic Web3 traffic shapes — ramping, spikes, stress staircases, soak
  runs, and fixed arrival rates — plus assertions that gate a release.

### Why not k6 / Locust / JMeter?

They treat an RPC call as just another HTTP request. Web3Load knows the
difference between a transaction being *submitted* and being *confirmed*,
manages nonces safely across thousands of concurrent wallets without
collisions, and reports gas economics and revert rates as first-class
metrics — not something you bolt on yourself in every project.

## Solution

Web3Load is a Go CLI that turns a declarative scenario into signed,
nonce-correct transactions and an evidence-backed report:

- **Scenarios as YAML** (`web3load validate` / `run`) with six load models,
  five EVM actions, variable substitution, per-step retries, assertions, and
  a `safety` block. Unknown fields are rejected, so an inline private key
  fails to parse.
- **A transaction-aware engine**: per-wallet nonce allocation with automatic
  resync, EIP-1559 fee suggestion with a gas-price clamp, gas estimation,
  local signing, submission, and receipt polling that records confirmation
  latency, gas used, and reverts separately from submission.
- **Reports built for decisions**: console, raw JSON, and a self-contained
  HTML report; p50/p95/p99 latency for RPC submission and confirmation;
  success, revert, nonce, and RPC error counts; assertion pass/fail exit
  codes for CI.
- **Operability**: encrypted keystores, structured logs, Prometheus metrics
  with a Grafana dashboard, OpenTelemetry traces, controller/worker
  distributed runs, and subprocess plugins.
- **Reproducibility without a node**: [`examples/mock-rpc`](examples/mock-rpc)
  is a small deterministic EVM JSON-RPC stand-in, and
  [`scripts/reproduce_mock_benchmarks.py`](scripts/reproduce_mock_benchmarks.py)
  regenerates the sample report and charts in this repository from scratch.

**Status (v0.3).** EVM workloads are implemented and have been validated by
the project against [Anvil](https://book.getfoundry.sh/anvil/). All six load
models (constant/ramping/spike/stress/soak/arrival-rate), encrypted
keystores, retry policies, structured logs, OpenTelemetry tracing, the
Grafana dashboard, HTML reports, enforced dry-run/gas-price safety limits,
distributed mode ([docs/distributed.md](docs/distributed.md)), and the
subprocess plugin system ([docs/plugins.md](docs/plugins.md)) are in this
tree. [Solana balance reads and native SOL transfers](docs/solana.md) are
also implemented; SPL tokens and arbitrary Solana program instructions are
not.

## Live Demo or Sample Output

There is no hosted live demo — Web3Load is a CLI. You can reproduce the
committed sample in about 20 seconds with no node, no credentials, and no
network access beyond localhost:

```bash
# terminal 1: deterministic local mock EVM JSON-RPC
go run ./examples/mock-rpc --addr 127.0.0.1:8545

# terminal 2: throwaway wallets + demo scenario
go run ./cmd/web3load wallets generate --count 16 --out wallets.json
go run ./cmd/web3load run examples/mock_evm_transfer.yaml \
  --wallets wallets.json --out results.json --html report.html
```

Or run the full demo + VU sweep + chart regeneration with one command:

```bash
python scripts/reproduce_mock_benchmarks.py
```

Real measured console output from `examples/mock_evm_transfer.yaml` on
2026-12-16 (16 VUs, 20 s, Windows 11, Ryzen AI 7 445, Go 1.26.7; target is the
mock RPC on loopback, **not** a real chain):

```text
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

The 16 RPC errors are in-flight steps cancelled at the 20 s deadline (one per
VU), not rejected transactions — see
[Interpreting results](docs/interpreting-results.md#success-rate-error-classes-and-the-end-of-run-tail).

![Web3Load HTML report for the sample run](assets/screenshots/sample-report.png)

- Full write-up, environment, and interpretation:
  [`examples/sample-report.md`](examples/sample-report.md)
- Raw artifacts: [`mock-transfer-sample.json`](examples/results/mock-transfer-sample.json),
  [`mock-transfer-sample.html`](examples/results/mock-transfer-sample.html),
  [`mock-transfer-sample.console.txt`](examples/results/mock-transfer-sample.console.txt)
- All charts and the VU sweep: [docs/benchmarks.md](docs/benchmarks.md)

## Architecture

![Web3Load architecture](assets/architecture.svg)

A single Go binary parses the scenario strictly, wires the selected chain
adapter and `txengine.Engine`, and runs VUs through the action registry.
Actions call only the transaction engine for signing and submission; every
step outcome flows into one `metrics.Collector`, whose `Snapshot()` feeds the
console, JSON, HTML, assertions, and optional Prometheus exporter. The mock
RPC, plugins, and distributed controller/worker mode sit at the edges as
optional components.

See [docs/architecture.md](docs/architecture.md) for the package map, run
lifecycle, load-model scheduling, transaction/nonce flow, reporting
formulas, and extension boundaries. The diagram is generated by
[`scripts/generate_architecture.py`](scripts/generate_architecture.py).

## Key Features

- `web3load validate` / `run` / `wallets generate` / `wallets fund` / `report`
- `web3load controller run` / `worker` — shard a scenario and its wallets across N processes; see [docs/distributed.md](docs/distributed.md)
- Load models: `constant`, `ramping`, `spike`, `stress`, `soak`, `arrival-rate` — see [docs/dsl-reference.md](docs/dsl-reference.md#load-models)
- Actions: `get_balance`, `transfer`, `erc20_transfer`, `approve`, `contract_call`, each retryable via a per-step `retry` policy that is safe against double-broadcast
- EVM chain adapter (works against any EVM-compatible RPC; project examples target Anvil) with pooled HTTP connections
- Solana chain adapter for native SOL balance reads and transfers, pinned by genesis hash — see [docs/solana.md](docs/solana.md)
- Nonce management safe under concurrent virtual users, with automatic resync on a nonce mismatch
- Plaintext or encrypted (scrypt + AES-256-GCM) keystores
- `--dry-run` that never broadcasts, and `safety.max_gas_price_gwei` that clamps the fee cap rather than just rejecting
- Console, JSON, and self-contained HTML reports (`--html`), scenario assertions with pass/fail exit code
- Structured logs (`--log-level`, `--log-format`) and periodic progress snapshots (`--progress-interval`) — see [docs/observability.md](docs/observability.md)
- Prometheus `/metrics` endpoint with an auto-provisioned Grafana dashboard ([deploy/grafana](deploy/grafana)), and OpenTelemetry trace export (`--otel-endpoint`)
- Subprocess plugins (`--plugin name=path`) for custom step logic beyond what `contract_call` expresses — see [docs/plugins.md](docs/plugins.md)
- Deterministic local mock EVM RPC ([examples/mock-rpc](examples/mock-rpc)), a reproducible demo scenario, one-command benchmark reproduction, and a load-smoke CI workflow
- Sample artifacts and guides: [sample report](examples/sample-report.md), [example index](docs/examples.md), [benchmarks](docs/benchmarks.md), [interpreting results](docs/interpreting-results.md), [CI/CD integration](docs/ci-cd.md)

Not yet: SPL tokens, arbitrary Solana program instructions, and full
distributed exact-percentile aggregation. See [Known Limitations](#known-limitations).

## Technology Stack

| Area | Used here |
|---|---|
| Language / runtime | Go (module `go 1.22`; CI on Go 1.22, sample run on Go 1.26.7) |
| CLI | [`spf13/cobra`](https://github.com/spf13/cobra) |
| EVM | [`ethereum/go-ethereum`](https://github.com/ethereum/go-ethereum) v1.14.11 (`ethclient`, EIP-1559 signing, ABI encoding, crypto) over a pooled `net/http` transport |
| Solana | [`gagliardetto/solana-go`](https://github.com/gagliardetto/solana-go) v1.14.0 |
| Scenario config | `gopkg.in/yaml.v3` with strict field decoding |
| Keystore crypto | `golang.org/x/crypto` scrypt + AES-256-GCM, secp256k1 via go-ethereum |
| Observability | `prometheus/client_golang`, OpenTelemetry Go SDK + OTLP/HTTP exporter, `log/slog` |
| Distributed mode / plugins | Go standard library `net/http` + `encoding/json`; plugin stdio uses one JSON line per message |
| Deployment assets | Docker Compose, Prometheus, Grafana provisioning in [`deploy/`](deploy) |
| CI/CD | GitHub Actions: [`ci.yml`](.github/workflows/ci.yml) (build, vet, `go test ./... -race`) and [`load-smoke.yml`](.github/workflows/load-smoke.yml) (mock-RPC load gate) |
| Charts / diagram / mock | `examples/mock-rpc` (Go), Python 3 standard-library generators in [`scripts/`](scripts) writing SVG/HTML artifacts |

## Quick Start

Requirements: Go 1.22 or newer. An EVM node such as
[Anvil](https://book.getfoundry.sh/anvil/) is optional; Python 3.9+ is only
needed for the benchmark/chart scripts.

### Option A — no node: deterministic mock RPC

```bash
# terminal 1
go run ./examples/mock-rpc --addr 127.0.0.1:8545

# terminal 2
go run ./cmd/web3load wallets generate --count 16 --out wallets.json
go run ./cmd/web3load validate examples/mock_evm_transfer.yaml
go run ./cmd/web3load run examples/mock_evm_transfer.yaml \
  --wallets wallets.json --out results.json --html report.html
```

### Option B — real EVM execution with Anvil

```bash
# 1. local EVM node
anvil

# 2. generate + fund test wallets
go run ./cmd/web3load wallets generate --count 20 --out wallets.json
go run ./cmd/web3load wallets fund \
  --wallets wallets.json \
  --from 0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80 \
  --native 1000000000000000000

# 3. validate and run a scenario
go run ./cmd/web3load validate examples/native_transfer.yaml
go run ./cmd/web3load run examples/native_transfer.yaml \
  --wallets wallets.json \
  --out results.json

# 4. re-render a saved result
go run ./cmd/web3load report results.json
```

`--from` above is Anvil's well-known default account #0 — never use it, or
any key committed to a repo, on a network holding real funds. One command
reproduces the mock demo, VU sweep, and charts:
`python scripts/reproduce_mock_benchmarks.py`.

### Declarative scenarios

```yaml
load:
  type: ramping
  stages:
    - { duration: 2m, target: 10 }
    - { duration: 6m, target: 1000 }

steps:
  - action: approve
    token: ${usdc}
    spender: ${router}
    amount: "1000000000"

  - action: contract_call
    contract: ${router}
    abi_file: abis/UniswapV2Router.json
    method: swapExactTokensForTokens
    args: [100000000, 0, ["${usdc}", "${weth}"], "${wallet.address}", 1893456000]

assertions:
  - transaction_success_rate > 99%
  - rpc_p95 < 500ms
  - confirmation_p95 < 30s
```

`contract_call` is the general escape hatch: any ABI method on any contract
can be driven from a scenario without a core code change. `approve` and
`transfer` are just pre-baked conveniences over the same mechanism. See
[docs/dsl-reference.md](docs/dsl-reference.md) for the full schema and
[docs/examples.md](docs/examples.md) for the scenario index.

### Distributed across multiple processes

```bash
web3load controller run scenario.yaml --wallets wallets.json --workers 3 --listen :7700
# on each worker:
web3load worker --controller http://<controller-host>:7700
```

Each worker gets a disjoint slice of the wallets and a proportionally
scaled-down load target, runs the same engine `run` does, and streams
progress back for the controller to aggregate. See
[docs/distributed.md](docs/distributed.md) — including why this is
HTTP/JSON rather than gRPC, and why it needs a trusted network.

### Plugins

```bash
go build -o deadline ./examples/plugins/deadline
web3load run examples/plugin_deadline.yaml --plugin deadline=./deadline
```

A plugin is a subprocess speaking one line of JSON in, one line of JSON
out — any language, no SDK. It returns either a transaction spec (the host
builds, signs, and submits it — a plugin never sees a private key) or a
plain result. See [docs/plugins.md](docs/plugins.md).

## Performance Benchmarks

The committed numbers are **measured against the deterministic mock RPC on
loopback**, not against a real blockchain. Re-run
`python scripts/reproduce_mock_benchmarks.py` to regenerate every result and
chart; full methodology, environment, caveats, and a connection-pooling
story are in [docs/benchmarks.md](docs/benchmarks.md).

Demo (`examples/mock_evm_transfer.yaml`: 16 VUs, 20 s, 16 wallets, native
transfers with confirmation; recorded 2026-12-16):

| Iterations | Duration | Throughput | Success | RPC p50 / p95 / p99 | Confirm p50 / p95 / p99 |
|---:|---:|---:|---:|---:|---:|
| 95,863 | 20.001 s | 4,792.83 TPS | 99.9833 % | 0.78 / 2.35 / 4.12 ms | 0.70 / 2.06 / 3.73 ms |

VU sweep (10 s per level, same workload and mock):

| VUs | Iterations | Throughput (TPS) | Success (%) | RPC p95 (ms) | RPC p99 (ms) | Confirm p95 (ms) | Confirm p99 (ms) |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 7,779 | 777.9 | 99.99 | 0.78 | 1.19 | 0.63 | 0.90 |
| 2 | 14,662 | 1,466.2 | 99.99 | 1.08 | 2.00 | 0.78 | 2.06 |
| 4 | 17,395 | 1,739.2 | 99.98 | 1.51 | 2.52 | 1.23 | 2.40 |
| 8 | 31,066 | 3,106.3 | 99.98 | 1.78 | 3.04 | 1.63 | 2.69 |
| 16 | 26,319 | 2,631.3 | 99.95 | 4.33 | 9.03 | 4.03 | 8.05 |
| 32 | 31,841 | 3,182.9 | 99.90 | 7.74 | 17.34 | 7.23 | 16.12 |
| 64 | 46,796 | 4,678.4 | 99.87 | 9.94 | 17.05 | 9.44 | 16.32 |

| Throughput vs offered load | Median latency vs offered load |
|---|---|
| ![Throughput chart](assets/charts/throughput.svg) | ![Median latency chart](assets/charts/latency.svg) |
| **p95 latency** | **p99 latency** |
| ![p95 latency chart](assets/charts/p95.svg) | ![p99 latency chart](assets/charts/p99.svg) |

How to read this: throughput rises with offered VUs while tail latency
grows (RPC p99 from 1.19 ms at 1 VU to ~17 ms at 32–64 VUs), and
confirmation latency tracks submission because the mock returns receipts
immediately. The sweep's 16-VU point (2,631 TPS) is lower than the demo at
the same 16 VUs (4,793 TPS) minutes later — single 10 s samples on a shared
host are noisy; the shape, not individual TPS values, is the takeaway. A
real chain benchmark needs a real node, separate load-generator CPU, and
minutes-long levels (see [docs/benchmarks.md](docs/benchmarks.md#how-to-benchmark-a-real-chain-instead)).

## Testing

```bash
go build ./...
go vet ./...
go test ./...            # add -race on a runner with cgo/race support, as CI does
```

The suite covers scenario validation, strict parsing, load sharding and
stage resolution, the load engine and arrival-rate scheduler, txengine
safety/dry-run behavior, nonce management, wallet encryption/sharding and
Solana wallet helpers, action/plugin integration, report console/JSON/HTML
and assertions, distributed controller behavior, the plugin process
protocol, the Solana adapter, and the mock RPC server's JSON-RPC surface
through go-ethereum's `ethclient`.

The deterministic end-to-end check used in CI and locally:

```bash
go build -o bin/web3load ./cmd/web3load
go build -o bin/mock-rpc ./examples/mock-rpc
./bin/web3load wallets generate --count 16 --out bin/wallets.json
./bin/mock-rpc --addr 127.0.0.1:8545 --receipt-delay 0ms &
./bin/web3load run examples/mock_evm_transfer.yaml \
  --wallets bin/wallets.json --out results.json --html report.html
```

A failed scenario assertion makes `web3load run` exit non-zero. GitHub
Actions runs two workflows: [`ci.yml`](.github/workflows/ci.yml) (build,
vet, `go test ./... -race`) and
[`load-smoke.yml`](.github/workflows/load-smoke.yml) (the mock-RPC load gate
with uploaded JSON/HTML/log artifacts). See
[docs/ci-cd.md](docs/ci-cd.md) for the workflow walkthrough and a GitLab CI
equivalent.

## Design Decisions & Trade-offs

- **Scenario-first, not script-first.** A strict YAML schema keeps wallets,
  nonces, gas, confirmation, and assertions declarative and reviewable. The
  trade-off is no inline arbitrary code; `contract_call` plus subprocess
  plugins cover custom logic without growing the core DSL.
- **Submission and confirmation are separate measurements.** Mixing them
  hides whether a bottleneck is the RPC ingress or the chain. The engine
  polls receipts every 500 ms up to 60 s, which is simple and portable; the
  trade-off is up to ~500 ms added confirmation granularity.
- **Nonce safety over parallel throughput per wallet.** Allocations are
  serialized per address and resynced on mismatch. VUs are expected to have
  distinct wallets at peak concurrency (`wallets.count` ≥ peak VUs).
- **Retry only before broadcast.** A step is retried only when no `tx_hash`
  exists; a submitted transaction is never retried even if confirmation
  times out. This sacrifices automatic recovery from dropped transactions to
  avoid double-sends.
- **HTTP/JSON instead of gRPC for distributed mode and plugins.** Avoids a
  protoc toolchain and JSON/gob type-registration pitfalls, at the cost of no
  streaming, multiplexing, or built-in auth/TLS. Both features are intended
  for trusted networks and modest control-plane traffic.
- **Local mock RPC instead of requiring Anvil for every demo.** Makes the
  sample reproducible in CI and on any laptop; the explicit trade-off is that
  it does not execute bytecode, never reverts, and cannot stand in for
  chain-level performance.
- **Pooled EVM HTTP connections (up to 4096 idle per host).** Go's default
  two idle connections per host caused per-request TCP churn and ephemeral
  port exhaustion in longer local runs. The memory cost of a larger idle pool
  is paid only as connections are actually opened.
- **In-memory latency samples.** Keeps percentile computation exact and the
  implementation simple; memory grows with completed steps, so very large
  soaks need more memory than a streaming histogram would.
- **Distributed percentiles are the maximum across workers.** Exact merging
  is impossible without raw samples; counts and error totals are exact. The
  trade-off favors shipping a correct-looking conservative bound now over a
  histogram/t-digest protocol.
- **One subprocess per plugin, calls serialized.** Simple, language-agnostic
  protocol; a plugin can become the throughput ceiling for very high-VU
  scenarios, so it is meant for custom logic, not the hot path.
- **Benchmarks are labeled by target.** Mock loopback numbers are reported
  as such and never presented as chain benchmarks; the raw JSON and
  reproduction script are committed so anyone can re-measure.

## Known Limitations

- **Chains and actions:** EVM workloads plus Solana balance reads and native
  SOL transfers. SPL tokens and arbitrary Solana program instructions are not
  implemented. EVM contract actions need the contracts deployed or forked;
  the DEX example uses mainnet addresses intended for a fork.
- **Benchmark scope:** committed performance numbers use a mock RPC on
  loopback; they do not model mempool, block production, reverts, or provider
  limits. Single 10 s sweep samples on a shared host vary run to run.
- **End-of-run cancellation tail:** in-flight steps cancelled when the
  scenario duration ends are counted as RPC errors and lower the success
  rate. This is most visible with short runs or slow confirmation polling;
  avoid `rpc_errors == 0` as a strict gate for confirmed flows.
- **Distributed mode:** no transport encryption or authentication
  (assignment messages carry wallet keys), no worker auto-discovery, no
  shard reassignment if a worker dies, no distributed equivalent of
  `--dry-run`, and latency percentiles are approximated as the maximum
  across workers.
- **Arrival-rate:** `pre_allocated_vus` is accepted for schema compatibility
  but not used; ticks that arrive while `max_vus` is saturated are dropped
  and logged, not queued.
- **Plugins:** one subprocess per plugin with serialized calls; no plugin
  discovery, versioning, or streaming/partial responses.
- **Metrics storage:** latency and gas samples are kept in memory; no
  streaming quantile estimator, so memory use scales with completed steps.
- **RPC rate limiting:** `internal/rpc` ships retry-with-backoff; a token
  bucket rate limiter for third-party RPC providers is not implemented.
- **Keystore defaults:** keystores are plaintext unless a password/env var is
  supplied; treat any `wallets.json` as a secret.
- **Solana funding:** automated Solana wallet funding is not included; use
  the Solana CLI to airdrop to test validators.

## Roadmap

| Version | Focus |
|---|---|
| v0.1 | MVP: constant/ramping load, EVM, wallet+nonce management, core actions |
| v0.2 | ✅ all six load models, encrypted keystores, retry policies, structured logs, OpenTelemetry tracing, Grafana dashboard |
| v0.3 | ✅ HTML reports, full dry-run/gas-price enforcement, distributed mode, plugin system |
| v1.0 | Stable DSL/schema, broader Solana program coverage, adapter conformance suite, docs site, exact distributed latency aggregation |

## Security

Private keys never appear in logs or scenario files — only keystore
references. Keystores are plaintext by default; pass `--password` (or set
`WEB3LOAD_KEYSTORE_PASSWORD`) to `wallets generate` to encrypt at rest
(scrypt + AES-256-GCM). Either way, treat `wallets.json` like a secret.
`production` environments require an explicit typed confirmation before any
transaction is broadcast. See [docs/security.md](docs/security.md).

## Contributing

New chains and actions plug in through the `chain.Adapter` and
`action.Action` interfaces — no core engine changes required. See
[docs/adapters.md](docs/adapters.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
Start with [docs/examples.md](docs/examples.md) for runnable scenarios and
[docs/architecture.md](docs/architecture.md) for the package boundaries.

## License

[MIT](LICENSE)
