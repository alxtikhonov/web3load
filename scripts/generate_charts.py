#!/usr/bin/env python3
"""Render the benchmark charts in assets/charts/ from real Web3Load runs.

Reads every vu-<N>.json written by `web3load run` into a sweep directory
(default: examples/results/sweep/) and writes four self-contained SVGs:

    throughput.svg   measured throughput vs offered virtual users
    latency.svg      median (p50) RPC submission vs confirmation latency
    p95.svg          p95 RPC submission vs confirmation latency
    p99.svg          p99 RPC submission vs confirmation latency

Only the Python standard library is required. The numbers are read directly
from Web3Load's JSON results; nothing is interpolated or hand-entered.

Usage:
    python scripts/generate_charts.py
    python scripts/generate_charts.py --sweep-dir examples/results/sweep --out-dir assets/charts
"""

from __future__ import annotations

import argparse
import json
import math
import re
import sys
from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

# Palette follows assets/cover.png: dark navy canvas, cyan and yellow series.
BG = "#081827"
PANEL = "#0b2033"
GRID = "#1b3a55"
AXIS = "#3d5d78"
TEXT = "#eef5fb"
MUTED = "#9dbfd8"
FAINT = "#7396b0"
CYAN = "#7cc4e8"
YELLOW = "#f2c14e"

WIDTH = 960
HEIGHT = 600
LEFT, RIGHT, TOP, BOTTOM = 92, 912, 118, 502
PLOT_W = RIGHT - LEFT
PLOT_H = BOTTOM - TOP
PAD_X = 36  # keep the first/last marker off the y-axis / right edge

FOOTER = (
    "Measured by Web3Load against examples/mock-rpc over loopback \u00b7 "
    "deterministic mock EVM, not a real-chain benchmark \u00b7 data: examples/results/sweep/"
)


def fmt(value: float, decimals: int = 1) -> str:
    return f"{value:,.{decimals}f}"


def nice_ceiling(value: float) -> float:
    """Smallest 'nice' axis maximum (1/2/2.5/5 * 10^n) above value."""
    if value <= 0:
        return 1.0
    target = value * 1.08
    exponent = math.floor(math.log10(target))
    base = 10 ** exponent
    for step in (1.0, 2.0, 2.5, 5.0, 10.0):
        if step * base >= target:
            return step * base
    return 10.0 * base


def axis_label(value: float, maximum: float) -> str:
    if maximum >= 100:
        return f"{value:,.0f}"
    if maximum >= 10:
        return f"{value:,.1f}".rstrip("0").rstrip(".")
    return f"{value:.2f}".rstrip("0").rstrip(".")


def load_runs(sweep_dir: Path) -> list[dict]:
    runs = []
    pattern = re.compile(r"^vu-(\d+)\.json$")
    for path in sorted(sweep_dir.glob("vu-*.json")):
        match = pattern.match(path.name)
        if not match:
            continue
        with path.open(encoding="utf-8") as handle:
            result = json.load(handle)
        runs.append({"vus": int(match.group(1)), "path": path, "result": result})
    runs.sort(key=lambda run: run["vus"])
    if not runs:
        raise SystemExit(f"no vu-<N>.json files found in {sweep_dir}")
    return runs


def x_positions(count: int) -> list[float]:
    if count == 1:
        return [LEFT + PLOT_W / 2]
    return [LEFT + PAD_X + i * (PLOT_W - 2 * PAD_X) / (count - 1) for i in range(count)]


def svg_shell(title: str, subtitle: str) -> list[str]:
    return [
        '<?xml version="1.0" encoding="UTF-8"?>',
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{WIDTH}" height="{HEIGHT}" '
        f'viewBox="0 0 {WIDTH} {HEIGHT}" role="img" aria-label="{escape(title)}">',
        f"<title>{escape(title)}</title>",
        f"<desc>{escape(subtitle)} {escape(FOOTER)}</desc>",
        f'<rect width="{WIDTH}" height="{HEIGHT}" fill="{BG}"/>',
        f'<rect x="{LEFT}" y="{TOP}" width="{PLOT_W}" height="{PLOT_H}" fill="{PANEL}"/>',
        f'<text x="48" y="54" fill="{TEXT}" font-family="Segoe UI, Helvetica, Arial, sans-serif" '
        f'font-size="27" font-weight="700">{escape(title)}</text>',
        f'<text x="48" y="84" fill="{MUTED}" font-family="Segoe UI, Helvetica, Arial, sans-serif" '
        f'font-size="14">{escape(subtitle)}</text>',
        f'<text x="48" y="580" fill="{FAINT}" font-family="Segoe UI, Helvetica, Arial, sans-serif" '
        f'font-size="12">{escape(FOOTER)}</text>',
    ]


