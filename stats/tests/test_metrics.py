from __future__ import annotations

import math

import numpy as np
import pytest

from casino_stats.metrics import analyze_rounds, normal_critical_value, wilson_interval


def test_normal_critical_value_is_approx_1_96() -> None:
    assert normal_critical_value(0.95) == pytest.approx(1.9599639845, rel=1e-8)


def test_wilson_interval_known_proportion() -> None:
    low, high = wilson_interval(50, 100, 0.95)
    assert low == pytest.approx(0.40383, abs=1e-4)
    assert high == pytest.approx(0.59617, abs=1e-4)


def test_analyze_rounds_known_metrics() -> None:
    stake = np.array([100, 100, 100, 100, 100], dtype=float)
    gross = np.array([200, 0, 100, 50, 0], dtype=float)
    net = gross - stake

    metrics = analyze_rounds(
        stake,
        gross,
        net,
        expected_rtp=0.7,
        confidence=0.95,
    )

    assert metrics["n_rounds"] == 5
    assert metrics["total_stake"] == 500
    assert metrics["total_gross_payout"] == 350
    assert metrics["total_net"] == -150
    assert metrics["empirical_rtp"] == pytest.approx(0.7)
    assert metrics["house_edge_empirical"] == pytest.approx(0.3)
    assert metrics["expected_rtp"] == pytest.approx(0.7)
    assert metrics["rtp_delta"] == pytest.approx(0.0)
    assert metrics["rtp_z_score"] == pytest.approx(0.0, abs=1e-12)
    assert metrics["rtp_ci_low"] <= 0.7 <= metrics["rtp_ci_high"]

    assert metrics["payout_frequency"]["rate"] == pytest.approx(3 / 5)
    assert metrics["net_win_rate"]["rate"] == pytest.approx(1 / 5)
    assert metrics["push_rate"] == pytest.approx(1 / 5)
    assert metrics["loss_rate"] == pytest.approx(3 / 5)
    assert metrics["zero_payout_rate"] == pytest.approx(2 / 5)
    assert metrics["sub_stake_payout_rate"]["rate"] == pytest.approx(1 / 5)
    assert metrics["max_gross_multiplier"] == pytest.approx(2.0)

    expected_std = float(np.std(gross / stake, ddof=1))
    assert metrics["volatility_return_ratio"] == pytest.approx(expected_std)
    assert math.isfinite(metrics["rtp_ci_half_width"])


def test_analyze_rounds_without_expected_rtp() -> None:
    stake = np.array([10, 10])
    gross = np.array([20, 0])
    metrics = analyze_rounds(stake, gross, gross - stake)
    assert metrics["expected_rtp"] is None
    assert metrics["rtp_delta"] is None
    assert metrics["rtp_z_score"] is None


def test_analyze_rounds_rejects_mismatched_net() -> None:
    with pytest.raises(ValueError):
        analyze_rounds(np.array([10]), np.array([20]), np.array([5]))
