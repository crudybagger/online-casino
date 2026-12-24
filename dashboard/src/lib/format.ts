import type { ExperimentRecord, RoundMetrics } from '../types';

const GAME_LABELS: Record<string, string> = {
  slots: 'Slots',
  roulette: 'Roulette',
  dice: 'Dice throw',
};

const TOKEN_LABELS: Record<string, string> = {
  slots: 'Slots',
  roulette: 'Roulette',
  dice: 'Dice throw',
  red: 'Red',
  black: 'Black',
  zero: 'Zero',
  number: 'Number',
  high: 'High',
  low: 'Low',
  fair: 'Fair',
  house: 'House',
  biased: 'Biased',
  rigged: 'Rigged',
  player: 'Player',
  edge: 'Edge',
  low_rtp: 'Low RTP',
};

const GAME_COLORS: Record<string, string> = {
  slots: '#34d399',
  roulette: '#60a5fa',
  dice: '#fbbf24',
};

const GAME_BACKDROPS: Record<string, string> = {
  slots: 'rgba(52, 211, 153, 0.14)',
  roulette: 'rgba(96, 165, 250, 0.14)',
  dice: 'rgba(251, 191, 36, 0.14)',
};

export interface ExperimentDescriptor {
  id: string;
  game: string;
  gameLabel: string;
  title: string;
  label: 'Fair baseline' | 'Bias profile';
  isBiased: boolean;
  color: string;
  backdrop: string;
}

function titleCase(value: string): string {
  return value
    .split(/[\s-]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

export function describeExperiment(id: string): ExperimentDescriptor {
  const tokens = id.split('_').filter(Boolean);
  const game = tokens[0] ?? 'unknown';
  const gameLabel = GAME_LABELS[game] ?? titleCase(game);
  const isBiased = !tokens.includes('fair');
  const variant = tokens.slice(1).map((token) => TOKEN_LABELS[token] ?? titleCase(token));
  const title = [gameLabel, ...variant].join(' · ');
  return {
    id,
    game,
    gameLabel,
    title,
    label: isBiased ? 'Bias profile' : 'Fair baseline',
    isBiased,
    color: GAME_COLORS[game] ?? '#a78bfa',
    backdrop: GAME_BACKDROPS[game] ?? 'rgba(167, 139, 250, 0.14)',
  };
}

export function getGameColor(game: string): string {
  return GAME_COLORS[game] ?? '#a78bfa';
}

export function getGameBackdrop(game: string): string {
  return GAME_BACKDROPS[game] ?? 'rgba(167, 139, 250, 0.14)';
}

export function formatPercent(value: number | null | undefined, digits = 2): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—';
  return `${(value * 100).toFixed(digits)}%`;
}

export function formatPercentagePoints(
  value: number | null | undefined,
  digits = 2,
): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—';
  const points = value * 100;
  const sign = points > 0 ? '+' : points < 0 ? '−' : '';
  return `${sign}${Math.abs(points).toFixed(digits)} pp`;
}

export function formatNumber(value: number | null | undefined, digits = 0): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—';
  return value.toLocaleString('en-US', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
}

export function formatSignedNumber(value: number | null | undefined, digits = 2): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—';
  const sign = value > 0 ? '+' : value < 0 ? '−' : '';
  return `${sign}${Math.abs(value).toFixed(digits)}`;
}

export function formatMultiple(value: number | null | undefined, digits = 2): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—';
  const sign = value > 0 ? '+' : value < 0 ? '−' : '';
  if (value === 0) return '0.00×';
  return `${sign}${Math.abs(value).toFixed(digits)}×`;
}

export function formatTimestamp(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export interface RtpDomain {
  min: number;
  max: number;
}

export function getRtpDomain(records: ExperimentRecord[]): RtpDomain {
  const values: number[] = [];
  for (const record of records) {
    const metrics = record.report.round_metrics;
    values.push(metrics.rtp_ci_low, metrics.rtp_ci_high);
    if (metrics.expected_rtp !== null) values.push(metrics.expected_rtp);
    values.push(metrics.empirical_rtp);
  }
  values.push(0.86, 1.0);
  const rawMin = Math.min(...values);
  const rawMax = Math.max(...values);
  const padding = Math.max(0.005, (rawMax - rawMin) * 0.08);
  return {
    min: Math.floor((rawMin - padding) * 100) / 100,
    max: Math.ceil((rawMax + padding) * 100) / 100,
  };
}

export function getRtpDeltaTone(metrics: RoundMetrics): 'positive' | 'negative' | 'neutral' {
  if (metrics.rtp_delta === null || Math.abs(metrics.rtp_delta) < 1e-9) return 'neutral';
  return metrics.rtp_delta > 0 ? 'positive' : 'negative';
}

export function outcomeTone(value: number, baseline = 0): 'positive' | 'negative' | 'neutral' {
  if (Math.abs(value - baseline) < 1e-9) return 'neutral';
  return value > baseline ? 'positive' : 'negative';
}

export function formatParameterValue(value: unknown): string {
  if (Array.isArray(value)) {
    return value.map((item) => String(item)).join(', ');
  }
  if (typeof value === 'number') {
    return Number.isInteger(value) ? value.toLocaleString('en-US') : value.toFixed(6).replace(/0+$/, '').replace(/\.$/, '');
  }
  if (typeof value === 'boolean') return value ? 'true' : 'false';
  if (value === null || value === undefined) return '—';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

export function parameterLabel(key: string): string {
  return key
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (char) => char.toUpperCase());
}
