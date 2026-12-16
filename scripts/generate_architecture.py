#!/usr/bin/env python3
"""Generate assets/architecture.svg from a small declarative layout.

The diagram documents the packages in this repository as they exist at
v0.3 plus the Solana balance/native-transfer workload:

  cmd/web3load -> internal/scenario, internal/load, internal/action,
  internal/txengine, internal/wallet, internal/chain/{evm,solana},
  internal/metrics, internal/report, internal/distributed, internal/plugin

Requires only the Python standard library. Re-run after an architectural
change; the output is committed as assets/architecture.svg.
"""

from __future__ import annotations

from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "assets" / "architecture.svg"

W, H = 1600, 1010
BG = "#081827"
PANEL = "#0d2338"
PANEL_ALT = "#0b1e31"
BORDER = "#2b4d6a"
CYAN = "#7cc4e8"
YELLOW = "#f2c14e"
TEXT = "#eef5fb"
BODY = "#c4d9ea"
MUTED = "#98b9d2"
FAINT = "#6f90aa"

FONT = "Segoe UI, Helvetica, Arial, sans-serif"

parts: list[str] = [
    f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" viewBox="0 0 {W} {H}" role="img" aria-labelledby="arch-title arch-desc">',
    '<title id="arch-title">Web3Load architecture</title>',
    '<desc id="arch-desc">Scenario and wallet inputs feed scenario parsing and action.Connect, then load.Engine runs virtual users through the action registry and txengine.Engine against EVM or Solana adapters and RPC endpoints. Results flow into metrics.Collector, reports, assertions, and optional Prometheus or OpenTelemetry exporters. Plugins and distributed controller/worker mode are optional extensions.</desc>',
    f'<defs><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="{CYAN}"/></marker>'
    f'<marker id="arrow-y" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="{YELLOW}"/></marker></defs>',
    f'<rect width="{W}" height="{H}" fill="{BG}"/>',
    f'<text x="52" y="54" fill="{TEXT}" font-family="{FONT}" font-size="30" font-weight="700">Web3Load architecture</text>',
    f'<text x="52" y="84" fill="{MUTED}" font-family="{FONT}" font-size="14">Single Go binary &#183; one scenario drives virtual users, wallets, transactions, measurements and reports</text>',
]


def box(x: int, y: int, w: int, h: int, title: str, lines: list[str], accent: str = CYAN, fill: str = PANEL) -> None:
    parts.append(
        f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" stroke="{accent}" stroke-width="1.5"/>'
    )
    parts.append(
        f'<rect x="{x}" y="{y}" width="5" height="{h}" rx="2.5" fill="{accent}"/>'
    )
    parts.append(
        f'<text x="{x + 22}" y="{y + 30}" fill="{TEXT}" font-family="{FONT}" font-size="17" font-weight="700">{escape(title)}</text>'
    )
    for i, line in enumerate(lines):
        parts.append(
            f'<text x="{x + 22}" y="{y + 54 + i * 19}" fill="{BODY}" font-family="{FONT}" font-size="12.5">{escape(line)}</text>'
        )


def band(x: int, y: int, label: str) -> None:
    parts.append(
        f'<text x="{x}" y="{y}" fill="{FAINT}" font-family="{FONT}" font-size="11.5" font-weight="700" letter-spacing="1.4">{escape(label)}</text>'
    )


def arrow(points: list[tuple[float, float]], dashed: bool = False, yellow: bool = False) -> None:
    color = YELLOW if yellow else CYAN
    marker = "arrow-y" if yellow else "arrow"
    d = " ".join(f"{'M' if i == 0 else 'L'} {x:g} {y:g}" for i, (x, y) in enumerate(points))
    dash = ' stroke-dasharray="7 5"' if dashed else ""
    parts.append(
        f'<path d="{d}" fill="none" stroke="{color}" stroke-width="2"{dash} marker-end="url(#{marker})"/>'
    )


