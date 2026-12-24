"""Input loading and validation for simulator outputs."""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import numpy as np


@dataclass(frozen=True)
class Samples:
    """Round-level stake, gross payout and net result arrays."""

    stake: np.ndarray
    gross_payout: np.ndarray
    net: np.ndarray


def load_samples(path: str | Path) -> Samples:
    """Load the numeric columns from a simulator CSV file.

    Expected header: round,stake,gross_payout,net,outcome
    Returns float64 arrays for numeric stability across simulation sizes.
    """

    sample_path = Path(path)
    if not sample_path.exists():
        raise FileNotFoundError(f"sample file not found: {sample_path}")

    raw = np.loadtxt(
        sample_path,
        delimiter=",",
        skiprows=1,
        usecols=(1, 2, 3),
        dtype=np.float64,
    )
    data = np.atleast_2d(raw)
    if data.shape[0] == 0 or data.shape[1] != 3:
        raise ValueError("sample CSV must contain stake, gross_payout and net columns")

    stake = data[:, 0]
    gross_payout = data[:, 1]
    net = data[:, 2]

    if np.any(~np.isfinite(data)):
        raise ValueError("sample CSV contains non-finite values")
    if np.any(stake <= 0):
        raise ValueError("all stakes must be positive")
    if np.any(gross_payout < 0):
        raise ValueError("gross payouts must be non-negative")
    if not np.allclose(net, gross_payout - stake, rtol=0.0, atol=1e-6):
        raise ValueError("net column must equal gross_payout - stake")

    return Samples(stake=stake, gross_payout=gross_payout, net=net)


def load_metadata(path: str | Path | None) -> dict[str, Any]:
    """Load optional simulator metadata JSON."""

    if path is None:
        return {}
    meta_path = Path(path)
    if not meta_path.exists():
        raise FileNotFoundError(f"metadata file not found: {meta_path}")
    with meta_path.open("r", encoding="utf-8") as handle:
        meta = json.load(handle)
    if not isinstance(meta, dict):
        raise ValueError("metadata JSON must be an object")
    return meta
