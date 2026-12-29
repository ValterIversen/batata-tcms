import { notFound } from 'next/navigation';

import { assignResult, attachToResult, closeExecution, recordResult } from '@/app/projects/[projectId]/runs/actions.ts';
import { ExecutionBadge, ExecutionTrail, ResultBadge } from '@/app/projects/[projectId]/runs/shared.tsx';
import { PriorityBadge, SeverityBadge } from '@/components/badges.tsx';
import { StatusBar } from '@/components/charts.tsx';
import { Shortcuts } from '@/components/client/execution.tsx';
import { Form } from '@/components/client/form.tsx';
import { DocsFor } from '@/components/docs/parts.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { AttachForm, AttachmentList, CaseAccounts, ViaBadge } from '@/components/ui.tsx';
import {
  bugKey, can, caseKey, executedCount, isOpen, lastReview, nextPendingCase, passRate, resultStatuses,
  type Bug, type CaseVersion, type Execution, type Project, type Result, type ResultStatus, type Run,
} from '@/lib/domain/index.ts';
import { caseAssignees, docsForTags, getExecution, getProject, getResultForCase, listBugs } from '@/lib/service/index.ts';
import { withCurrent } from '@/lib/web/assignees.ts';
import { cx } from '@/lib/web/cx.ts';
import { current, page, t } from '@/lib/web/page.ts';
import { bugUrl, executionCaseUrl, executionUrl, newBugFromResultUrl } from '@/lib/web/urls.ts';

interface Props {
  project: Project;
  execution: Execution;
  // records diz se a pessoa pode marcar resultados nesta execução.
  records: boolean;
  result: Result;
  version: CaseVersion;
}

const dotColor: Record<ResultStatus, string> = {
  passed: 'bg-passed', failed: 'bg-danger', blocked: 'bg-blocked', skipped: 'bg-muted', not_run: 'bg-surface-3 border border-line',
};

const buttonColor: Record<string, string> = {
  passed: 'btn btn-primary', failed: 'btn border border-danger text-danger hover:bg-danger/10',
};

// A tela de execução: os casos à esquerda e o que está sendo testado à direita.
export default page(({ app, user, id, query }) => {
  const { project } = getProject(app, user, id('projectId'));
  const { execution, run, results, access } = getExecution(app, user, id('executionId'));
  if (run.projectId !== project.id || run.id !== id('runId')) notFound();
  // Sem caso no endereço, abre no primeiro pendente, para já começar.
  const caseId = Number(query.get('case')) || nextPendingCase(results, 0, user.id) || results.at(0)?.caseId;
  const opened = caseId ? getResultForCase(app, user, execution.id, caseId) : null;
  const executes = can(access, 'runs.execute');
  return (
    <AppLayout title={`${run.name} · ${t('runs.execution_number', execution.number)}`}>
      <Header projectId={project.id} run={run} execution={execution} executes={executes} />
      <div className="grid gap-4 lg:grid-cols-[20rem_1fr]">
        <aside className="h-fit min-w-0 space-y-4">
          <CaseList project={project} execution={execution} results={results} current={caseId} />
          <Bugs project={project} bugs={listBugs(app, user, project.id, { executionId: execution.id })} />
        </aside>
        <div className="min-w-0">
          {opened ? (
            <CasePanel
              project={project} {...opened} records={executes && isOpen(execution)}
              next={nextPendingCase(results, opened.result.caseId, user.id)} reports={can(access, 'bugs.create')}
            />
          ) : <EmptyState title={t('exec.select_case')} text={t('exec.shortcuts')} />}
        </div>
      </div>
    </AppLayout>
  );
});

function Header({ projectId, run, execution, executes }: { projectId: number; run: Run; execution: Execution; executes: boolean }) {
  const { progress } = execution;
  const url = executionUrl(projectId, run.id, execution.id);
  return (
    <div className="mb-4">
      <div className="mb-3"><ExecutionTrail projectId={projectId} run={run} execution={execution} /></div>
      <div className="card p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-48 flex-1">
            <div className="mb-2 flex items-center gap-2">
              <h2 className="font-semibold">{t('runs.execution_number', execution.number)}</h2>
              <ExecutionBadge execution={execution} />
              {execution.build && <span className="badge bg-surface-3 font-mono text-muted">{execution.build}</span>}
            </div>
            <StatusBar progress={progress} />
            <p className="mt-2 text-xs">
              <span className="text-muted">{t('exec.pass_rate')}:</span>{' '}
              <span className="font-medium tabular-nums">{passRate(progress)}%</span>{' '}
              <span className="text-muted">· {executedCount(progress)}/{progress.total} {t('reports.executed')}</span>
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Link href={`${url}/summary`} className="btn-secondary btn-sm">{t('reports.execution')}</Link>
            <Link href={`${url}/report`} className="btn-secondary btn-sm">{t('report.open_report')}</Link>
            {isOpen(execution) && executes && (
              <Form action={closeExecution.bind(null, projectId, run.id, execution.id)} confirm={`${t('exec.close')}?`}>
                <button type="submit" className="btn-secondary btn-sm">{t('exec.close')}</button>
              </Form>
            )}
          </div>
        </div>
        {!isOpen(execution) && <p className="mt-3 rounded-lg bg-surface-2 px-3 py-2 text-xs text-muted">{t('exec.read_only')}</p>}
      </div>
    </div>
  );
}

