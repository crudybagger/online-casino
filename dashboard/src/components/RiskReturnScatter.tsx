import { useMemo, useState, type KeyboardEvent } from 'react';
import type { ExperimentRecord, SessionMetrics } from '../types';
import { describeExperiment, formatPercent, getGameColor } from '../lib/format';
import { Panel } from './KpiCard';

interface RiskReturnScatterProps {
  records: ExperimentRecord[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}

interface ScatterPoint {
  record: ExperimentRecord;
  session: SessionMetrics;
  id: string;
  x: number;
  y: number;
  color: string;
  title: string;
  game: string;
}

const WIDTH = 570;
const HEIGHT = 300;
const PADDING = { top: 26, right: 26, bottom: 48, left: 58 };

function paddedDomain(values: number[], fallbackSpan: number): [number, number] {
  const min = Math.min(...values);
  const max = Math.max(...values);
  const span = max - min;
  // Near-identical values would otherwise produce a microscopic domain with
  // unreadable duplicate ticks (for example two runs with volatility ≈ 1.00×).
  if (span < Math.max(0.001, Math.abs(max) * 0.02)) {
    const center = (min + max) / 2;
    return [center - fallbackSpan / 2, center + fallbackSpan / 2];
  }
  const pad = span * 0.14;
  return [min - pad, max + pad];
}

function scale(value: number, domain: [number, number], start: number, end: number): number {
  const ratio = (value - domain[0]) / (domain[1] - domain[0]);
  return start + ratio * (end - start);
}

export function RiskReturnScatter({ records, selectedId, onSelect }: RiskReturnScatterProps) {
  const [hoveredId, setHoveredId] = useState<string | null>(null);

  const points = useMemo<ScatterPoint[]>(
    () =>
      records.flatMap((record) => {
        const session = record.report.session_metrics;
        if (!session) return [];
        const descriptor = describeExperiment(record.id);
        return [
          {
            record,
            session,
            id: record.id,
            x: record.report.round_metrics.volatility_return_ratio,
            y: session.session_profit_rate * 100,
            color: getGameColor(descriptor.game),
            title: descriptor.title,
            game: descriptor.game,
          },
        ];
      }),
    [records],
  );

  if (points.length === 0) {
    return (
      <Panel title="Risk vs session profit" subtitle="Volatility against simulated session profit rate.">
        <div className="empty-chart">No session metrics available for this selection.</div>
      </Panel>
    );
  }

  const plotWidth = WIDTH - PADDING.left - PADDING.right;
  const plotHeight = HEIGHT - PADDING.top - PADDING.bottom;
  const xDomain = paddedDomain(
    points.map((point) => point.x),
    0.6,
  );
  const yDomain = paddedDomain(
    points.map((point) => point.y),
    10,
  );
  const xSpan = xDomain[1] - xDomain[0];
  const ySpan = yDomain[1] - yDomain[0];
  const xTickDigits = xSpan < 2 ? 2 : 1;
  const yTickDigits = ySpan < 12 ? 1 : 0;

  const xTicks = Array.from({ length: 5 }, (_, index) => {
    return xDomain[0] + ((xDomain[1] - xDomain[0]) * index) / 4;
  });
  const yTicks = Array.from({ length: 5 }, (_, index) => {
    return yDomain[0] + ((yDomain[1] - yDomain[0]) * index) / 4;
  });

  const px = (value: number) =>
    scale(value, xDomain, PADDING.left, PADDING.left + plotWidth);
  const py = (value: number) =>
    scale(value, yDomain, PADDING.top + plotHeight, PADDING.top);

  const activeId = hoveredId ?? selectedId;
  const activePoint =
    points.find((point) => point.id === activeId) ??
    points.find((point) => point.id === selectedId) ??
    points[0];

  const games = Array.from(new Set(points.map((point) => point.game)));

  const handleKeyDown = (event: KeyboardEvent<SVGGElement>, id: string) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onSelect(id);
    }
  };

  return (
    <Panel
      title="Risk vs session profit"
      subtitle="Each point is one run. Click to inspect; higher volatility can lift session profit chance without changing RTP."
      action={
        <div className="legend legend-wrap">
          {games.map((game) => (
            <span className="legend-item" key={game}>
              <span className="legend-dot" style={{ background: getGameColor(game) }} />
              {game}
            </span>
          ))}
        </div>
      }
    >
      <div className="scatter-wrap">
        <svg
          className="scatter-svg"
          viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
          role="img"
          aria-label="Scatter plot of volatility against session profit rate"
        >
          {yTicks.map((tick) => {
            const y = py(tick);
            return (
              <g key={`y-${tick}`}>
                <line
                  x1={PADDING.left}
                  x2={WIDTH - PADDING.right}
                  y1={y}
                  y2={y}
                  stroke="rgba(148, 163, 184, 0.12)"
                  strokeDasharray="4 6"
                />
                <text
                  x={PADDING.left - 10}
                  y={y}
                  textAnchor="end"
                  dominantBaseline="middle"
                  fill="#94a3b8"
                  fontSize="11"
                >
                  {tick.toFixed(yTickDigits)}%
                </text>
              </g>
            );
          })}

          {xTicks.map((tick) => {
            const x = px(tick);
            return (
              <g key={`x-${tick}`}>
                <line
                  x1={x}
                  x2={x}
                  y1={PADDING.top}
                  y2={PADDING.top + plotHeight}
                  stroke="rgba(148, 163, 184, 0.07)"
                />
                <text
                  x={x}
                  y={PADDING.top + plotHeight + 22}
                  textAnchor="middle"
                  fill="#94a3b8"
                  fontSize="11"
                >
                  {tick.toFixed(xTickDigits)}×
                </text>
              </g>
            );
          })}

          <line
            x1={PADDING.left}
            x2={PADDING.left + plotWidth}
            y1={PADDING.top + plotHeight}
            y2={PADDING.top + plotHeight}
            stroke="rgba(148, 163, 184, 0.3)"
          />
          <line
            x1={PADDING.left}
            x2={PADDING.left}
            y1={PADDING.top}
            y2={PADDING.top + plotHeight}
            stroke="rgba(148, 163, 184, 0.3)"
          />

          <text
            x={PADDING.left + plotWidth / 2}
            y={HEIGHT - 7}
            textAnchor="middle"
            fill="#64748b"
            fontSize="11"
          >
            Volatility (σ per unit stake)
          </text>
          <text
            transform={`translate(15 ${PADDING.top + plotHeight / 2}) rotate(-90)`}
            textAnchor="middle"
            fill="#64748b"
            fontSize="11"
          >
            Session profit rate
          </text>

          {points.map((point) => {
            const cx = px(point.x);
            const cy = py(point.y);
            const selected = point.id === selectedId;
            const active = point.id === activeId;
            const labelOnLeft = cx > PADDING.left + plotWidth * 0.62;
            const labelX = labelOnLeft ? cx - 13 : cx + 13;
            const labelY = cy < PADDING.top + 26 ? cy + 22 : cy - 12;

            return (
              <g
                key={point.id}
                className="scatter-point"
                role="button"
                tabIndex={0}
                aria-label={`${point.title}: volatility ${point.x.toFixed(2)}, session profit ${formatPercent(point.session.session_profit_rate, 1)}`}
                aria-pressed={selected}
                onClick={() => onSelect(point.id)}
                onKeyDown={(event) => handleKeyDown(event, point.id)}
                onMouseEnter={() => setHoveredId(point.id)}
                onMouseLeave={() => setHoveredId(null)}
                onFocus={() => setHoveredId(point.id)}
                onBlur={() => setHoveredId(null)}
              >
                {active && (
                  <circle
                    cx={cx}
                    cy={cy}
                    r={selected ? 15 : 12}
                    fill={point.color}
                    opacity={selected ? 0.2 : 0.12}
                  />
                )}
                <circle
                  cx={cx}
                  cy={cy}
                  r={selected ? 7.5 : 6}
                  fill={point.color}
                  stroke="#0b1220"
                  strokeWidth={2.5}
                />
                {selected && (
                  <circle cx={cx} cy={cy} r={2.3} fill="#f8fafc" opacity={0.95} />
                )}
                {active && (
                  <text
                    x={labelX}
                    y={labelY}
                    textAnchor={labelOnLeft ? 'end' : 'start'}
                    fill="#e2e8f0"
                    fontSize="11"
                    fontWeight={600}
                    pointerEvents="none"
                  >
                    {point.title}
                  </text>
                )}
                <title>
                  {`${point.title}\nVolatility: ${point.x.toFixed(2)}×\nSession profit: ${formatPercent(point.session.session_profit_rate, 1)}\nHouse edge: ${formatPercent(point.record.report.round_metrics.house_edge_empirical, 2)}`}
                </title>
              </g>
            );
          })}
        </svg>
      </div>

      <div className="scatter-readout">
        <div>
          <span className="readout-kicker">Inspecting</span>
          <strong>{activePoint.title}</strong>
        </div>
        <div>
          <span>Volatility</span>
          <strong>{activePoint.x.toFixed(2)}×</strong>
        </div>
        <div>
          <span>Session profit</span>
          <strong>{formatPercent(activePoint.session.session_profit_rate, 1)}</strong>
        </div>
        <div>
          <span>House edge</span>
          <strong>{formatPercent(activePoint.record.report.round_metrics.house_edge_empirical, 2)}</strong>
        </div>
      </div>
    </Panel>
  );
}
