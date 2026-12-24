import type { KeyboardEvent } from 'react';
import type { ExperimentRecord } from '../types';
import {
  describeExperiment,
  formatNumber,
  formatPercent,
  formatPercentagePoints,
  getRtpDeltaTone,
} from '../lib/format';
import { GameIcon } from './GameIcon';
import { Panel } from './KpiCard';

interface ComparisonTableProps {
  records: ExperimentRecord[];
  selectedId: string | null;
  onSelect: (id: string) => void;
}

export function ComparisonTable({ records, selectedId, onSelect }: ComparisonTableProps) {
  const handleKeyDown = (event: KeyboardEvent<HTMLTableRowElement>, id: string) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      onSelect(id);
    }
  };

  return (
    <Panel
      title="Experiment matrix"
      subtitle="All loaded runs side by side. Click any row to focus the detail panels."
      className="table-panel"
      action={<span className="panel-count">{records.length} runs</span>}
    >
      <div className="table-scroll">
        <table className="comparison-table">
          <thead>
            <tr>
              <th>Experiment</th>
              <th className="num">RTP</th>
              <th className="num">House edge</th>
              <th className="num">Payout freq.</th>
              <th className="num">Net win rate</th>
              <th className="num">Volatility</th>
              <th className="num">Session profit</th>
            </tr>
          </thead>
          <tbody>
            {records.map((record) => {
              const metrics = record.report.round_metrics;
              const session = record.report.session_metrics;
              const descriptor = describeExperiment(record.id);
              const selected = record.id === selectedId;
              const deltaTone = getRtpDeltaTone(metrics);

              return (
                <tr
                  key={record.id}
                  className={selected ? 'is-selected' : ''}
                  onClick={() => onSelect(record.id)}
                  onKeyDown={(event) => handleKeyDown(event, record.id)}
                  tabIndex={0}
                  aria-selected={selected}
                >
                  <td>
                    <div className="table-experiment">
                      <span
                        className="experiment-icon"
                        style={{
                          color: descriptor.color,
                          background: descriptor.backdrop,
                        }}
                      >
                        <GameIcon game={descriptor.game} size={17} />
                      </span>
                      <span className="table-experiment-copy">
                        <strong>{descriptor.title}</strong>
                        <span>
                          {formatNumber(metrics.n_rounds)} rounds ·{' '}
                          <span className={descriptor.isBiased ? 'badge badge-bias' : 'badge badge-fair'}>
                            {descriptor.label}
                          </span>
                        </span>
                      </span>
                    </div>
                  </td>
                  <td className="num">
                    <strong>{formatPercent(metrics.empirical_rtp, 2)}</strong>
                    <span className={`cell-sub tone-${deltaTone}`}>
                      {formatPercentagePoints(metrics.rtp_delta, 2)}
                    </span>
                  </td>
                  <td className="num">{formatPercent(metrics.house_edge_empirical, 2)}</td>
                  <td className="num">
                    {formatPercent(metrics.payout_frequency.rate, 2)}
                    <span className="cell-sub">
                      {formatPercent(metrics.payout_frequency.ci_low, 2)}–
                      {formatPercent(metrics.payout_frequency.ci_high, 2)}
                    </span>
                  </td>
                  <td className="num">
                    {formatPercent(metrics.net_win_rate.rate, 2)}
                    <span className="cell-sub">
                      {formatPercent(metrics.net_win_rate.ci_low, 2)}–
                      {formatPercent(metrics.net_win_rate.ci_high, 2)}
                    </span>
                  </td>
                  <td className="num">{metrics.volatility_return_ratio.toFixed(2)}×</td>
                  <td className="num">
                    {session ? (
                      <>
                        <strong>{formatPercent(session.session_profit_rate, 1)}</strong>
                        <span className="cell-sub">
                          {formatPercent(session.bankruptcy_rate, 1)} bankrupt
                        </span>
                      </>
                    ) : (
                      '—'
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}
