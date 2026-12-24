from __future__ import annotations

import json

import pytest

from casino_stats.cli import main
from casino_stats.io import load_metadata, load_samples


def _write_sample(path, rows: list[str]) -> None:
    path.write_text(
        "round,stake,gross_payout,net,outcome\n" + "\n".join(rows) + "\n",
        encoding="utf-8",
    )


def test_load_samples_and_metadata(tmp_path) -> None:
    sample_path = tmp_path / "sample.csv"
    _write_sample(
        sample_path,
        [
            "1,100,200,100,RED",
            "2,100,0,-100,BLACK",
        ],
    )
    meta_path = tmp_path / "sample.meta.json"
    meta_path.write_text(json.dumps({"game": "roulette", "theoretical_rtp": 0.5}), encoding="utf-8")

    samples = load_samples(sample_path)
    meta = load_metadata(meta_path)

    assert samples.stake.tolist() == [100.0, 100.0]
    assert samples.gross_payout.tolist() == [200.0, 0.0]
    assert samples.net.tolist() == [100.0, -100.0]
    assert meta["game"] == "roulette"


def test_load_samples_rejects_inconsistent_net(tmp_path) -> None:
    sample_path = tmp_path / "bad.csv"
    _write_sample(sample_path, ["1,100,200,50,RED"])
    with pytest.raises(ValueError):
        load_samples(sample_path)


def test_cli_analyze_writes_reports(tmp_path, capsys) -> None:
    sample_path = tmp_path / "sample.csv"
    _write_sample(
        sample_path,
        [
            "1,100,200,100,WIN",
            "2,100,0,-100,LOSE",
            "3,100,100,0,PUSH",
            "4,100,200,100,WIN",
        ],
    )
    meta_path = tmp_path / "sample.meta.json"
    meta_path.write_text(
        json.dumps(
            {
                "game": "dice",
                "rounds": 4,
                "stake": 100,
                "theoretical_rtp": 1.25,
            }
        ),
        encoding="utf-8",
    )
    json_out = tmp_path / "out" / "result.json"
    md_out = tmp_path / "out" / "result.md"

    code = main(
        [
            "analyze",
            str(sample_path),
            "--meta",
            str(meta_path),
            "--sessions",
            "20",
            "--session-rounds",
            "5",
            "--bankroll",
            "100",
            "--json-out",
            str(json_out),
            "--markdown-out",
            str(md_out),
        ]
    )

    assert code == 0
    result = json.loads(json_out.read_text(encoding="utf-8"))
    assert result["model"]["game"] == "dice"
    assert result["round_metrics"]["empirical_rtp"] == pytest.approx(1.25)
    assert result["round_metrics"]["expected_rtp"] == pytest.approx(1.25)
    assert result["session_metrics"]["sessions"] == 20
    assert "Game simulation report: dice" in md_out.read_text(encoding="utf-8")
    assert "session_profit_rate=" in capsys.readouterr().out
