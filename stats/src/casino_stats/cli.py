"""Command-line entry point for casino statistics."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Any

from .io import load_metadata, load_samples
from .metrics import analyze_rounds
from .report import dumps, render_markdown, summary_line
from .session import SessionConfig, simulate_sessions


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="casino-stats",
        description="Statistical analysis for online-casino game simulations.",
    )
    subparsers = parser.add_subparsers(dest="command", required=True)

    analyze = subparsers.add_parser(
        "analyze",
        help="Analyze a simulator CSV and optionally write JSON/Markdown reports.",
    )
    analyze.add_argument("samples", help="Path to simulator output CSV")
    analyze.add_argument("--meta", help="Optional simulator metadata JSON")
    analyze.add_argument(
        "--expected-rtp",
        type=float,
        default=None,
        help="Override expected RTP (otherwise taken from metadata)",
    )
    analyze.add_argument(
        "--confidence",
        type=float,
        default=0.95,
        help="Confidence level for intervals (default: 0.95)",
    )
    analyze.add_argument(
        "--sessions",
        type=int,
        default=10_000,
        help="Number of simulated sessions; 0 disables session simulation",
    )
    analyze.add_argument(
        "--session-rounds",
        type=int,
        default=100,
        help="Rounds per simulated session (default: 100)",
    )
    analyze.add_argument(
        "--bankroll",
        type=float,
        default=10_000.0,
        help="Starting bankroll for session simulation (default: 10000)",
    )
    analyze.add_argument(
        "--session-seed",
        type=int,
        default=20260101,
        help="Seed for session resampling (default: 20260101)",
    )
    analyze.add_argument("--json-out", help="Write full JSON result to this path")
    analyze.add_argument("--markdown-out", help="Write Markdown report to this path")
    return parser


def _write_text(path: str, text: str) -> None:
    target = Path(path)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(text, encoding="utf-8")


def run_analyze(args: argparse.Namespace) -> dict[str, Any]:
    samples = load_samples(args.samples)
    metadata = load_metadata(args.meta)

    expected_rtp = args.expected_rtp
    if expected_rtp is None and "theoretical_rtp" in metadata:
        expected_rtp = float(metadata["theoretical_rtp"])

    round_metrics = analyze_rounds(
        samples.stake,
        samples.gross_payout,
        samples.net,
        expected_rtp=expected_rtp,
        confidence=args.confidence,
    )

    session_metrics: dict[str, Any] | None = None
    if args.sessions > 0:
        config = SessionConfig(
            sessions=args.sessions,
            rounds_per_session=args.session_rounds,
            starting_bankroll=args.bankroll,
            seed=args.session_seed,
        )
        session_metrics = simulate_sessions(samples.net, samples.stake, config)

    notes = [
        "RTP confidence interval treats round outcomes as independent and identically distributed; "
        "feature correlations, jackpots, and variable stake are not modeled.",
        "Session simulation resamples observed round outcomes with replacement at the median observed stake; "
        "it is a stylized model, not a prediction of real player behavior.",
    ]
    if metadata:
        if "rounds" in metadata and int(metadata["rounds"]) != round_metrics["n_rounds"]:
            notes.append(
                "Metadata round count does not match CSV row count; expected RTP may refer to a different run."
            )
        if "stake" in metadata:
            observed_stake = float(samples.stake[0])
            if bool(samples.stake.min() != samples.stake.max()):
                notes.append("CSV stake is not constant across rounds; session and CI assumptions are approximate.")
            if float(metadata["stake"]) != observed_stake:
                notes.append(
                    "Metadata stake does not match the CSV stake; expected RTP may refer to a different run."
                )

    result: dict[str, Any] = {
        "input": {
            "samples": str(args.samples),
            "metadata": str(args.meta) if args.meta else None,
        },
        "model": metadata,
        "round_metrics": round_metrics,
        "session_metrics": session_metrics,
        "notes": notes,
    }
    return result


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.command != "analyze":
        parser.error(f"unknown command: {args.command}")

    result = run_analyze(args)
    if args.json_out:
        _write_text(args.json_out, dumps(result) + "\n")
    if args.markdown_out:
        _write_text(args.markdown_out, render_markdown(result))

    print(summary_line(result))
    if args.json_out:
        print(f"json_report={args.json_out}")
    if args.markdown_out:
        print(f"markdown_report={args.markdown_out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
