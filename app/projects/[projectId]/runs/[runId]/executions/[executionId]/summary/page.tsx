import { loadReport } from '@/app/projects/[projectId]/runs/[runId]/executions/[executionId]/shared.ts';
import { ExecutionTrail, ResultBadge } from '@/app/projects/[projectId]/runs/shared.tsx';
import { BugStatusBadge, SeverityBadge } from '@/components/badges.tsx';
import { StatTile, StatusBar } from '@/components/charts.tsx';
import { PrintButton } from '@/components/client/execution.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { bugKey, caseKey, executedCount, isPending, passRate, type FailureWithBugs, type Project } from '@/lib/domain/index.ts';
import { dateTime } from '@/lib/web/format.ts';
import { page, t } from '@/lib/web/page.ts';
import { bugUrl, executionUrl } from '@/lib/web/urls.ts';

// O relatório de uma execução: o resumo e as falhas com os bugs ligados a elas.
export default page((viewed) => {
  const { project, run, execution, results, failures, bugs } = loadReport(viewed);
  const { progress } = execution;
  const url = executionUrl(project.id, run.id, execution.id);
  const about = [project.name, run.environment, execution.build, t('report.generated_at', dateTime(viewed.app.now()))];
  return (
    <AppLayout title={t('reports.execution')}>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2 print:hidden">
        <ExecutionTrail projectId={project.id} run={run} execution={execution} title={t('reports.title')} />
        <div className="flex gap-2">
          <Link href={`${url}/report`} className="btn-secondary btn-sm">{t('report.open_report')}</Link>
          <a href={`${url}/summary/export.csv`} className="btn-secondary btn-sm">{t('reports.export_csv')}</a>
          <PrintButton label={t('report.print')} />
        </div>
      </div>
      <header className="mb-5">
        <h2 className="text-lg font-semibold">{run.name} · {t('runs.execution_number', execution.number)}</h2>
        <p className="mt-0.5 text-xs text-muted">{about.filter(Boolean).join(' · ')}</p>
      </header>
      <div className="mb-5 grid gap-3 sm:grid-cols-3">
        <StatTile
          label={t('exec.pass_rate')} value={`${passRate(progress)}%`}
          hint={`${progress.passed}/${executedCount(progress)} ${t('result.passed')}`}
        />
        <StatTile
          label={t('reports.results')} value={progress.total}
          hint={`${executedCount(progress)} ${t('reports.executed')} · ${progress.notRun} ${t('result.not_run')}`}
        />
        <StatTile
          label={t('bugs.title')} value={bugs.length} hint={`${bugs.filter((bug) => isPending(bug.status)).length} ${t('report.pending')}`}
        />
      </div>
      <section className="card mb-4 p-5">
        <h3 className="mb-3 text-sm font-semibold">{t('exec.progress')}</h3>
        <StatusBar progress={progress} />
      </section>
      <section className="card mb-4 overflow-hidden">
        <h3 className="border-line border-b px-5 py-3 text-sm font-semibold">{t('reports.failures')}</h3>
        {failures.length === 0 ? <p className="px-5 py-6 text-center text-sm text-muted">{t('reports.no_failures')}</p> : (
          <div className="divide-line divide-y">
            {failures.map((failure) => <Failure key={failure.result.id} project={project} failure={failure} />)}
          </div>
        )}
      </section>
      <section className="card overflow-hidden">
        <h3 className="border-line border-b px-5 py-3 text-sm font-semibold">{t('reports.results')}</h3>
        <table className="w-full">
          <thead className="border-line border-b bg-surface-2">
            <tr>
              <th className="table-header w-24">ID</th>
              <th className="table-header">{t('common.name')}</th>
              <th className="table-header w-32">{t('common.status')}</th>
              <th className="table-header w-40">{t('exec.executed_by')}</th>
            </tr>
          </thead>
          <tbody className="divide-line divide-y">
            {results.map((result) => (
              <tr key={result.id} className="hover:bg-surface-2">
                <td className="table-cell font-mono text-xs text-muted">{caseKey(project.key, result.seq)}</td>
                <td className="table-cell">{result.title}</td>
                <td className="table-cell"><ResultBadge status={result.status} /></td>
                <td className="table-cell text-sm text-muted">{result.executedByName || '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </AppLayout>
  );
});

const Failure = ({ project, failure: { result, bugs } }: { project: Project; failure: FailureWithBugs }) => (
  <div className="break-inside-avoid px-5 py-4">
    <div className="flex flex-wrap items-center gap-2">
      <span className="font-mono text-xs text-muted">{caseKey(project.key, result.seq)}</span>
      <ResultBadge status={result.status} />
      {result.executedByName && <span className="text-xs text-muted">{result.executedByName}</span>}
    </div>
    <p className="mt-1.5 font-medium">{result.title}</p>
    {result.comment && <p className="mt-1 whitespace-pre-wrap text-sm text-muted">{result.comment}</p>}
    <div className="mt-2">
      <p className="text-xs font-semibold uppercase tracking-wide text-muted">{t('reports.linked_bugs')}</p>
      {bugs.length === 0 ? <p className="mt-1 text-xs text-muted">{t('reports.no_linked_bugs')}</p> : (
        <ul className="mt-1.5 space-y-1">
          {bugs.map((bug) => (
            <li key={bug.id} className="flex flex-wrap items-center gap-2 text-sm">
              <Link href={bugUrl(project.id, bug.id)} className="font-mono text-xs hover:underline">{bugKey(project.key, bug.seq)}</Link>
              <span>{bug.title}</span>
              <SeverityBadge severity={bug.severity} />
              <BugStatusBadge status={bug.status} />
            </li>
          ))}
        </ul>
      )}
    </div>
  </div>
);
