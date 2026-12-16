# Measured results

These files are raw output from `web3load run` against the deterministic
mock EVM RPC described in [`docs/benchmarks.md`](../../docs/benchmarks.md).
They are committed as evidence and as the input to
[`scripts/generate_charts.py`](../../scripts/generate_charts.py).

## Files

| File | What it is |
|---|---|
| `mock-transfer-sample.json` | Raw `report.Result` from the 20 s, 16-VU demo (`examples/mock_evm_transfer.yaml`) |
| `mock-transfer-sample.html` | Self-contained HTML report written by `--html` for the same run |
| `mock-transfer-sample.console.txt` | stdout of the demo run, including `[PASS]` lines |
| `mock-transfer-sample.stderr.log` | stderr of the demo run (the 16 `context deadline exceeded` warnings are shutdown cancellations) |
| `mock-rpc.log` | stderr log of the mock RPC process during the demo run |
| `sweep/vu-001.json` … `vu-064.json` | Raw `report.Result` for each constant-VU level, 10 s per level, VUs = 1, 2, 4, 8, 16, 32, 64 |

`scripts/reproduce_mock_benchmarks.py` writes all of these files (except this
README) and then regenerates `assets/charts/*.svg` from `sweep/vu-*.json`.
Charts are never edited by hand.

## Run record

- Recorded on 2026-12-16 (America/Chicago) on Windows 11 Pro, AMD Ryzen AI 7
  445 (6 cores / 12 threads), 31.2 GB RAM, Go 1.26.7 windows/amd64.
- Mock: chain id 31337, base fee 1 gwei, tip 1 gwei, `--receipt-delay 0ms`.
- Demo: 16 VUs for 20 s → 95,863 iterations, 4,792.83 TPS, 99.9833% success,
  RPC p95 2.35 ms, confirmation p95 2.06 ms, 16 shutdown-cancellation errors.
- Sweep: one 10 s run per level; see the table in
  [`docs/benchmarks.md`](../../docs/benchmarks.md#vu-sweep-10-s-per-level).

The sweep and demo were recorded as separate executions of the same built
binary and mock configuration, minutes apart; run-to-run noise on the shared
host is visible in the sweep's 16-VU throughput point (2,631 TPS) versus the
demo at the same 16 VUs (4,793 TPS). Do not hand-edit these JSON files — edit
the scenario or scripts and rerun the reproducer.
