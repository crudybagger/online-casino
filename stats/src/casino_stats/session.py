"""Session-level Monte Carlo analysis built from round samples."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

import numpy as np


@dataclass(frozen=True)
class SessionConfig:
    sessions: int = 10_000
    rounds_per_session: int = 100
    starting_bankroll: float = 10_000.0
    seed: int = 20260101


def _quantile(values: np.ndarray, q: float) -> float:
    return float(np.quantile(values, q))


def simulate_sessions(
    net: np.ndarray,
    stake: np.ndarray,
    config: SessionConfig,
) -> dict[str, Any]:
    """Resample round outcomes to estimate session-profit and ruin distributions.

    Each simulated player starts with ``starting_bankroll`` and plays at the
    median observed stake until ``rounds_per_session`` rounds are completed or
    they can no longer afford the next stake. A session that stops early is
    classified as bankrupt.
    """

    net_values = np.asarray(net, dtype=np.float64)
    stake_values = np.asarray(stake, dtype=np.float64)
    if net_values.ndim != 1 or net_values.size == 0:
        raise ValueError("net must be a non-empty one-dimensional array")
    if stake_values.shape != net_values.shape:
        raise ValueError("stake and net must have the same shape")
    if config.sessions <= 0:
        raise ValueError("sessions must be positive")
    if config.rounds_per_session <= 0:
        raise ValueError("rounds_per_session must be positive")
    if config.starting_bankroll < 0:
        raise ValueError("starting_bankroll must be non-negative")

    stake_value = float(np.median(stake_values))
    starting_bankroll = float(config.starting_bankroll)
    rng = np.random.default_rng(config.seed)

    sessions = int(config.sessions)
    bankroll = np.full(sessions, starting_bankroll, dtype=np.float64)
    starting = bankroll.copy()
    rounds_played = np.zeros(sessions, dtype=np.int32)

    active = bankroll >= stake_value
    bankrupt = ~active

    for step in range(config.rounds_per_session):
        if step > 0:
            cannot_continue = active & (bankroll < stake_value)
            bankrupt |= cannot_continue
            active &= ~cannot_continue
        if not np.any(active):
            break

        active_indices = np.flatnonzero(active)
        draws = rng.choice(net_values, size=active_indices.size, replace=True)
        bankroll[active_indices] += draws
        rounds_played[active_indices] += 1

    ending_net = bankroll - starting
    completed = ~bankrupt
    profit = ending_net > 0
    flat = ending_net == 0

    return {
        "sessions": sessions,
        "rounds_per_session": int(config.rounds_per_session),
        "starting_bankroll": starting_bankroll,
        "assumed_stake": stake_value,
        "seed": int(config.seed),
        "completion_rate": float(np.mean(completed)),
        "bankruptcy_rate": float(np.mean(bankrupt)),
        "session_profit_rate": float(np.mean(profit)),
        "session_loss_rate": float(np.mean(~profit & ~flat)),
        "session_flat_rate": float(np.mean(flat)),
        "mean_ending_net": float(np.mean(ending_net)),
        "median_ending_net": float(np.median(ending_net)),
        "ending_net_quantiles": {
            "p01": _quantile(ending_net, 0.01),
            "p05": _quantile(ending_net, 0.05),
            "p50": _quantile(ending_net, 0.50),
            "p95": _quantile(ending_net, 0.95),
            "p99": _quantile(ending_net, 0.99),
        },
        "mean_rounds_played": float(np.mean(rounds_played)),
        "rounds_played_quantiles": {
            "p05": _quantile(rounds_played, 0.05),
            "p50": _quantile(rounds_played, 0.50),
            "p95": _quantile(rounds_played, 0.95),
        },
        "mean_handle": float(np.mean(rounds_played * stake_value)),
    }