const CaseList = ({ project, execution, results, current: opened }: {
  project: Project; execution: Execution; results: Result[]; current?: number;
}) => (
  <div className="card overflow-hidden">
    <ul className="divide-line max-h-[36rem] divide-y overflow-y-auto">
      {results.map((result) => (
        <li key={result.caseId}>
          <Link
            href={executionCaseUrl(project.id, execution.runId, execution.id, result.caseId)}
            className={cx('flex items-start gap-2.5 px-3 py-2.5 text-sm hover:bg-surface-2', result.caseId === opened && 'bg-surface-3')}
          >
            <span className={`mt-1.5 size-2.5 shrink-0 rounded-full ${dotColor[result.status]}`} />
            <span className="min-w-0 flex-1">
              <span className="block truncate">{result.title}</span>
              <span className="mt-0.5 block font-mono text-xs text-muted">
                {caseKey(project.key, result.seq)}{' '}
                {result.assigneeName && <span className="font-sans">· {result.assigneeName}</span>}
              </span>
            </span>
          </Link>
        </li>
      ))}
    </ul>
  </div>
);

const Bugs = ({ project, bugs }: { project: Project; bugs: Bug[] }) => bugs.length > 0 && (
  <section className="card overflow-hidden">
    <h3 className="border-line flex items-center justify-between border-b px-3 py-2.5 text-sm font-semibold">
      {t('exec.bugs')}
      <span className="font-normal text-muted">{bugs.length}</span>
    </h3>
    <ul className="divide-line max-h-80 divide-y overflow-y-auto">
      {bugs.map((bug) => (
        <li key={bug.id}>
          <Link href={bugUrl(project.id, bug.id)} className="block px-3 py-2.5 text-sm hover:bg-surface-2">
            <span className="block truncate">{bug.title}</span>
            <span className="mt-1 flex items-center gap-1.5">
              <span className="font-mono text-xs text-muted">{bugKey(project.key, bug.seq)}</span>
              <SeverityBadge severity={bug.severity} />
            </span>
          </Link>
        </li>
      ))}
    </ul>
  </section>
);

function CasePanel({ next, reports, ...data }: Props & { next: number; reports: boolean }) {
  const { project, execution, records, result, version } = data;
  const ids = [project.id, execution.runId, execution.id, result.caseId] as const;
  return (
    <div className="space-y-4">
      {records && <Shortcuts />}
      <CaseHeader {...data} />
      {version.steps.length > 0 && <Steps {...data} />}
      {records ? (
        <Form id="result-form" action={recordResult.bind(null, ...ids)} className="card p-5">
          <label className="label" htmlFor="comment">{t('exec.comment')}</label>
          <textarea id="comment" name="comment" rows={3} className="input" defaultValue={result.comment} />
          <p className="hint">{t('exec.shortcuts')}</p>
        </Form>
      ) : result.comment && (
        <div className="card p-5">
          <h4 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('exec.comment')}</h4>
          <p className="mt-1 whitespace-pre-wrap text-sm">{result.comment}</p>
        </div>
      )}
      {(records || result.attachments.length > 0) && (
        <div className="card p-5">
          <h4 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('exec.attachments')}</h4>
          <AttachmentList attachments={result.attachments} canDelete={records} />
          {records && <AttachForm action={attachToResult.bind(null, ...ids)} />}
        </div>
      )}
      {/* Marcar o resultado é a ação principal, então fica sempre à vista no pé da tela. */}
      {records && (
        <div className="card sticky bottom-3 flex flex-wrap gap-2 p-3 shadow-lg">
          {resultStatuses.map((status) => (
            <button
              key={status} type="submit" form="result-form" name="status" value={status} id={`status-${status}`}
              className={buttonColor[status] ?? 'btn-secondary'}
            >
              {t(`result.${status}`)} <span className="font-mono text-xs opacity-70">{status[0].toUpperCase()}</span>
            </button>
          ))}
          {reports && (
            <Link href={newBugFromResultUrl(project.id, execution.id, result.caseId)} className="btn-secondary">{t('exec.create_bug')}</Link>
          )}
          {next > 0 && (
            <Link id="next-case" href={executionCaseUrl(project.id, execution.runId, execution.id, next)} className="btn-secondary ml-auto">
              {t('exec.next')} →
            </Link>
          )}
        </div>
      )}
    </div>
  );
}