def render_chart(
    runs: list[dict],
    title: str,
    subtitle: str,
    y_label: str,
    series: list[tuple[str, str, list[float]]],
    label_points: bool = False,
) -> str:
    """Render one line chart as an SVG document.

    series: list of (legend label, color, values aligned with runs).
    """
    xs = x_positions(len(runs))
    maximum = nice_ceiling(max(max(values) for _, _, values in series))
    parts = svg_shell(title, subtitle)
    font = 'font-family="Segoe UI, Helvetica, Arial, sans-serif"'

    def y_pos(value: float) -> float:
        return BOTTOM - (value / maximum) * PLOT_H

    # Horizontal grid + y ticks.
    ticks = 5
    for i in range(ticks + 1):
        value = maximum * i / ticks
        y = y_pos(value)
        parts.append(
            f'<line x1="{LEFT}" y1="{y:.2f}" x2="{RIGHT}" y2="{y:.2f}" stroke="{GRID}" stroke-width="1"/>'
        )
        parts.append(
            f'<text x="{LEFT - 12}" y="{y + 4:.2f}" text-anchor="end" fill="{MUTED}" {font} '
            f'font-size="12">{escape(axis_label(value, maximum))}</text>'
        )

    # Vertical grid + x ticks (VU counts).
    for x, run in zip(xs, runs):
        parts.append(
            f'<line x1="{x:.2f}" y1="{TOP}" x2="{x:.2f}" y2="{BOTTOM}" stroke="{GRID}" '
            f'stroke-width="1" stroke-dasharray="3 5"/>'
        )
        parts.append(
            f'<text x="{x:.2f}" y="{BOTTOM + 24}" text-anchor="middle" fill="{MUTED}" {font} '
            f'font-size="12">{run["vus"]}</text>'
        )

    # Axes.
    parts.append(f'<line x1="{LEFT}" y1="{TOP}" x2="{LEFT}" y2="{BOTTOM}" stroke="{AXIS}" stroke-width="1.5"/>')
    parts.append(f'<line x1="{LEFT}" y1="{BOTTOM}" x2="{RIGHT}" y2="{BOTTOM}" stroke="{AXIS}" stroke-width="1.5"/>')
    parts.append(
        f'<text x="{(LEFT + RIGHT) / 2:.1f}" y="550" text-anchor="middle" fill="{MUTED}" {font} '
        f'font-size="13">Offered load (virtual users, log\u2082-spaced ticks)</text>'
    )
    parts.append(
        f'<text x="26" y="{(TOP + BOTTOM) / 2:.1f}" text-anchor="middle" fill="{MUTED}" {font} '
        f'font-size="13" transform="rotate(-90 26 {(TOP + BOTTOM) / 2:.1f})">{escape(y_label)}</text>'
    )

    # Series lines, markers and optional point labels.
    for label, color, values in series:
        points = " ".join(f"{x:.2f},{y_pos(value):.2f}" for x, value in zip(xs, values))
        parts.append(
            f'<polyline points="{points}" fill="none" stroke="{color}" stroke-width="3" '
            f'stroke-linejoin="round" stroke-linecap="round"/>'
        )
        for x, value in zip(xs, values):
            y = y_pos(value)
            parts.append(
                f'<circle cx="{x:.2f}" cy="{y:.2f}" r="5" fill="{color}" stroke="{BG}" stroke-width="2"/>'
            )
            if label_points:
                parts.append(
                    f'<text x="{x:.2f}" y="{y - 13:.2f}" text-anchor="middle" fill="{TEXT}" {font} '
                    f'font-size="12" font-weight="600">{escape(fmt(value))}</text>'
                )

    # Legend, inside the plot's top-left corner.
    if len(series) > 1:
        legend_w = 8 + max(len(label) for label, _, _ in series) * 7 + 44
        legend_h = 12 + len(series) * 22
        parts.append(
            f'<rect x="{LEFT + 14}" y="{TOP + 12}" width="{legend_w}" height="{legend_h}" rx="6" '
            f'fill="{BG}" fill-opacity="0.82" stroke="{GRID}" stroke-width="1"/>'
        )
        for index, (label, color, _) in enumerate(series):
            cy = TOP + 28 + index * 22
            parts.append(
                f'<line x1="{LEFT + 26}" y1="{cy}" x2="{LEFT + 48}" y2="{cy}" stroke="{color}" '
                f'stroke-width="3" stroke-linecap="round"/>'
            )
            parts.append(
                f'<circle cx="{LEFT + 37}" cy="{cy}" r="4" fill="{color}"/>'
            )
            parts.append(
                f'<text x="{LEFT + 58}" y="{cy + 4}" fill="{TEXT}" {font} font-size="13">{escape(label)}</text>'
            )

    parts.append("</svg>")
    return "\n".join(parts) + "\n"


