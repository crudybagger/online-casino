"""Round-level game metrics and confidence intervals."""

from __future__ import annotations

import math
from statistics import NormalDist
from typing import Any

import numpy as np


def normal_critical_value(confidence: float = 0.95) -> float:
    """Two-sided normal critical value for a confidence level."""

    if not 0.0 < confidence < 1.0:
        raise ValueError("confidence must be between 0 and 1")
    return NormalDist().inv_cdf(0.5 + confidence / 2.0)


def wilson_interval(
    successes: int,
    trials: int,
    confidence: float = 0.95,
) -> tuple[float, float]:
    """Wilson score interval for a binomial proportion."""

    if trials <= 0:
        raise ValueError("trials must be positive")
    if successes < 0 or successes > trials:
        raise ValueError("successes must be between 0 and trials")
    z = normal_critical_value(confidence)
    p = successes / trials
    z2 = z * z
    denominator = 1.0 + z2 / trials
    center = (p + z2 / (2.0 * trials)) / denominator
    margin = (
        z
        * math.sqrt((p * (1.0 - p) + z2 / (4.0 * trials)) / trials)
        / denominator
    )
    return max(0.0, center - margin), min(1.0, center + margin)


def _mean_ci(values: np.ndarray, confidence: float) -> tuple[float, float, float]:
    n = values.size
    mean = float(np.mean(values))
    if n < 2:
        return mean, mean, 0.0
    z = normal_critical_value(confidence)
    standard_error = float(np.std(values, ddof=1) / math.sqrt(n))
    return mean, mean - z * standard_error, mean + z * standard_error


def _quantile(values: np.ndarray, q: float) -> float:
    return float(np.quantile(values, q))


def _proportion_metric(successes: int, total: int, confidence: float) -> dict[str, float]:
    low, high = wilson_interval(successes, total, confidence)
    return {
        "rate": successes / total,
        "ci_low": low,
        "ci_high": high,
    }


def analyze_rounds(
    stake: np.ndarray,
    gross_payout: np.ndarray,
    net: np.ndarray,
    expected_rtp: float | None = None,
    confidence: float = 0.95,
) -> dict[str, Any]:
    """Compute RTP, volatility, win-rate and tail metrics for round samples."""

    stake = np.asarray(stake, dtype=np.float64)
    gross_payout = np.asarray(gross_payout, dtype=np.float64)
    net = np.asarray(net, dtype=np.float64)

    if not (stake.shape == gross_payout.shape == net.shape):
        raise ValueError("stake, gross_payout and net must have the same shape")
    if stake.ndim != 1 or stake.size == 0:
        raise ValueError("round samples must be one-dimensional and non-empty")
    if np.any(stake <= 0):
        raise ValueError("stake must be positive")
    if not np.allclose(net, gross_payout - stake, rtol=0.0, atol=1e-6):
        raise ValueError("net must equal gross_payout - stake")
    if expected_rtp is not None and expected_rtp < 0:
        raise ValueError("expected_rtp must be non-negative")

    n = int(stake.size)
    return_ratio = gross_payout / stake
    net_ratio = net / stake

    total_stake = float(np.sum(stake))
    total_gross = float(np.sum(gross_payout))
    total_net = float(np.sum(net))
    empirical_rtp = total_gross / total_stake
    house_edge = 1.0 - empirical_rtp

    rtp_mean, rtp_ci_low, rtp_ci_high = _mean_ci(return_ratio, confidence)
    # With a constant stake, total_gross / total_stake equals mean(return_ratio).
    # Use the aggregate ratio for the point estimate and the per-round CI for uncertainty.
    standard_error = (
        float(np.std(return_ratio, ddof=1) / math.sqrt(n)) if n >= 2 else 0.0
    )

    payout_count = int(np.count_nonzero(gross_payout > 0))
    net_win_count = int(np.count_nonzero(net > 0))
    push_count = int(np.count_nonzero(net == 0))
    loss_count = int(np.count_nonzero(net < 0))
    zero_payout_count = int(np.count_nonzero(gross_payout == 0))
    sub_stake_count = int(np.count_nonzero((gross_payout > 0) & (gross_payout < stake)))

    rtp_delta: float | None = None
    rtp_z_score: float | None = None
    if expected_rtp is not None:
        rtp_delta = empirical_rtp - expected_rtp
        if standard_error > 0.0:
            rtp_z_score = (rtp_mean - expected_rtp) / standard_error

    return {
        "n_rounds": n,
        "total_stake": total_stake,
        "total_gross_payout": total_gross,
        "total_net": total_net,
        "empirical_rtp": empirical_rtp,
        "house_edge_empirical": house_edge,
        "expected_rtp": expected_rtp,
        "rtp_delta": rtp_delta,
        "rtp_ci_low": rtp_ci_low,
        "rtp_ci_high": rtp_ci_high,
        "rtp_ci_half_width": (rtp_ci_high - rtp_ci_low) / 2.0,
        "standard_error_rtp": standard_error,
        "rtp_z_score": rtp_z_score,
        "confidence": confidence,
        "volatility_return_ratio": (
            float(np.std(return_ratio, ddof=1)) if n >= 2 else 0.0
        ),
        "mean_net_return_ratio": float(np.mean(net_ratio)),
        "payout_frequency": _proportion_metric(payout_count, n, confidence),
        "net_win_rate": _proportion_metric(net_win_count, n, confidence),
        "push_rate": push_count / n,
        "loss_rate": loss_count / n,
        "zero_payout_rate": zero_payout_count / n,
        "sub_stake_payout_rate": _proportion_metric(sub_stake_count, n, confidence),
        "net_return_ratio_quantiles": {
            "p01": _quantile(net_ratio, 0.01),
            "p05": _quantile(net_ratio, 0.05),
            "p50": _quantile(net_ratio, 0.50),
            "p95": _quantile(net_ratio, 0.95),
            "p99": _quantile(net_ratio, 0.99),
        },
        "max_gross_multiplier": float(np.max(return_ratio)),
        "min_gross_multiplier": float(np.min(return_ratio)),
    }