def label(x: float, y: float, text: str, color: str = MUTED, size: float = 11.5, anchor: str = "middle") -> None:
    parts.append(
        f'<text x="{x:g}" y="{y:g}" text-anchor="{anchor}" fill="{color}" font-family="{FONT}" font-size="{size}">{escape(text)}</text>'
    )


# ---- Band 1: inputs -------------------------------------------------------------------------
band(60, 120, "1  \u00b7  INPUTS AND CONTROL")
box(60, 136, 300, 92, "Scenario YAML", [
    "target, load, wallets, steps",
    "variables, assertions, safety",
])
box(390, 136, 300, 92, "Wallet keystore", [
    "web3load wallets generate / fund",
    "plaintext or scrypt + AES-256-GCM",
])
box(720, 136, 300, 92, "CLI \u2014 cmd/web3load", [
    "validate \u00b7 run \u00b7 report",
    "wallets \u00b7 controller run \u00b7 worker",
])
box(1050, 136, 490, 92, "Design invariants", [
    "Strict YAML: unknown fields (inline private_key included) fail to parse",
    "Keys never in scenarios, logs or plugins; plugins see addresses only",
], accent=YELLOW, fill=PANEL_ALT)

# ---- Band 2: parse, wire, safety ------------------------------------------------------------
band(60, 262, "2  \u00b7  PARSE, CONNECT, GUARD")
box(60, 278, 640, 84, "scenario.ParseFile \u2192 typed Scenario", [
    "internal/scenario: strict YAML \u2192 Scenario{Target, Load, Wallets, Vars, Steps, Asserts, Safety}",
    "validate: schema + required fields; no chain connection and no broadcast",
])
box(720, 278, 380, 84, "action.Connect + wallet.LoadAny", [
    "selects EVM or Solana adapter by target.chain",
    "wires txengine.Engine, nonce manager and safety",
])
box(1130, 278, 410, 84, "Safety guards (scenario.safety + flags)", [
    "chain id check + allowed_chain_ids \u00b7 production confirm prompt",
    "max_spend_per_wallet_native \u00b7 max_gas_price_gwei clamp \u00b7 --dry-run",
], accent=YELLOW, fill=PANEL_ALT)

# ---- Band 3: execution pipeline -------------------------------------------------------------
band(60, 416, "3  \u00b7  EXECUTION")
box(60, 432, 360, 166, "load.Engine", [
    "constant / soak: fixed VU count",
    "ramping / spike / stress: stages",
    "  (spike + stress resolve to stages)",
    "arrival-rate: ticker + max_vus cap",
    "one goroutine per VU, wallet per VU",
    "repeats scenario steps until deadline",
])
box(470, 432, 300, 166, "action registry", [
    "get_balance \u00b7 transfer",
    "erc20_transfer \u00b7 approve",
    "contract_call: any ABI method",
    "per-step retry only if nothing",
    "  was broadcast (no double-send)",
    "Type: action.Action",
])
box(820, 432, 360, 166, "txengine.Engine", [
    "NonceManager: per-wallet, resync",
    "suggest fees, clamp if capped",
    "estimate gas when no fixed limit",
    "sign EIP-1559 dynamic-fee tx",
    "send raw, then poll receipt",
    "submit latency \u2260 confirm latency",
])
box(1230, 432, 310, 166, "chain adapters", [
    "EVM: go-ethereum ethclient",
    "  EIP-1559 signing, pooled HTTP",
    "Solana: solana-go",
    "  native SOL, memo, confirmation",
    "interface: chain.Adapter",
    "new chains plug in here",
])