def series_from(runs: list[dict], extract) -> list[float]:
    return [extract(run["result"]) for run in runs]


def ms(nanoseconds: float) -> float:
    return nanoseconds / 1_000_000.0


def build_charts(runs: list[dict], out_dir: Path) -> list[Path]:
    out_dir.mkdir(parents=True, exist_ok=True)
    throughput = series_from(runs, lambda r: float(r["throughput_tps"]))
    rpc_series = {
        "p50": series_from(runs, lambda r: ms(r["rpc_latency"]["p50"])),
        "p95": series_from(runs, lambda r: ms(r["rpc_latency"]["p95"])),
        "p99": series_from(runs, lambda r: ms(r["rpc_latency"]["p99"])),
    }
    confirmation_series = {
        "p50": series_from(runs, lambda r: ms(r["transaction_latency"]["p50"])),
        "p95": series_from(runs, lambda r: ms(r["transaction_latency"]["p95"])),
        "p99": series_from(runs, lambda r: ms(r["transaction_latency"]["p99"])),
    }

    charts = {
        "throughput.svg": render_chart(
            runs,
            "Throughput vs offered load",
            "Measured transaction throughput \u2014 constant-VU native transfers with confirmation, mock EVM RPC over loopback",
            "Transactions per second (TPS)",
            [("Measured throughput", CYAN, throughput)],
            label_points=True,
        ),
        "latency.svg": render_chart(
            runs,
            "Median latency vs offered load",
            "p50 latency \u2014 RPC submission (eth_sendRawTransaction) vs confirmation (receipt wait)",
            "Latency (ms, lower is better)",
            [
                ("RPC submit (p50)", CYAN, rpc_series["p50"]),
                ("Confirmation (p50)", YELLOW, confirmation_series["p50"]),
            ],
        ),
        "p95.svg": render_chart(
            runs,
            "p95 latency vs offered load",
            "95th percentile latency \u2014 RPC submission vs confirmation",
            "Latency (ms, lower is better)",
            [
                ("RPC submit (p95)", CYAN, rpc_series["p95"]),
                ("Confirmation (p95)", YELLOW, confirmation_series["p95"]),
            ],
        ),
        "p99.svg": render_chart(
            runs,
            "p99 latency vs offered load",
            "99th percentile latency \u2014 RPC submission vs confirmation",
            "Latency (ms, lower is better)",
            [
                ("RPC submit (p99)", CYAN, rpc_series["p99"]),
                ("Confirmation (p99)", YELLOW, confirmation_series["p99"]),
            ],
        ),
    }

    written = []
    for name, content in charts.items():
        path = out_dir / name
        path.write_text(content, encoding="utf-8")
        written.append(path)
    return written


def markdown_table(runs: list[dict]) -> str:
    lines = [
        "| VUs | Iterations | Duration (s) | Throughput (TPS) | Success (%) | RPC p50 (ms) | RPC p95 (ms) | RPC p99 (ms) | Confirm p50 (ms) | Confirm p95 (ms) | Confirm p99 (ms) |",
        "|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for run in runs:
        r = run["result"]
        lines.append(
            "| {vus} | {tx} | {dur:.2f} | {tps:.1f} | {succ:.2f} | {rp50:.2f} | {rp95:.2f} | {rp99:.2f} | {cp50:.2f} | {cp95:.2f} | {cp99:.2f} |".format(
                vus=run["vus"],
                tx=int(r["total_transactions"]),
                dur=r["duration"] / 1e9,
                tps=r["throughput_tps"],
                succ=r["success_rate"],
                rp50=ms(r["rpc_latency"]["p50"]),
                rp95=ms(r["rpc_latency"]["p95"]),
                rp99=ms(r["rpc_latency"]["p99"]),
                cp50=ms(r["transaction_latency"]["p50"]),
                cp95=ms(r["transaction_latency"]["p95"]),
                cp99=ms(r["transaction_latency"]["p99"]),
            )
        )
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--sweep-dir", type=Path, default=ROOT / "examples" / "results" / "sweep")
    parser.add_argument("--out-dir", type=Path, default=ROOT / "assets" / "charts")
    args = parser.parse_args()

    runs = load_runs(args.sweep_dir)
    written = build_charts(runs, args.out_dir)
    for path in written:
        print(f"wrote {path}")
    print()
    print(markdown_table(runs))
    return 0


if __name__ == "__main__":
    sys.exit(main())
