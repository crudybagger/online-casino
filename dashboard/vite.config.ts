import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const dashboardDir = path.dirname(fileURLToPath(import.meta.url));
const reportsDir = path.resolve(dashboardDir, '../reports');
const gameOrder: Record<string, number> = { slots: 0, roulette: 1, dice: 2 };

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function loadReportsPayload(): UnknownRecord {
  let files: string[] = [];
  try {
    files = fs
      .readdirSync(reportsDir)
      .filter((file) => file.endsWith('.json'))
      .sort();
  } catch (error) {
    console.warn(`[casino-reports] could not read reports directory: ${String(error)}`);
  }

  const reports: Array<{ id: string; report: UnknownRecord }> = [];
  for (const file of files) {
    const fullPath = path.join(reportsDir, file);
    try {
      const parsed: unknown = JSON.parse(fs.readFileSync(fullPath, 'utf-8'));
      if (!isRecord(parsed) || !isRecord(parsed.round_metrics)) {
        console.warn(`[casino-reports] skipping malformed report: ${file}`);
        continue;
      }
      reports.push({ id: file.replace(/\.json$/, ''), report: parsed });
    } catch (error) {
      console.warn(`[casino-reports] skipping unreadable report ${file}: ${String(error)}`);
    }
  }

  reports.sort((a, b) => {
    const aGame = String(isRecord(a.report.model) ? a.report.model.game ?? '' : '');
    const bGame = String(isRecord(b.report.model) ? b.report.model.game ?? '' : '');
    const gameDelta = (gameOrder[aGame] ?? 99) - (gameOrder[bGame] ?? 99);
    if (gameDelta !== 0) return gameDelta;
    const fairDelta = Number(a.id.includes('biased')) - Number(b.id.includes('biased'));
    if (fairDelta !== 0) return fairDelta;
    return a.id.localeCompare(b.id);
  });

  return {
    generatedAt: new Date().toISOString(),
    reports,
  };
}

function reportsPlugin(): Plugin {
  return {
    name: 'casino-reports',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const pathname = (req.url ?? '').split('?')[0];
        if (pathname !== '/api/reports.json') {
          next();
          return;
        }
        res.statusCode = 200;
        res.setHeader('Content-Type', 'application/json; charset=utf-8');
        res.setHeader('Cache-Control', 'no-store');
        res.end(JSON.stringify(loadReportsPayload()));
      });
    },
    generateBundle() {
      this.emitFile({
        type: 'asset',
        fileName: 'api/reports.json',
        source: JSON.stringify(loadReportsPayload()),
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), reportsPlugin()],
  server: {
    port: 5173,
    host: '0.0.0.0',
  },
  preview: {
    port: 4173,
    host: '0.0.0.0',
  },
  build: {
    // Recharts is the main bundle weight; keep the dashboard as one cached chunk.
    chunkSizeWarningLimit: 800,
  },
});
