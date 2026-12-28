import type { ReactNode } from 'react';

import { loadReport } from '@/app/projects/[projectId]/reports/shared.ts';
import { BarChart, MonthlyChart, MonthlyLegend, PassRateChart, StatTile } from '@/components/charts.tsx';
import { PrintButton } from '@/components/client/execution.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import {
  bugStatuses, coverage, executedCount, passRate, pointPassRate, reportHistory, reportPeriods, severities,
  type BugStatus, type Progress, type ProjectReport, type Severity,
} from '@/lib/domain/index.ts';
import { cx } from '@/lib/web/cx.ts';
import { dateTime, longDate } from '@/lib/web/format.ts';
import { page, plural, t } from '@/lib/web/page.ts';
import { executionUrl, projectUrl, reportCsvUrl, withQuery } from '@/lib/web/urls.ts';

const severityColor: Record<Severity, string> = {
  critical: 'var(--chart-sev-critical)', high: 'var(--chart-sev-high)', medium: 'var(--chart-sev-medium)', low: 'var(--chart-sev-low)',
};

const statusColor: Record<BugStatus, string> = {
  open: 'var(--chart-failed)', in_progress: 'var(--chart-blocked)', resolved: 'var(--chart-passed)', closed: 'var(--chart-skipped)',
  not_a_bug: 'var(--chart-notrun)',
};

// rateLabel deixa um traço quando nada foi executado: 0% diria que tudo falhou.
const rateLabel = (progress: Progress): string => (executedCount(progress) === 0 ? '—' : `${passRate(progress)}%`);

// durationLabel arredonda o tempo de correção para horas ou dias.
function durationLabel(time: number): string {
  if (time === 0) return '—';
  const hours = Math.round(time / 3_600_000);
  if (hours < 1) return t('reports.under_an_hour');
  return hours < 48 ? t('reports.hours', hours) : t('reports.days', Math.trunc((hours + 12) / 24));
}

export default page((viewed) => {
  const report = loadReport(viewed);
  const { project, filter, bugs } = report;
  const coverageHint = [
    t('reports.coverage_hint', report.coveredCases, plural('count.cases', report.totalCases)),
    report.draftCases > 0 && t('reports.drafts', report.draftCases),
  ];
  const executionsHint = [
    plural('count.executions', report.executions.length), report.openExecutions > 0 && t('reports.open_executions', report.openExecutions),
  ];
  // No papel não há barra de filtros, então o recorte vai escrito.
  const cut = [
    t(`reports.period.${filter.period}`), filter.version && `${t('runs.build')} ${filter.version}`,
    filter.tag && `${t('reports.module')} ${filter.tag}`,
  ];
  const join = (parts: (string | false)[]) => parts.filter(Boolean).join(' · ');
  return (
    <AppLayout title={t('reports.project')}>
      <header className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">{t('reports.project')} · {project.name}</h2>
          <p className="mt-0.5 text-xs text-muted">{t('report.generated_at', dateTime(viewed.app.now()))}</p>
          <p className="mt-0.5 hidden text-xs text-muted print:block">{join(cut)}</p>
        </div>
        <div className="flex flex-wrap gap-2 print:hidden">
          <Link href={projectUrl(project.id, 'docs/rules')} className="btn-secondary btn-sm">{t('rules.title')}</Link>
          <a href={reportCsvUrl(project.id, filter)} className="btn-secondary btn-sm">{t('reports.export_csv')}</a>
          <PrintButton label={t('report.print')} />
        </div>
      </header>
      <Filters report={report} />
      <div className="mb-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatTile label={t('reports.coverage')} value={`${coverage(report)}%`} hint={join(coverageHint)} />
        <StatTile label={t('exec.pass_rate')} value={rateLabel(report.results)} hint={join(executionsHint)} />
        <StatTile label={t('reports.bugs_created')} value={bugs.total} hint={t('reports.open_now_hint', report.openBugs)} />
        <StatTile
          label={t('reports.fix_time')} value={durationLabel(report.fixTime)} hint={t('reports.fix_time_hint', report.fixedBugs, report.reopenedBugs)}
        />
      </div>
      <section className="card mb-4 break-inside-avoid p-5">
        <div className="mb-3 flex flex-wrap items-start justify-between gap-3">
          <ChartTitle title={t('reports.bugs_per_month')} hint={t('reports.bugs_per_month_hint')} />
          <MonthlyLegend />
        </div>
        <MonthlyChart points={report.bugsPerMonth} />
      </section>
      <section className="card mb-4 break-inside-avoid p-5">
        <div className="mb-3"><ChartTitle title={t('reports.pass_rate_evolution')} hint={t('reports.pass_rate_hint')} /></div>
        <PassRateChart points={reportHistory(report)} />
      </section>
      <div className="mb-4 grid gap-4 lg:grid-cols-2">
        <section className="card break-inside-avoid p-5">
          <div className="mb-3"><ChartTitle title={t('reports.bugs_by_severity')} hint={t('reports.created_in_period')} /></div>
          <BarChart
            bars={severities.toReversed().map((severity) => ({
              label: t(`severity.${severity}`), count: bugs.bySeverity[severity], color: severityColor[severity],
            }))}
          />
        </section>
        <section className="card break-inside-avoid p-5">
          <div className="mb-3"><ChartTitle title={t('reports.bugs_by_status')} hint={t('reports.created_in_period')} /></div>
          <BarChart
            bars={bugStatuses.map((status) => ({ label: t(`bugstatus.${status}`), count: bugs.byStatus[status], color: statusColor[status] }))}
          />
        </section>
      </div>
      <Modules report={report} />
      <Versions report={report} />
      <Assignees report={report} />
      {report.executions.length > 0 && <Executions report={report} />}
    </AppLayout>
  );
});

