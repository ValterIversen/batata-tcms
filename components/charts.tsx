import { Fragment, type ReactNode } from 'react';

import { ScrollToEnd } from '@/components/client/effects.tsx';
import {
  executedCount, percent, pointPassRate, progressCount, resultStatuses,
  type ExecutionPoint, type MonthPoint, type Progress, type ResultStatus,
} from '@/lib/domain/index.ts';
import { cx } from '@/lib/web/cx.ts';
import { t } from '@/lib/web/page.ts';

export const StatTile = ({ label, value, hint }: { label: string; value: string | number; hint?: string }) => (
  <div className="card p-4">
    <p className="text-xs font-medium uppercase tracking-wide text-muted">{label}</p>
    <p className="mt-1 text-2xl font-semibold tabular-nums">{value}</p>
    {hint && <p className="mt-0.5 text-xs text-muted">{hint}</p>}
  </div>
);

const Swatch = ({ color, children }: { color: string; children: ReactNode }) => (
  <li className="flex items-center gap-1.5">
    <span className="size-2.5 rounded-sm" style={{ backgroundColor: color }} />
    {children}
  </li>
);

const resultColor: Record<ResultStatus, string> = {
  passed: 'var(--chart-passed)', failed: 'var(--chart-failed)', blocked: 'var(--chart-blocked)', skipped: 'var(--chart-skipped)',
  not_run: 'var(--chart-notrun)',
};

// StatusBar é a barra empilhada com a distribuição de resultados de uma execução, com
// legenda e números visíveis. A ordem é sempre a mesma, então a posição também diz algo.
export function StatusBar({ progress }: { progress: Progress }) {
  const slices = ([...resultStatuses, 'not_run'] as const).map((status) => ({ status, count: progressCount(progress, status) }));
  return (
    <div>
      <div className="flex h-3 gap-0.5 overflow-hidden rounded-full bg-surface-3">
        {slices.map(({ status, count }) => count > 0 && (
          <div
            key={status} className="first:rounded-l-full last:rounded-r-full" title={`${t(`result.${status}`)}: ${count}`}
            style={{ width: `${percent(count, progress.total)}%`, backgroundColor: resultColor[status] }}
          />
        ))}
      </div>
      <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs">
        {slices.map(({ status, count }) => (
          <Swatch key={status} color={resultColor[status]}>
            <span className="text-muted">{t(`result.${status}`)}</span>
            <span className="font-medium tabular-nums">{count}</span>
          </Swatch>
        ))}
      </ul>
    </div>
  );
}

// Geometria do gráfico de linha, com margem para o marcador não ser cortado nas pontas.
const width = 800;
const height = 200;
const pad = 10;
// axis é a faixa reservada aos rótulos 0%, 50% e 100%.
const axis = 40;

const xAt = (index: number, total: number): number => {
  const usable = width - axis - pad;
  return Number((axis + (total <= 1 ? usable / 2 : (usable * index) / (total - 1))).toFixed(1));
};

const yAt = (rate: number): number => Number((pad + (height - 2 * pad) * (1 - rate / 100)).toFixed(1));

// PassRateChart mostra a evolução da taxa de aprovação ao longo das execuções. É uma série
// só, e o título já diz o que ela mede, então não há legenda.
export function PassRateChart({ points }: { points: ExecutionPoint[] }) {
  if (points.length < 2) return <p className="py-6 text-center text-sm text-muted">{t('reports.need_more_executions')}</p>;
  const label = ({ runName, number }: ExecutionPoint) => `${runName} #${number}`;
  const last = points[points.length - 1];
  return (
    <figure>
      <ScrollToEnd>
        <svg viewBox={`0 0 ${width} ${height}`} className="w-full min-w-160" role="img" aria-label={t('reports.pass_rate_evolution')}>
          {/* As linhas de referência são discretas e trazem o valor à esquerda. */}
          {[0, 50, 100].map((rate) => (
            <Fragment key={rate}>
              <line x1="34" x2={width} y1={yAt(rate)} y2={yAt(rate)} stroke="currentColor" className="text-line" strokeWidth="1" />
              <text x="28" y={yAt(rate)} textAnchor="end" dominantBaseline="middle" className="fill-current text-muted" fontSize="11">
                {`${rate}%`}
              </text>
            </Fragment>
          ))}
          <polyline
            points={points.map((point, i) => `${xAt(i, points.length)},${yAt(pointPassRate(point))}`).join(' ')} fill="none"
            stroke={resultColor.passed} strokeWidth="2" strokeLinejoin="round" strokeLinecap="round"
          />
          {points.map((point, i) => (
            <circle
              key={point.executionId} cx={xAt(i, points.length)} cy={yAt(pointPassRate(point))} r="4.5" fill={resultColor.passed}
              stroke="var(--surface)" strokeWidth="2"
            >
              <title>
                {`${point.runName} · ${t('runs.execution_number', point.number)}: ${pointPassRate(point)}% (${point.progress.passed}/${executedCount(point.progress)})`}
              </title>
            </circle>
          ))}
        </svg>
      </ScrollToEnd>
      <figcaption className="mt-1 flex justify-between text-xs text-muted">
        <span>{label(points[0])}</span>
        <span className="font-medium text-body">{pointPassRate(last)}% · {label(last)}</span>
      </figcaption>
    </figure>
  );
}

