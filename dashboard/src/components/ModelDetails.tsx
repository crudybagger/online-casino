import type { ExperimentRecord } from '../types';
import {
  describeExperiment,
  formatNumber,
  formatParameterValue,
  formatPercent,
  parameterLabel,
} from '../lib/format';
import { Panel } from './KpiCard';

interface ModelDetailsProps {
  record: ExperimentRecord;
}

export function ModelDetails({ record }: ModelDetailsProps) {
  const { model, notes } = record.report;
  const descriptor = describeExperiment(record.id);
  const parameters = Object.entries(model.parameters ?? {});

  return (
    <div className="detail-grid">
      <Panel
        title="Run configuration"
        subtitle={`${descriptor.title} · seed ${model.seed ?? '—'} · stake ${formatNumber(model.stake)}`}
        action={
          <span
            className="config-swatch"
            style={{ background: descriptor.color }}
            title={descriptor.gameLabel}
          />
        }
      >
        <dl className="config-grid">
          <div>
            <dt>Game</dt>
            <dd>{descriptor.gameLabel}</dd>
          </div>
          <div>
            <dt>Rounds</dt>
            <dd>{formatNumber(model.rounds)}</dd>
          </div>
          <div>
            <dt>Seed</dt>
            <dd>{model.seed ?? '—'}</dd>
          </div>
          <div>
            <dt>Stake</dt>
            <dd>{formatNumber(model.stake)}</dd>
          </div>
          <div>
            <dt>Theoretical RTP</dt>
            <dd>{formatPercent(model.theoretical_rtp, 4)}</dd>
          </div>
          <div>
            <dt>Model win rate</dt>
            <dd>{formatPercent(model.theoretical_net_win_rate, 3)}</dd>
          </div>
          {parameters.map(([key, value]) => (
            <div key={key} className="config-wide">
              <dt>{parameterLabel(key)}</dt>
              <dd>{formatParameterValue(value)}</dd>
            </div>
          ))}
        </dl>
      </Panel>

      <Panel title="Method notes" subtitle="Assumptions carried by the statistics layer.">
        <ul className="notes-list">
          {notes.map((note) => (
            <li key={note}>{note}</li>
          ))}
        </ul>
        <div className="provenance">
          <div>
            <span>Samples</span>
            <code>{record.report.input.samples}</code>
          </div>
          <div>
            <span>Metadata</span>
            <code>{record.report.input.metadata ?? '—'}</code>
          </div>
        </div>
      </Panel>
    </div>
  );
}
