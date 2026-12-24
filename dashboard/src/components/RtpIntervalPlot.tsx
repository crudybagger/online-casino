import type { ExperimentRecord } from '../types';
import {
  describeExperiment,
  formatNumber,
  formatPercent,
  formatPercentagePoints,
  formatSignedNumber,
  getGameColor,
  getRtpDeltaTone,
  getRtpDomain,
} from '../lib/format';
import { Panel } from './KpiCard';

interface RtpIntervalPlotProps {
  records: ExperimentRecord[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}

function clampPercent(value: number, min: number, max: number): number {
  const ratio = (value - min) / (max - min);
  return Math.max(0, Math.min(100, ratio * 100));
}

export function RtpIntervalPlot({ records, selectedId, onSelect }: RtpIntervalPlotProps) {
  const domain = getRtpDomain(records);
  const tickCount = 4;
  const ticks = Array.from({ length: tickCount + 1 }, (_, index) => {
    return domain.min + ((domain.max - domain.min) * index) / tickCount;
  });
  const games = Array.from(new Set(records.map((record) => record.report.model.game)));

  return (
    <Panel
      title="RTP vs configured model"
      subtitle="Empirical RTP with confidence interval; diamond marks the model's theoretical RTP."
      className="rtp-panel"
      action={
        <div className="legend legend-wrap">
          {games.map((game) => (
            <span className="legend-item" key={game}>
              <span
                className="legend-dot"
                style={{ background: getGameColor(game) }}
              />
              {game}
            </span>
          ))}
        </div>
      }
    >
      <div className="rtp-chart" aria-label="RTP comparison across experiments">
        <div className="rtp-axis-row" aria-hidden="true">
          <span />
          <div className="rtp-axis">
            {ticks.map((tick) => (
              <span
                key={tick}
                className="rtp-tick"
                style={{ left: `${clampPercent(tick, domain.min, domain.max)}%` }}
              >
                {formatPercent(tick, 1)}
              </span>
            ))}
          </div>
          <span />
        </div>

        {records.map((record) => {
          const metrics = record.report.round_metrics;
          const descriptor = describeExperiment(record.id);
          const color = getGameColor(descriptor.game);
          const selected = record.id === selectedId;
          const ciLeft = clampPercent(metrics.rtp_ci_low, domain.min, domain.max);
          const ciRight = clampPercent(metrics.rtp_ci_high, domain.min, domain.max);
          const observedLeft = clampPercent(metrics.empirical_rtp, domain.min, domain.max);
          const theoryLeft =
            metrics.expected_rtp === null
              ? null
              : clampPercent(metrics.expected_rtp, domain.min, domain.max);
          const tone = getRtpDeltaTone(metrics);

          return (
            <button
              type="button"
              className={`rtp-row ${selected ? 'is-selected' : ''}`}
              key={record.id}
              onClick={() => onSelect(record.id)}
              aria-pressed={selected}
              title={`${descriptor.title} — empirical ${formatPercent(metrics.empirical_rtp, 3)}, model ${formatPercent(metrics.expected_rtp, 3)}`}
            >
              <span className="rtp-label">
                <span className="rtp-label-main">{descriptor.title}</span>
                <span className="rtp-label-sub">
                  {formatNumber(metrics.n_rounds)} rounds
                </span>
              </span>
              <span className="rtp-track">
                {ticks.map((tick) => (
                  <span
                    key={`grid-${tick}`}
                    className="rtp-gridline"
                    style={{ left: `${clampPercent(tick, domain.min, domain.max)}%` }}
                  />
                ))}
                <span
                  className="rtp-ci"
                  style={{
                    left: `${ciLeft}%`,
                    width: `${Math.max(ciRight - ciLeft, 0.6)}%`,
                    background: color,
                  }}
                />
                <span
                  className="rtp-observed"
                  style={{ left: `${observedLeft}%`, background: color }}
                />
                {theoryLeft !== null && (
                  <span
                    className="rtp-theory"
                    style={{ left: `${theoryLeft}%` }}
                    aria-hidden="true"
                  />
                )}
              </span>
              <span className="rtp-values">
                <span className={`rtp-value-main tone-${tone}`}>
                  {formatPercent(metrics.empirical_rtp, 2)}
                </span>
                <span className="rtp-value-sub">
                  {formatPercentagePoints(metrics.rtp_delta, 2)}
                  {metrics.rtp_z_score !== null && (
                    <> · z {formatSignedNumber(metrics.rtp_z_score, 2)}</>
                  )}
                </span>
              </span>
            </button>
          );
        })}
      </div>

      <div className="chart-footnote">
        <span className="legend-item">
          <span className="legend-dot" /> CI range
        </span>
        <span className="legend-item">
          <span className="legend-ring" /> Observed RTP
        </span>
        <span className="legend-item">
          <span className="legend-diamond" /> Configured RTP
        </span>
      </div>
    </Panel>
  );
}