export interface Bar {
  label: string;
  count: number;
  color: string;
}

// BarChart desenha barras horizontais com rótulo e valor.
export function BarChart({ bars }: { bars: Bar[] }) {
  const highest = Math.max(...bars.map(({ count }) => count));
  return (
    <ul className="space-y-2">
      {bars.map(({ label, count, color }) => (
        <li key={label} className="flex items-center gap-3">
          <span className="w-28 shrink-0 text-xs text-muted">{label}</span>
          <span className="h-3 flex-1 overflow-hidden rounded-full bg-surface-3">
            <span
              className="block h-full rounded-full" title={`${label}: ${count}`}
              // Uma barra com valor sempre aparece, mesmo que mínima.
              style={{ width: `${count > 0 ? Math.max(2, percent(count, highest)) : 0}%`, backgroundColor: color }}
            />
          </span>
          <span className="w-8 shrink-0 text-right text-xs font-medium tabular-nums">{count}</span>
        </li>
      ))}
    </ul>
  );
}

const monthSeries = [
  { field: 'created', color: 'var(--chart-failed)' }, { field: 'fixed', color: 'var(--chart-passed)' },
] as const;

export const MonthlyLegend = () => (
  <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted">
    {monthSeries.map(({ field, color }) => <Swatch key={field} color={color}>{t(`reports.${field}`)}</Swatch>)}
  </ul>
);

// MonthlyChart mostra, em colunas lado a lado, quantos bugs entraram e quantos foram
// corrigidos em cada mês. O valor vai escrito sobre cada coluna, para a leitura não depender
// da cor.
export function MonthlyChart({ points }: { points: MonthPoint[] }) {
  if (points.length === 0) return <p className="py-6 text-center text-sm text-muted">{t('reports.no_data')}</p>;
  const highest = Math.max(1, ...points.flatMap(({ created, fixed }) => [created, fixed]));
  return (
    <ScrollToEnd>
      <ul className="flex">
        {points.map((point) => {
          const month = `${t(`month.${point.start.getMonth() + 1}`)}/${String(point.start.getFullYear()).slice(-2)}`;
          return (
            <li key={month} className="min-w-14 flex-1">
              <div className="border-line flex h-36 justify-center gap-0.5 border-b">
                {monthSeries.map(({ field, color }) => {
                  const count = point[field];
                  const label = t(`reports.${field}`);
                  return (
                    <div
                      key={field} className="flex h-full w-5 flex-col justify-end text-center text-xs tabular-nums"
                      title={`${month} · ${label}: ${count}`}
                    >
                      <span className="sr-only">{label}</span>
                      <span className={cx(count === 0 && 'text-muted')}>{count}</span>
                      {/* Descontada a linha do valor, todas as colunas ficam na mesma escala. */}
                      <span
                        className="rounded-t"
                        style={{ height: `calc((100% - 1.25rem) * ${(count / highest).toFixed(3)})`, backgroundColor: color }}
                      />
                    </div>
                  );
                })}
              </div>
              <p className="mt-1 text-center text-xs text-muted">{month}</p>
            </li>
          );
        })}
      </ul>
    </ScrollToEnd>
  );
}