const ChartTitle = ({ title, hint }: { title: string; hint: string }) => (
  <div>
    <h3 className="text-sm font-semibold">{title}</h3>
    <p className="mt-0.5 text-xs text-muted">{hint}</p>
  </div>
);

const Filters = ({ report: { project, filter, versions, tags } }: { report: ProjectReport }) => (
  <form method="get" className="card mb-4 flex flex-wrap items-end gap-2 p-3 print:hidden">
    <select name="period" className="input w-auto" aria-label={t('reports.period')} defaultValue={filter.period}>
      {reportPeriods.map((period) => <option key={period} value={period}>{t(`reports.period.${period}`)}</option>)}
    </select>
    {versions.length > 0 && (
      <select name="version" className="input w-auto" aria-label={t('runs.build')} defaultValue={filter.version}>
        <option value="">{t('bugs.all_versions')}</option>
        {versions.map((version) => <option key={version} value={version}>{version}</option>)}
      </select>
    )}
    {tags.length > 0 && (
      <select name="tag" className="input w-auto" aria-label={t('cases.tags')} defaultValue={filter.tag}>
        <option value="">{t('cases.all_tags')}</option>
        {tags.map((tag) => <option key={tag} value={tag}>{tag}</option>)}
      </select>
    )}
    <button type="submit" className="btn-secondary">{t('reports.apply')}</button>
    <Link href={projectUrl(project.id, 'reports')} className="btn-secondary">{t('cases.clear_filters')}</Link>
  </form>
);

interface TableProps {
  title: string;
  hint: string;
  // empty explica como começar a usar, quando não há o que mostrar. Uma tabela só com a
  // linha "sem tag" ou "sem versão" também não diz nada.
  empty?: string;
  hasRows?: boolean;
  // head são os títulos das colunas. As primeiras, até texts, são de texto; as outras, de
  // número.
  head: string[];
  texts?: number;
  rows: ReactNode[][];
  // strong é a coluna em destaque.
  strong: number;
}