# ---- Band 4: chain I/O and collection -------------------------------------------------------
band(60, 642, "4  \u00b7  CHAIN I/O, COLLECTION, EXTENSIONS")
box(60, 658, 360, 118, "Design guarantees", [
    "nonce allocation is serialized per address",
    "nonce errors trigger a resync",
    "revert is reported, not retried",
    "safety checks happen before broadcast",
], accent=YELLOW, fill=PANEL_ALT)
box(470, 658, 300, 118, "plugin subprocess (optional)", [
    "--plugin name=path",
    "one JSON line in, one JSON line out",
    "any language; no SDK",
    "returns tx spec or result; host signs",
], accent=CYAN, fill=PANEL_ALT)
box(820, 658, 360, 118, "metrics.Collector", [
    "mutex-guarded in-memory samples",
    "percentiles: p50 / p95 / p99",
    "success, revert, nonce and RPC errors",
    "Snapshot() \u2192 report.Result",
])
box(1230, 658, 310, 118, "RPC endpoints", [
    "EVM JSON-RPC (Anvil, node, testnet)",
    "examples/mock-rpc: deterministic",
    "  local stand-in (docs/benchmarks.md)",
    "Solana RPC / solana-test-validator",
])

# ---- Band 5: outputs, scale-out, reproducibility --------------------------------------------
band(820, 822, "5  \u00b7  OUTPUTS, SCALE-OUT, REPRODUCIBILITY")
box(60, 838, 360, 116, "report + assertions", [
    "WriteConsole \u00b7 WriteJSON \u00b7 WriteHTML",
    "EvaluateAssertions \u2192 PASS/FAIL lines",
    "failed assertion \u2192 non-zero exit code",
    "web3load report re-renders saved JSON",
])
box(470, 838, 300, 116, "optional sinks", [
    "--metrics-addr :9090 \u2192 Prometheus",
    "--otel-endpoint \u2192 OTLP/HTTP spans",
    "structured logs and progress to stderr",
    "Grafana dashboard in deploy/",
], accent=CYAN, fill=PANEL_ALT)
box(820, 838, 360, 116, "distributed mode (optional)", [
    "controller run + N \u00d7 worker",
    "HTTP/JSON: /register, /metrics",
    "disjoint wallet shards, scaled load",
    "counts exact; latency = max p50/p95/p99",
], accent=CYAN, fill=PANEL_ALT)
box(1230, 838, 310, 116, "tests + reproducible demo", [
    "go test ./... -race",
    "examples/mock-rpc + mock_evm_transfer",
    "scripts/reproduce_mock_benchmarks.py",
    "CI: build, vet, tests, load smoke",
], accent=CYAN, fill=PANEL_ALT)

# ---- Arrows ---------------------------------------------------------------------------------
# inputs -> parse/connect
arrow([(210, 228), (210, 278)])                       # Scenario YAML -> ParseFile
arrow([(210, 362), (210, 432)])                       # ParseFile -> load.Engine
arrow([(870, 228), (870, 278)])                       # CLI -> Connect
arrow([(910, 362), (910, 432)])                       # Connect -> txengine (safety wiring)
arrow([(670, 228), (670, 252), (760, 252), (760, 278)], dashed=True)  # keystore -> Connect

# execution chain
arrow([(420, 515), (470, 515)])                       # load.Engine -> action registry
arrow([(770, 515), (820, 515)])                       # action registry -> txengine
arrow([(1180, 515), (1230, 515)])                     # txengine -> adapters

# adapters / txengine -> I/O + collection
arrow([(1385, 598), (1385, 658)])                     # adapters -> RPC endpoints
arrow([(1000, 598), (1000, 658)])                     # txengine -> collector
arrow([(620, 658), (620, 598)], dashed=True)          # plugin -> action registry
arrow([(1385, 776), (1385, 838)], dashed=True)        # RPC endpoints -> mock-rpc/testing

# collector -> reports and optional sinks
arrow([(900, 776), (900, 792), (240, 792), (240, 838)])
arrow([(1000, 776), (1000, 804), (620, 804), (620, 838)])
label(730, 787, "Snapshot()", FAINT, 11)

# parse/validate path
label(530, 394, "validated Scenario passed to run", FAINT, 11)

parts.append("</svg>")
OUT.write_text("\n".join(parts) + "\n", encoding="utf-8")
print(f"wrote {OUT}")
