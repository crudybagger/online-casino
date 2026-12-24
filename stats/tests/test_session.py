from __future__ import annotations

import numpy as np
import pytest

from casino_stats.session import SessionConfig, simulate_sessions


def test_sessions_with_all_wins_are_profitable() -> None:
    net = np.array([100, 100], dtype=float)
    stake = np.array([100, 100], dtype=float)
    config = SessionConfig(
        sessions=50,
        rounds_per_session=10,
        starting_bankroll=1_000,
        seed=7,
    )

    result = simulate_sessions(net, stake, config)

    assert result["session_profit_rate"] == 1.0
    assert result["bankruptcy_rate"] == 0.0
    assert result["completion_rate"] == 1.0
    assert result["mean_ending_net"] == pytest.approx(1_000)
    assert result["mean_rounds_played"] == pytest.approx(10)


def test_sessions_bankrupt_when_bankroll_is_insufficient() -> None:
    net = np.array([-100], dtype=float)
    stake = np.array([100], dtype=float)
    config = SessionConfig(
        sessions=20,
        rounds_per_session=3,
        starting_bankroll=200,
        seed=11,
    )

    result = simulate_sessions(net, stake, config)

    assert result["bankruptcy_rate"] == 1.0
    assert result["completion_rate"] == 0.0
    assert result["session_profit_rate"] == 0.0
    assert result["session_loss_rate"] == 1.0
    assert result["mean_rounds_played"] == pytest.approx(2.0)
    assert result["mean_ending_net"] == pytest.approx(-200.0)
    assert result["mean_handle"] == pytest.approx(200.0)


def test_sessions_are_reproducible_with_seed() -> None:
    rng = np.random.default_rng(1)
    net = rng.choice(np.array([-100.0, 200.0, 0.0]), size=100)
    stake = np.full(100, 100.0)
    config = SessionConfig(
        sessions=200,
        rounds_per_session=25,
        starting_bankroll=1_000,
        seed=99,
    )

    first = simulate_sessions(net, stake, config)
    second = simulate_sessions(net, stake, config)

    assert first == second
