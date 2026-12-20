# CI/CD integration

Web3Load is designed to be a pipeline gate: `validate` checks a scenario
without touching the chain, `run` exits non-zero when any scenario assertion
fails, and the raw JSON, HTML report, and structured logs are ordinary
artifacts you can archive or publish.

Two GitHub Actions workflows live in this repository:

| Workflow | Purpose |
|---|---|
| [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | Builds the module, runs `go vet ./...`, and runs `go test ./... -race` (including the mock-RPC tests) on pushes to `main` and pull requests |
| [`.github/workflows/load-smoke.yml`](../.github/workflows/load-smoke.yml) | End-to-end load-test integration example: starts the deterministic mock RPC, runs `examples/mock_evm_transfer.yaml` with assertions as the gate, and uploads result artifacts |

## The committed load-smoke workflow

[`.github/workflows/load-smoke.yml`](../.github/workflows/load-smoke.yml)
runs on pushes to `main`, pull requests, and manual dispatch:

1. Builds `bin/web3load` and `bin/mock-rpc` with Go 1.22.
2. Runs `web3load validate examples/mock_evm_transfer.yaml`.
3. Starts `mock-rpc` on `127.0.0.1:8545` in the background and polls
   `eth_chainId` until it answers `0x7a69` (chain id 31337).
4. Generates 16 throwaway wallets into `bin/wallets.json`. These are
   ordinary local keystore files, not repository secrets.
5. Runs `web3load run examples/mock_evm_transfer.yaml` with `--out`,
   `--html`, and `--progress-interval 0s`. The four assertions in the
   scenario (success rate, RPC p95, confirmation p95, nonce errors) are the
   quality gate: any failure fails the job.
6. Always stops the mock server and uploads `examples/results/ci-results.json`,
   `examples/results/ci-report.html`, and `mock-rpc.log` as the
   `web3load-mock-smoke` artifact.

The mock keeps the gate fast, deterministic, credential-free, and safe to run
on forked pull requests. It proves that the build, scenario parser, wallet
loader, load engine, transaction path, reporting, and assertion exit code
work together; it does **not** test a real chain.

## Using Web3Load in any pipeline

The same pattern works outside GitHub Actions:

```bash
set -euo pipefail

go build -o bin/web3load ./cmd/web3load
go build -o bin/mock-rpc ./examples/mock-rpc
./bin/web3load wallets generate --count 16 --out bin/wallets.json

./bin/mock-rpc --addr 127.0.0.1:8545 --receipt-delay 0ms > mock-rpc.log 2>&1 &
MOCK_PID=$!
trap 'kill "$MOCK_PID" 2>/dev/null || true' EXIT
sleep 1

# Non-zero exit on a failed assertion fails the pipeline step.
./bin/web3load run examples/mock_evm_transfer.yaml \
  --wallets bin/wallets.json \
  --out load-results.json \
  --html load-report.html \
  --progress-interval 0s
```

For GitLab CI, the equivalent job:

```yaml
load-smoke:
  image: golang:1.22
  script:
    - go build -o bin/web3load ./cmd/web3load
    - go build -o bin/mock-rpc ./examples/mock-rpc
    - ./bin/web3load wallets generate --count 16 --out bin/wallets.json
    - ./bin/mock-rpc --addr 127.0.0.1:8545 --receipt-delay 0ms > mock-rpc.log 2>&1 &
    - sleep 1
    - ./bin/web3load run examples/mock_evm_transfer.yaml --wallets bin/wallets.json --out examples/results/ci-results.json --html examples/results/ci-report.html --progress-interval 0s
  artifacts:
    when: always
    paths:
      - examples/results/ci-results.json
      - examples/results/ci-report.html
      - mock-rpc.log
```

## Running against a real node in CI

For an end-to-end test with real EVM execution, run [Anvil](https://book.getfoundry.sh/anvil/)
as a service in the job. This is an example to adapt, not a committed
workflow:

```yaml
  load-anvil:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.22"
      - uses: foundry-rs/foundry-toolchain@v1
      - name: Start Anvil
        run: anvil --host 127.0.0.1 --port 8545 --chain-id 31337 > anvil.log 2>&1 &
      - name: Build CLI
        run: go build -o bin/web3load ./cmd/web3load
      - name: Fund throwaway wallets and run the scenario
        run: |
          sleep 2
          ./bin/web3load wallets generate --count 20 --out bin/wallets.json
          ./bin/web3load wallets fund --wallets bin/wallets.json \
            --from 0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80 \
            --rpc-url http://127.0.0.1:8545 --chain-id 31337 \
            --native 1000000000000000000
          ./bin/web3load run examples/native_transfer.yaml \
            --wallets bin/wallets.json \
            --out results.json --html report.html
      - uses: actions/upload-artifact@v4
        if: always()
        with:
          name: anvil-load-report
          path: |
            results.json
            report.html
            anvil.log
```

Anvil's default funded key (`0xac09…2ff80`) is public test material. Never
put a key that controls real assets in a workflow file or log. For a shared
testnet, store the RPC URL and credentials in your CI secret store, template
the scenario in a prior step, and keep those values out of logs and
artifacts.

## Choosing thresholds for a gate

- **Use scenario assertions for the contract**, for example:
  ```yaml
  assertions:
    - transaction_success_rate > 99%
    - rpc_p95 < 500ms
    - confirmation_p95 < 5s
    - nonce_errors == 0
  ```
  `web3load run` prints per-assertion PASS/FAIL and exits non-zero on any
  failure.
- **Derive numbers from a baseline**, not from hope. Record several runs on
  the runner class you will use, then set thresholds with headroom for
  shared-runner noise. See [Benchmarks](benchmarks.md).
- **End-of-run cancellations are not errors.** Steps still in flight when
  the scenario duration expires are abandoned and left out of the totals, so
  they no longer lower `success_rate` or appear in `rpc_errors` (the historical
  sample predates this fix and shows 16). `rpc_errors == 0` is now meaningful
  for confirmed flows; keep a success-rate floor as well; see
  [Interpreting results](interpreting-results.md#success-rate-error-classes-and-the-end-of-run-tail).
- **Keep scenario durations CI-friendly.** The demo runs for 20 s; the VU
  sweep (about 80 s) belongs in a scheduled benchmark job or manual run, not
  in every pull request.
- **Archive the raw JSON and HTML.** Comparing `throughput_tps`, p95, p99,
  and success rate across commits is what turns a load test into a
  performance regression signal.

## Safety in pipelines

- Generate fresh throwaway wallets per job; never commit `wallets*.json`.
- Keep `safety.allowed_chain_ids` and `safety.max_gas_price_gwei` in shared
  scenarios. `environment: production` prompts for typed confirmation on
  stdin and is intentionally unsuitable for unattended jobs.
- `--dry-run` builds and signs transactions without broadcasting them, which
  is useful for a "does every step still compile and sign" job.
- Prefer the deterministic mock or a local Anvil for pull requests, and put
  real testnet runs on a schedule with restricted credentials.
- Distributed controller/worker mode has no transport encryption or
  authentication; only use it inside a trusted network segment.
