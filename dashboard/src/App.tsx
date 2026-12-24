import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type CSSProperties,
} from 'react';
import type { ExperimentRecord, ReportsPayload } from './types';
import {
  describeExperiment,
  formatNumber,
  formatPercent,
  formatPercentagePoints,
  formatSignedNumber,
  formatTimestamp,
  getRtpDeltaTone,
  getRtpDomain,
} from './lib/format';
import { ComparisonTable } from './components/ComparisonTable';
import { GameIcon } from './components/GameIcon';
import { KpiCard } from './components/KpiCard';
import { ModelDetails } from './components/ModelDetails';
import { ReturnProfileChart } from './components/ReturnProfileChart';
import { RiskReturnScatter } from './components/RiskReturnScatter';
import { RtpIntervalPlot } from './components/RtpIntervalPlot';
import { SessionDonut } from './components/SessionDonut';

const GAME_TABS = [
  { id: 'all', label: 'All' },
  { id: 'slots', label: 'Slots' },
  { id: 'roulette', label: 'Roulette' },
  { id: 'dice', label: 'Dice' },
] as const;

const REPORTS_URL = `${import.meta.env.BASE_URL}api/reports.json`;

function LoadingScreen() {
  return (
    <div className="state-screen">
      <div className="state-card">
        <div className="state-spinner" aria-hidden="true" />
        <h1>Loading simulation reports</h1>
        <p>Reading `reports/*.json` from the repository.</p>
      </div>
    </div>
  );
}