// Table é um cartão com título, explicação e tabela.
const Table = ({ title, hint, empty, hasRows = true, head, texts = 1, rows, strong }: TableProps) => (
  <section className="card mb-4 overflow-hidden">
    <div className="border-line border-b px-5 py-3"><ChartTitle title={title} hint={hasRows ? hint : empty ?? ''} /></div>
    {hasRows && (
      <div className="overflow-x-auto">
        <table className="w-full">
          <thead className="border-line border-b bg-surface-2">
            <tr>{head.map((name, i) => <th key={name} className={cx('table-header', i >= texts && 'text-right')}>{name}</th>)}</tr>
          </thead>
          <tbody className="divide-line divide-y">
            {rows.map((cells, row) => (
              <tr key={row} className="hover:bg-surface-2">
                {cells.map((cell, i) => (
                  <td
                    key={i}
                    className={cx(
                      'table-cell', i >= texts && 'text-right tabular-nums', i > 0 && i < texts && 'text-muted', i === strong && 'font-medium',
                      i === 0 && texts > 1 && 'min-w-48 print:min-w-0',
                    )}
                  >
                    {cell}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    )}
  </section>
);

// BugsLink leva aos bugs da linha. Sem valor, a linha reúne o que não foi preenchido.
const BugsLink = ({ projectId, filter, value, none, children }: {
  projectId: number; filter: string; value: string | number; none: string; children: ReactNode;
}) => (value
  ? <Link href={withQuery(projectUrl(projectId, 'bugs'), { [filter]: value })} className="hover:underline">{children}</Link>
  : <span className="text-muted">{none}</span>);

const Modules = ({ report: { project, byModule } }: { report: ProjectReport }) => (
  <Table
    title={t('reports.by_module')} hint={t('reports.by_module_hint')} empty={t('reports.by_module_empty')}
    hasRows={byModule.some(({ tag }) => tag)} strong={6}
    head={[
      t('reports.module'), t('reports.cases'), t('reports.covered'), t('exec.pass_rate'), t('reports.bugs_created'), t('reports.severe'),
      t('reports.open_now'),
    ]}
    rows={byModule.map(({ tag, cases, covered, results, bugs, severe, open }) => [
      <BugsLink key={tag} projectId={project.id} filter="tag" value={tag} none={t('reports.no_tag')}>{tag}</BugsLink>,
      cases, covered, rateLabel(results), bugs, severe, open,
    ])}
  />
);

const Versions = ({ report: { project, byVersion } }: { report: ProjectReport }) => (
  <Table
    title={t('reports.by_version')} hint={t('reports.by_version_hint')} empty={t('reports.by_version_empty')}
    hasRows={byVersion.some(({ version }) => version)} strong={-1}
    head={[t('runs.build'), t('reports.executions'), t('exec.pass_rate'), t('reports.found'), t('reports.fixed')]}
    rows={byVersion.map(({ version, executions, results, found, fixed }) => [
      <BugsLink key={version} projectId={project.id} filter="version" value={version} none={t('reports.no_version')}>{version}</BugsLink>,
      executions, rateLabel(results), found, fixed,
    ])}
  />
);

const Assignees = ({ report: { project, byAssignee } }: { report: ProjectReport }) => (
  <Table
    title={t('reports.by_assignee')} hint={t('reports.by_assignee_hint')} empty={t('reports.by_assignee_empty')}
    hasRows={byAssignee.some(({ userId }) => userId)} strong={1}
    head={[t('bugs.assignee'), t('reports.open_now'), t('reports.fixed'), t('reports.reopened'), t('reports.fix_time')]}
    rows={byAssignee.map(({ userId, name, open, fixed, reopened, fixTime }) => [
      <BugsLink key={userId} projectId={project.id} filter="assignee" value={userId} none={t('reports.no_assignee')}>{name}</BugsLink>,
      open, fixed, reopened, durationLabel(fixTime),
    ])}
  />
);

// Executions acompanha o gráfico: quem não distingue as cores, ou lê no papel, encontra os
// mesmos números aqui. As mais recentes vêm primeiro.
function Executions({ report }: { report: ProjectReport }) {
  const points = reportHistory(report);
  return (
    <Table
      title={t('reports.execution_list')} hint={t('reports.execution_list_hint', points.length, report.executions.length)} texts={3} strong={7}
      head={[
        t('runs.title'), t('runs.build'), t('reports.date'), t('result.passed'), t('result.failed'), t('result.blocked'), t('result.skipped'),
        t('exec.pass_rate'),
      ]}
      rows={points.toReversed().map((point) => [
        <Link key={point.executionId} href={executionUrl(report.project.id, point.runId, point.executionId)} className="hover:underline">
          {point.runName} · {t('runs.execution_number', point.number)}
        </Link>,
        point.build, longDate(point.date), point.progress.passed, point.progress.failed, point.progress.blocked, point.progress.skipped,
        `${pointPassRate(point)}%`,
      ])}
    />
  );
}
