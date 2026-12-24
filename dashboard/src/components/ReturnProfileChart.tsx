import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import type { ExperimentRecord } from '../types';
import { formatMultiple, formatNumber, formatPercent } from '../lib/format';
import { Panel } from './KpiCard';

interface ReturnProfileChartProps {
  record: ExperimentRecord | null;
}

const QUANTILE_KEYS = ['p01', 'p05', 'p50', 'p95', 'p99'] as const;

export function ReturnProfileChart({ record }: ReturnProfileChartProps) {
  if (!record) return null;

  const metrics = record.report.round_metrics;
  const data = QUANTILE_KEYS.map((key) => ({
    label: key.toUpperCase(),
    value: metrics.net_return_ratio_quantiles[key] ?? 0,
  }));

  return (
    <Panel
      title="Net return profile"
      subtitle="Per-round net result at key quantiles, measured in multiples of stake."
      className="profile-panel"
    >
      <div className="profile-chart">
        <ResponsiveContainer width="100%" height={246}>
          <BarChart data={data} margin={{ top: 12, right: 8, left: -14, bottom: 0 }}>
            <CartesianGrid
              vertical={false}
              stroke="rgba(148, 163, 184, 0.12)"
              strokeDasharray="4 6"
            />
            <XAxis
              dataKey="label"
              tickLine={false}
              axisLine={false}
              tick={{ fill: '#94a3b8', fontSize: 12 }}
            />
            <YAxis
              tickLine={false}
              axisLine={false}
              width={56}
              tick={{ fill: '#94a3b8', fontSize: 11 }}
              tickFormatter={(value) => formatMultiple(Number(value), 1)}
            />
            <ReferenceLine y={0} stroke="rgba(148, 163, 184, 0.35)" />
            <Tooltip
              cursor={{ fill: 'rgba(148, 163, 184, 0.06)' }}
              formatter={(value) => [formatMultiple(Number(value), 2), 'Net return']}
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
            <Bar
              dataKey="value"
              maxBarSize={58}
              radius={[6, 6, 0, 0]}
              isAnimationActive={false}
            >
              {data.map((entry) => (
                <Cell
                  key={entry.label}
                  fill={
                    entry.value > 0
                      ? '#34d399'
                      : entry.value < 0
                        ? '#fb7185'
                        : '#64748b'
                  }
                  fillOpacity={0.9}
                />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      </div>

      <div className="stat-strip">
        <div>
          <span>Volatility</span>
          <strong>{metrics.volatility_return_ratio.toFixed(2)}×</strong>
        </div>
        <div>
          <span>Mean net / round</span>
          <strong>{formatPercent(metrics.mean_net_return_ratio, 2)}</strong>
        </div>
        <div>
          <span>Max gross win</span>
          <strong>{formatNumber(metrics.max_gross_multiplier, 1)}×</strong>
        </div>
      </div>
    </Panel>
  );
}
