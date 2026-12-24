"""Markdown report rendering and terminal summary helpers."""

from __future__ import annotations

import json
from typing import Any


def _pct(value: float | None, digits: int = 4) -> str:
    if value is None:
        return "n/a"
    return f"{100.0 * value:.{digits}f}%"


def _num(value: float | None, digits: int = 6) -> str:
    if value is None:
        return "n/a"
    return f"{value:.{digits}f}"


def _signed_pct(value: float | None, digits: int = 4) -> str:
    if value is None:
        return "n/a"
    return f"{100.0 * value:+.{digits}f}%"


def _meta_line(label: str, value: Any) -> str:
    if isinstance(value, float):
        return f"| {label} | {value:.10g} |"
    return f"| {label} | {value} |"


def render_markdown(result: dict[str, Any]) -> str:
    """Render an analysis result as a readable Markdown report."""

    model = result.get("model", {})
    round_metrics = result["round_metrics"]
    session_metrics = result.get("session_metrics")
    notes = result.get("notes", [])

    lines: list[str] = []
    game = model.get("game", "unknown")
    lines.append(f"# Game simulation report: {game}")
    lines.append("")
    lines.append(f"**Input:** `{result['input']['samples']}`")
    if result["input"].get("metadata"):
        lines.append(f"**Metadata:** `{result['input']['metadata']}`")
    lines.append("")

    if model:
        lines.append("## Model metadata")
        lines.append("")
        lines.append("| Field | Value |")
        lines.append("|---|---:|")
        for key in (
            "game",
            "rounds",
            "seed",
            "stake",
            "theoretical_rtp",
            "theoretical_house_edge",
            "theoretical_payout_frequency",
            "theoretical_net_win_rate",
        ):
            if key in model:
                value = model[key]
                if key.startswith("theoretical_") and isinstance(value, float):
                    lines.append(f"| {key} | {_pct(value)} |")
                else:
                    lines.append(_meta_line(key, value))
        lines.append("")

    lines.append("## Return and house edge")
    lines.append("")
    lines.append("| Metric | Value |")
    lines.append("|---|---:|")
    lines.append(f"| Rounds | {round_metrics['n_rounds']:,} |")
    lines.append(f"| Total stake | {round_metrics['total_stake']:,.2f} |")
    lines.append(f"| Total gross payout | {round_metrics['total_gross_payout']:,.2f} |")
    lines.append(f"| Total net (player) | {round_metrics['total_net']:,.2f} |")
    lines.append(f"| Empirical RTP | {_pct(round_metrics['empirical_rtp'], 6)} |")
    lines.append(f"| Empirical house edge | {_pct(round_metrics['house_edge_empirical'], 6)} |")
    lines.append(
        f"| RTP {round_metrics['confidence']:.0%} CI | "
        f"[{_pct(round_metrics['rtp_ci_low'], 6)}, {_pct(round_metrics['rtp_ci_high'], 6)}] |"
    )
    lines.append(
        f"| RTP CI half-width | {_pct(round_metrics['rtp_ci_half_width'], 6)} |"
    )
    lines.append(f"| Expected RTP | {_pct(round_metrics['expected_rtp'], 6)} |")
    lines.append(f"| RTP delta vs expected | {_signed_pct(round_metrics['rtp_delta'], 6)} |")
    lines.append(
        f"| RTP z-score vs expected | {_num(round_metrics['rtp_z_score'], 3)} |"
    )
    lines.append("")

    lines.append("## Outcome frequencies")
    lines.append("")
    confidence = round_metrics["confidence"]
    lines.append(f"| Metric | Estimate | {confidence:.0%} Wilson CI |")
    lines.append("|---|---:|---:|")
    pf = round_metrics["payout_frequency"]
    nw = round_metrics["net_win_rate"]
    ss = round_metrics["sub_stake_payout_rate"]
    lines.append(
        f"| Payout frequency `P(gross > 0)` | {_pct(pf['rate'])} | "
        f"[{_pct(pf['ci_low'])}, {_pct(pf['ci_high'])}] |"
    )
    lines.append(
        f"| Net win rate `P(net > 0)` | {_pct(nw['rate'])} | "
        f"[{_pct(nw['ci_low'])}, {_pct(nw['ci_high'])}] |"
    )
    lines.append(
        f"| Sub-stake payout rate `0 < gross < stake` | {_pct(ss['rate'])} | "
        f"[{_pct(ss['ci_low'])}, {_pct(ss['ci_high'])}] |"
    )
    lines.append("")
    lines.append(f"- Push rate: {_pct(round_metrics['push_rate'])}")
    lines.append(f"- Loss rate `net < 0`: {_pct(round_metrics['loss_rate'])}")
    lines.append(f"- Zero-payout rate `gross = 0`: {_pct(round_metrics['zero_payout_rate'])}")
    lines.append("")

    lines.append("## Volatility and tails")
    lines.append("")
    q = round_metrics["net_return_ratio_quantiles"]
    lines.append("| Metric | Value |")
    lines.append("|---|---:|")
    lines.append(
        f"| Volatility (std. dev. of return ratio) | "
        f"{_num(round_metrics['volatility_return_ratio'], 6)} |"
    )
    lines.append(
        f"| Mean net return per unit stake | "
        f"{_num(round_metrics['mean_net_return_ratio'], 6)} |"
    )
    lines.append(f"| Net return ratio p01 | {_num(q['p01'], 6)} |")
    lines.append(f"| Net return ratio p05 | {_num(q['p05'], 6)} |")
    lines.append(f"| Net return ratio p50 | {_num(q['p50'], 6)} |")
    lines.append(f"| Net return ratio p95 | {_num(q['p95'], 6)} |")
    lines.append(f"| Net return ratio p99 | {_num(q['p99'], 6)} |")
    lines.append(
        f"| Max gross multiplier | {_num(round_metrics['max_gross_multiplier'], 4)}x |"
    )
    lines.append("")

    if session_metrics:
        lines.append("## Session simulation")
        lines.append("")
        sq = session_metrics["ending_net_quantiles"]
        lines.append(
            f"{session_metrics['sessions']:,} sessions × "
            f"{session_metrics['rounds_per_session']} rounds; starting bankroll "
            f"{session_metrics['starting_bankroll']:,.2f}; stake "
            f"{session_metrics['assumed_stake']:,.2f}; seed "
            f"{session_metrics['seed']}."
        )
        lines.append("")
        lines.append("| Metric | Value |")
        lines.append("|---|---:|")
        lines.append(f"| Completion rate | {_pct(session_metrics['completion_rate'])} |")
        lines.append(f"| Bankruptcy rate | {_pct(session_metrics['bankruptcy_rate'])} |")
        lines.append(
            f"| Session profit rate | {_pct(session_metrics['session_profit_rate'])} |"
        )
        lines.append(f"| Session loss rate | {_pct(session_metrics['session_loss_rate'])} |")
        lines.append(f"| Session flat rate | {_pct(session_metrics['session_flat_rate'])} |")
        lines.append(
            f"| Mean ending net | {session_metrics['mean_ending_net']:,.2f} |"
        )
        lines.append(
            f"| Median ending net | {session_metrics['median_ending_net']:,.2f} |"
        )
        lines.append(f"| Ending net p01 | {sq['p01']:,.2f} |")
        lines.append(f"| Ending net p05 | {sq['p05']:,.2f} |")
        lines.append(f"| Ending net p95 | {sq['p95']:,.2f} |")
        lines.append(f"| Ending net p99 | {sq['p99']:,.2f} |")
        lines.append(
            f"| Mean rounds played | {session_metrics['mean_rounds_played']:.2f} |"
        )
        lines.append(f"| Mean handle | {session_metrics['mean_handle']:,.2f} |")
        lines.append("")

    if notes:
        lines.append("## Notes")
        lines.append("")
        for note in notes:
            lines.append(f"- {note}")
        lines.append("")

    return "\n".join(lines)


def summary_line(result: dict[str, Any]) -> str:
    """Compact one-line summary for terminal output."""

    m = result["round_metrics"]
    game = result.get("model", {}).get("game", "unknown")
    parts = [
        f"game={game}",
        f"rounds={m['n_rounds']}",
        f"rtp={m['empirical_rtp']:.6f}",
        f"rtp_ci=[{m['rtp_ci_low']:.6f},{m['rtp_ci_high']:.6f}]",
        f"house_edge={m['house_edge_empirical']:.6f}",
        f"payout_freq={m['payout_frequency']['rate']:.6f}",
        f"net_win_rate={m['net_win_rate']['rate']:.6f}",
        f"volatility={m['volatility_return_ratio']:.6f}",
    ]
    session = result.get("session_metrics")
    if session:
        parts.append(f"session_profit_rate={session['session_profit_rate']:.6f}")
    return " ".join(parts)


def dumps(result: dict[str, Any]) -> str:
    return json.dumps(result, indent=2, sort_keys=True)
