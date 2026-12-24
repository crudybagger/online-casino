import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts';
import type { ExperimentRecord } from '../types';
import { describeExperiment, formatNumber, formatPercent } from '../lib/format';
import { Panel } from './KpiCard';

interface SessionDonutProps {
  record: ExperimentRecord | null;
}

const DONUT_COLORS = {
  profit: '#34d399',
  loss: '#fb7185',
  flat: '#64748b',
};

export function SessionDonut({ record }: SessionDonutProps) {
  const session = record?.report.session_metrics ?? null;
  const descriptor = record ? describeExperiment(record.id) : null;

  if (!record || !session) {
    return (
      <Panel title="Session outcomes" subtitle="Share of sessions ending above, below, or at bankroll.">
        <div className="empty-chart">
          No session simulation is attached to this run.
        </div>
      </Panel>
    );
  }

  const outcomes = [
    { name: 'Profit', value: session.session_profit_rate, color: DONUT_COLORS.profit },
    { name: 'Loss', value: session.session_loss_rate, color: DONUT_COLORS.loss },
    { name: 'Flat', value: session.session_flat_rate, color: DONUT_COLORS.flat },
  ];
  const chartData = outcomes.filter((outcome) => outcome.value > 0);

  return (
    <Panel
      title="Session outcomes"
      subtitle={`${formatNumber(session.sessions)} sessions × ${formatNumber(session.rounds_per_session)} rounds`}
      className="session-panel"
      action={
        descriptor && (
          <span className="panel-chip" style={{ color: descriptor.color }}>
            {descriptor.gameLabel}
          </span>
        )
      }
    >
      <div className="donut-layout">
        <div className="donut-chart-wrap">
          <ResponsiveContainer width="100%" height={220}>
            <PieChart>
              <Pie
                data={chartData}
                dataKey="value"
                nameKey="name"
                cx="50%"
                cy="50%"
                innerRadius={66}
                outerRadius={92}
                paddingAngle={3}
                cornerRadius={5}
                stroke="none"
                startAngle={90}
                endAngle={-270}
                isAnimationActive={false}
              >
                {chartData.map((entry) => (
                  <Cell key={entry.name} fill={entry.color} />
                ))}
              </Pie>
              <Tooltip
                formatter={(value) => formatPercent(Number(value), 1)}
                contentStyle={{
                  background: '#0b1220',
                  border: '1px solid rgba(148, 163, 184, 0.22)',
                  borderRadius: 12,
                  color: '#e2e8f0',
                  boxShadow: '0 14px 34px rgba(0, 0, 0, 0.4)',
                }}
                itemStyle={{ color: '#e2e8f0' }}
                labelStyle={{ color: '#94a3b8' }}
              />
            </PieChart>
          </ResponsiveContainer>
          <div className="donut-center" aria-hidden="true">
            <strong>{formatPercent(session.session_profit_rate, 1)}</strong>
            <span>end in profit</span>
          </div>
        </div>

        <div className="donut-legend">
          {outcomes.map((outcome) => (
            <div className="donut-legend-row" key={outcome.name}>
              <span className="legend-dot" style={{ background: outcome.color }} />
              <span className="donut-legend-name">{outcome.name}</span>
              <span className="donut-legend-value">
                {formatPercent(outcome.value, 1)}
              </span>
            </div>
          ))}
          <div className="donut-meta">
            <div>
              <span>Bankroll</span>
              <strong>{formatNumber(session.starting_bankroll)}</strong>
            </div>
            <div>
              <span>Bankruptcy</span>
              <strong>{formatPercent(session.bankruptcy_rate, 1)}</strong>
            </div>
            <div>
              <span>Mean end</span>
              <strong>{formatNumber(session.mean_ending_net)}</strong>
            </div>
          </div>
        </div>
      </div>
    </Panel>
  );
}