function CaseHeader({ project, execution, records, result, version }: Props) {
  const { app, user } = current();
  return (
    <div className="card p-5">
      <div className="flex flex-wrap items-center gap-2">
        <span className="badge bg-surface-3 font-mono text-muted">{caseKey(project.key, result.seq)}</span>
        <ResultBadge status={result.status} />
        <PriorityBadge priority={result.priority} />
        <span className="badge bg-surface-3 text-muted">{t('plans.pinned_version')} {result.version}</span>
      </div>
      <h3 className="mt-2.5 text-lg font-semibold">{result.title}</h3>
      {version.description && <p className="mt-1 whitespace-pre-wrap text-sm text-muted">{version.description}</p>}
      <DocsFor projectId={project.id} related={docsForTags(app, user, project.id, version.tags)} since={lastReview(version)} />
      {result.executedByName && (
        <p className="mt-1 text-xs text-muted">{t('exec.executed_by')}: {result.executedByName} <ViaBadge via={result.via} /></p>
      )}
      {version.preconditions && (
        <div className="mt-4">
          <h4 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('cases.preconditions')}</h4>
          <p className="mt-1 whitespace-pre-wrap text-sm">{version.preconditions}</p>
        </div>
      )}
      {(version.testData || version.accounts.length > 0) && (
        <div className="mt-4 space-y-2">
          <h4 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('cases.test_data')}</h4>
          {version.testData && <p className="whitespace-pre-wrap text-sm">{version.testData}</p>}
          <CaseAccounts accounts={version.accounts} />
        </div>
      )}
      {records && (
        <Form action={assignResult.bind(null, project.id, execution.runId, execution.id, result.caseId)} className="mt-4 flex items-end gap-2">
          <div className="w-56">
            <label className="label text-xs" htmlFor="assignee_id">{t('exec.assignee')}</label>
            <select id="assignee_id" name="assignee_id" className="input py-1.5 text-sm" defaultValue={result.assigneeId ?? 0}>
              <option value="0">{t('exec.unassigned')}</option>
              {withCurrent(caseAssignees(app, user, project.id), result.assigneeId, result.assigneeName).map((person) => (
                <option key={person.id} value={person.id}>{person.name}</option>
              ))}
            </select>
          </div>
          <button type="submit" className="btn-secondary btn-sm">{t('common.save')}</button>
        </Form>
      )}
    </div>
  );
}

const Steps = ({ records, result, version }: Props) => (
  <div className="card overflow-hidden">
    <h4 className="border-line border-b px-5 py-3 text-sm font-semibold uppercase tracking-wide text-muted">{t('cases.steps')}</h4>
    <table className="w-full">
      <thead className="border-line border-b bg-surface-2">
        <tr>
          <th className="table-header w-10">#</th>
          <th className="table-header">{t('cases.step_action')}</th>
          <th className="table-header">{t('cases.step_expected')}</th>
          <th className="table-header w-36 whitespace-nowrap">{t('exec.step_result')}</th>
        </tr>
      </thead>
      <tbody className="divide-line divide-y">
        {version.steps.map((step, i) => {
          const status = result.steps.find(({ position }) => position === i)?.status ?? 'not_run';
          return (
            <tr key={i}>
              <td className="table-cell text-xs text-muted">{i + 1}</td>
              <td className="table-cell whitespace-pre-wrap">{step.action}</td>
              <td className="table-cell whitespace-pre-wrap text-muted">{step.expected}</td>
              <td className="table-cell">
                {records ? (
                  <select
                    name="step_status" className="input py-1 text-xs" form="result-form" aria-label={`${t('exec.step_result')} ${i + 1}`}
                    defaultValue={status}
                  >
                    {(['not_run', ...resultStatuses] as const).map((option) => (
                      <option key={option} value={option}>{t(`result.${option}`)}</option>
                    ))}
                  </select>
                ) : <ResultBadge status={status} />}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  </div>
);