function EmptyState({
  title,
  body,
  onRetry,
}: {
  title: string;
  body: string;
  onRetry?: () => void;
}) {
  return (
    <div className="state-screen">
      <div className="state-card">
        <div className="state-mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="26" height="26" fill="none" stroke="currentColor" strokeWidth="1.8">
            <path d="M4 18V9M10 18V5M16 18v-7M22 18H2" strokeLinecap="round" />
          </svg>
        </div>
        <h1>{title}</h1>
        <p>{body}</p>
        <div className="state-actions">
          <code>make demo</code>
          {onRetry && (
            <button type="button" className="refresh-button" onClick={onRetry}>
              Retry
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

function relativePosition(value: number, min: number, max: number): number {
  return Math.max(0, Math.min(100, ((value - min) / (max - min)) * 100));
}

function App() {
  const [payload, setPayload] = useState<ReportsPayload | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [gameFilter, setGameFilter] = useState<string>('all');

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await fetch(REPORTS_URL, { cache: 'no-store' });
      if (!response.ok) {
        throw new Error(`Report request failed with HTTP ${response.status}`);
      }
      const data = (await response.json()) as ReportsPayload;
      if (!data || !Array.isArray(data.reports)) {
        throw new Error('Unexpected report payload shape');
      }
      setPayload(data);
      setSelectedId((previous) => {
        if (previous && data.reports.some((record) => record.id === previous)) {
          return previous;
        }
        return (
          data.reports.find((record) => record.id === 'slots_fair')?.id ??
          data.reports[0]?.id ??
          null
        );
      });
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : 'Unknown loading error');
      setPayload(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const reports = payload?.reports ?? [];

  const filteredReports = useMemo(() => {
    if (gameFilter === 'all') return reports;
    return reports.filter((record) => record.report.model.game === gameFilter);
  }, [gameFilter, reports]);

  useEffect(() => {
    if (filteredReports.length === 0) return;
    setSelectedId((previous) => {
      if (previous && filteredReports.some((record) => record.id === previous)) {
        return previous;
      }
      return filteredReports[0].id;
    });
  }, [filteredReports]);

  const selectedRecord: ExperimentRecord | null =
    filteredReports.find((record) => record.id === selectedId) ??
    filteredReports[0] ??
    null;

  const totalRounds = reports.reduce(
    (sum, record) => sum + record.report.round_metrics.n_rounds,
    0,
  );

  const counts = useMemo(() => {
    return reports.reduce<Record<string, number>>(
      (accumulator, record) => {
        const game = record.report.model.game;
        accumulator[game] = (accumulator[game] ?? 0) + 1;
        return accumulator;
      },
      { all: reports.length },
    );
  }, [reports]);

  if (!payload && loading) return <LoadingScreen />;

  if (error && !payload) {
    return (
      <EmptyState
        title="Could not load simulation reports"
        body={`${error}. Make sure the dashboard server is running and reports exist.`}
        onRetry={() => void loadData()}
      />
    );
  }

  if (reports.length === 0) {
    return (
      <EmptyState
        title="No simulation reports yet"
        body="Run the fair and biased simulation demos, then refresh this dashboard."
        onRetry={() => void loadData()}
      />
    );
  }

  const descriptor = selectedRecord ? describeExperiment(selectedRecord.id) : null;
  const metrics = selectedRecord?.report.round_metrics ?? null;
  const session = selectedRecord?.report.session_metrics ?? null;
  const model = selectedRecord?.report.model ?? null;
  const domain = getRtpDomain(reports);
  const tone = metrics ? getRtpDeltaTone(metrics) : 'neutral';

  const kpis =
    metrics && selectedRecord
      ? [
          {
            label: 'House edge',
            value: formatPercent(metrics.house_edge_empirical, 2),
            detail: `Model ${formatPercent(model?.theoretical_house_edge ?? (metrics.expected_rtp === null ? null : 1 - metrics.expected_rtp), 2)}`,
            accent: '#fb7185',
            hint: 'Empirical 1 − RTP for the selected run.',
          },
          {
            label: 'Payout frequency',
            value: formatPercent(metrics.payout_frequency.rate, 2),
            detail: `95% CI ${formatPercent(metrics.payout_frequency.ci_low, 2)}–${formatPercent(metrics.payout_frequency.ci_high, 2)}`,
            accent: '#38bdf8',
            hint: 'P(gross payout > 0), including push returns.',
          },
          {
            label: 'Net win rate',
            value: formatPercent(metrics.net_win_rate.rate, 2),
            detail: `95% CI ${formatPercent(metrics.net_win_rate.ci_low, 2)}–${formatPercent(metrics.net_win_rate.ci_high, 2)}`,
            accent: '#a78bfa',
            hint: 'P(net result > 0) per round.',
          },
          {
            label: 'Volatility',
            value: `${metrics.volatility_return_ratio.toFixed(2)}×`,
            detail: 'Std. dev. per unit stake',
            accent: '#fbbf24',
            hint: 'Standard deviation of gross return per unit stake.',
          },
          {
            label: 'Session profit',
            value: session ? formatPercent(session.session_profit_rate, 1) : '—',
            detail: session
              ? `${formatNumber(session.sessions)} × ${formatNumber(session.rounds_per_session)}-round sessions`
              : 'No session simulation attached',
            accent: '#34d399',
            hint: 'Share of simulated sessions ending above starting bankroll.',
          },
          {
            label: 'Max gross win',
            value: `${formatNumber(metrics.max_gross_multiplier, 1)}×`,
            detail: `Observed in ${formatNumber(metrics.n_rounds)} rounds`,
            accent: '#f472b6',
            hint: 'Largest gross payout as a multiple of stake in the sample.',
          },
        ]
      : [];

  const hero = selectedRecord && descriptor && metrics && model ? (
    <section
      className="hero-card"
      style={
        {
          '--hero-accent': descriptor.color,
          '--hero-accent-soft': descriptor.backdrop,
        } as CSSProperties
      }
    >
      <div className="hero-copy">
        <div className="eyebrow">
          <span className="hero-game-tag">
            <GameIcon game={descriptor.game} size={15} />
            {descriptor.gameLabel}
          </span>
          <span className={descriptor.isBiased ? 'badge badge-bias' : 'badge badge-fair'}>
            {descriptor.label}
          </span>
        </div>
        <h1>{descriptor.title}</h1>
        <p className="hero-sub">
          {descriptor.isBiased
            ? 'Explicit bias profile: outcome probabilities or payouts differ from the baseline model.'
            : 'Baseline configuration using the default model parameters.'}{' '}
          Every run is reproducible from its seed and saved metadata.
        </p>
        <div className="hero-meta">
          <span>
            <small>Rounds</small>
            <strong>{formatNumber(metrics.n_rounds)}</strong>
          </span>
          <span>
            <small>Stake</small>
            <strong>{formatNumber(model.stake)}</strong>
          </span>
          <span>
            <small>Seed</small>
            <strong>{model.seed ?? '—'}</strong>
          </span>
          <span>
            <small>Research RNG</small>
            <strong>xoshiro256**</strong>
          </span>
        </div>
      </div>

      <div className="hero-rtp">
        <div className="hero-rtp-head">
          <span>Empirical RTP</span>
          <span className={`hero-delta tone-${tone}`}>
            {formatPercentagePoints(metrics.rtp_delta, 2)} vs model
          </span>
        </div>
        <div className="hero-rtp-value">{formatPercent(metrics.empirical_rtp, 3)}</div>
        <div className="hero-rtp-sub">
          Model {formatPercent(metrics.expected_rtp, 3)} · z-score{' '}
          {formatSignedNumber(metrics.rtp_z_score, 2)} · 95% CI{' '}
          {formatPercent(metrics.rtp_ci_low, 2)}–{formatPercent(metrics.rtp_ci_high, 2)}
        </div>
        <div className="hero-ci" aria-hidden="true">
          <span
            className="hero-ci-range"
            style={{
              left: `${relativePosition(metrics.rtp_ci_low, domain.min, domain.max)}%`,
              width: `${Math.max(
                relativePosition(metrics.rtp_ci_high, domain.min, domain.max) -
                  relativePosition(metrics.rtp_ci_low, domain.min, domain.max),
                1,
              )}%`,
            }}
          />
          <span
            className="hero-ci-point"
            style={{ left: `${relativePosition(metrics.empirical_rtp, domain.min, domain.max)}%` }}
          />
          {metrics.expected_rtp !== null && (
            <span
              className="hero-ci-model"
              style={{ left: `${relativePosition(metrics.expected_rtp, domain.min, domain.max)}%` }}
            />
          )}
        </div>
        <div className="hero-ci-scale">
          <span>{formatPercent(domain.min, 0)}</span>
          <span>confidence interval</span>
          <span>{formatPercent(domain.max, 0)}</span>
        </div>
      </div>
    </section>
  ) : null;

  const mainContent = selectedRecord ? (
    <>
      {hero}

      <section className="kpi-grid" aria-label="Selected run headline metrics">
        {kpis.map((kpi) => (
          <KpiCard key={kpi.label} {...kpi} />
        ))}
      </section>

      <div className="chart-grid chart-grid-main">
        <RtpIntervalPlot
          records={filteredReports}
          selectedId={selectedRecord.id}
          onSelect={setSelectedId}
        />
        <SessionDonut record={selectedRecord} />
      </div>

      <div className="chart-grid chart-grid-even">
        <ReturnProfileChart record={selectedRecord} />
        <RiskReturnScatter
          records={filteredReports}
          selectedId={selectedRecord.id}
          onSelect={setSelectedId}
        />
      </div>

      <ComparisonTable
        records={filteredReports}
        selectedId={selectedRecord.id}
        onSelect={setSelectedId}
      />

      <ModelDetails record={selectedRecord} />
    </>
  ) : (
    <div className="panel filter-empty">
      <h2>No runs match this filter</h2>
      <p>Reset to all simulations to continue exploring.</p>
      <button type="button" className="refresh-button" onClick={() => setGameFilter('all')}>
        Show all runs
      </button>
    </div>
  );

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="22" height="22" fill="none">
              <circle cx="7" cy="12" r="2.2" fill="#34d399" />
              <circle cx="12" cy="7" r="1.8" fill="#38bdf8" />
              <circle cx="17" cy="12" r="2.2" fill="#34d399" />
              <circle cx="12" cy="17" r="1.8" fill="#38bdf8" />
              <circle cx="12" cy="12" r="1.4" fill="#f8fafc" />
            </svg>
          </span>
          <div className="brand-text">
            <span className="brand-name">Casino Lab</span>
            <span className="brand-sub">Simulation Observatory</span>
          </div>
        </div>

        <div className="topbar-right">
          <div className="topbar-stats">
            <span>
              <strong>{reports.length}</strong> experiments
            </span>
            <span>
              <strong>{formatNumber(totalRounds)}</strong> simulated rounds
            </span>
          </div>
          <button
            type="button"
            className={`refresh-button ${loading ? 'is-loading' : ''}`}
            onClick={() => void loadData()}
            disabled={loading}
          >
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M20 11a8 8 0 1 0-2.3 6.1" />
              <path d="M20 5v6h-6" />
            </svg>
            {loading ? 'Refreshing' : 'Refresh data'}
          </button>
        </div>
      </header>

      <div className="workspace">
        <aside className="sidebar">
          <div className="sidebar-head">
            <div>
              <span className="sidebar-eyebrow">Simulation library</span>
              <span className="sidebar-title">Experiment runs</span>
            </div>
            <span className="sidebar-count">{filteredReports.length}</span>
          </div>

          <div className="filter-row" role="tablist" aria-label="Filter experiments by game">
            {GAME_TABS.map((tab) => {
              const active = gameFilter === tab.id;
              const count = counts[tab.id] ?? 0;
              return (
                <button
                  key={tab.id}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  className={`filter-pill ${active ? 'is-active' : ''}`}
                  onClick={() => setGameFilter(tab.id)}
                >
                  {tab.label}
                  <span>{count}</span>
                </button>
              );
            })}
          </div>

          <div className="experiment-list">
            {filteredReports.map((record) => {
              const itemDescriptor = describeExperiment(record.id);
              const itemMetrics = record.report.round_metrics;
              const itemSession = record.report.session_metrics;
              const active = record.id === selectedRecord?.id;
              return (
                <button
                  key={record.id}
                  type="button"
                  className={`experiment-card ${active ? 'is-active' : ''}`}
                  style={
                    {
                      '--experiment-color': itemDescriptor.color,
                      '--experiment-soft': itemDescriptor.backdrop,
                    } as CSSProperties
                  }
                  onClick={() => setSelectedId(record.id)}
                  aria-pressed={active}
                >
                  <span className="experiment-icon">
                    <GameIcon game={itemDescriptor.game} size={18} />
                  </span>
                  <span className="experiment-copy">
                    <span className="experiment-title">{itemDescriptor.title}</span>
                    <span className="experiment-meta">
                      {formatPercent(itemMetrics.empirical_rtp, 2)} RTP
                      {itemSession
                        ? ` · ${formatPercent(itemSession.session_profit_rate, 1)} profit`
                        : ''}
                    </span>
                  </span>
                  <span
                    className={`experiment-status ${itemDescriptor.isBiased ? 'is-bias' : 'is-fair'}`}
                    title={itemDescriptor.label}
                  />
                </button>
              );
            })}
            {filteredReports.length === 0 && (
              <div className="sidebar-empty">No simulations in this game family yet.</div>
            )}
          </div>

          <div className="sidebar-foot">
            <span className="legend-dot legend-dot-fair" /> Fair baseline
            <span className="legend-dot legend-dot-bias" /> Bias profile
            <p>Reports are loaded live from `reports/*.json`.</p>
          </div>
        </aside>

        <main className="content">{mainContent}</main>
      </div>

      <footer className="footer">
        <span>Research sandbox · explicit bias profiles · not for real-money deployment</span>
        <span>
          Data refreshed {formatTimestamp(payload?.generatedAt ?? '')} ·{' '}
          {loading ? 'refreshing…' : 'source: reports/*.json'}
        </span>
      </footer>
    </div>
  );
}

export default App;
