export interface ProportionMetric {
  rate: number;
  ci_low: number;
  ci_high: number;
}

export interface QuantileMap {
  [key: string]: number;
}

export interface RoundMetrics {
  confidence: number;
  empirical_rtp: number;
  expected_rtp: number | null;
  house_edge_empirical: number;
  loss_rate: number;
  max_gross_multiplier: number;
  mean_net_return_ratio: number;
  min_gross_multiplier: number;
  n_rounds: number;
  net_return_ratio_quantiles: QuantileMap;
  net_win_rate: ProportionMetric;
  payout_frequency: ProportionMetric;
  push_rate: number;
  rtp_ci_half_width: number;
  rtp_ci_high: number;
  rtp_ci_low: number;
  rtp_delta: number | null;
  rtp_z_score: number | null;
  standard_error_rtp: number;
  sub_stake_payout_rate: ProportionMetric;
  total_gross_payout: number;
  total_net: number;
  total_stake: number;
  volatility_return_ratio: number;
  zero_payout_rate: number;
}

export interface SessionMetrics {
  assumed_stake: number;
  bankruptcy_rate: number;
  completion_rate: number;
  ending_net_quantiles: QuantileMap;
  mean_ending_net: number;
  mean_handle: number;
  mean_rounds_played: number;
  median_ending_net: number;
  rounds_per_session: number;
  rounds_played_quantiles: QuantileMap;
  seed: number;
  session_flat_rate: number;
  session_loss_rate: number;
  session_profit_rate: number;
  sessions: number;
  starting_bankroll: number;
}

export interface ModelInfo {
  game: string;
  rounds?: number;
  seed?: number;
  stake?: number;
  theoretical_rtp?: number;
  theoretical_house_edge?: number;
  theoretical_payout_frequency?: number;
  theoretical_net_win_rate?: number;
  parameters?: Record<string, unknown>;
  [key: string]: unknown;
}

export interface ReportResult {
  input: {
    samples: string;
    metadata: string | null;
  };
  model: ModelInfo;
  round_metrics: RoundMetrics;
  session_metrics: SessionMetrics | null;
  notes: string[];
}

export interface ExperimentRecord {
  id: string;
  report: ReportResult;
}

export interface ReportsPayload {
  generatedAt: string;
  reports: ExperimentRecord[];
}
