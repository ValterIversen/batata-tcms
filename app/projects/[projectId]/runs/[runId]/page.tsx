import { notFound } from 'next/navigation';

import {
  addCase, addFiltered, addPlan, archiveRun, deleteRun, removeCase, restoreRun, startExecution,
} from '@/app/projects/[projectId]/runs/actions.ts';
import { ExecutionBadge, RunBadges } from '@/app/projects/[projectId]/runs/shared.tsx';
import { PriorityBadge, ProgressBar } from '@/components/badges.tsx';
import { CasePicker } from '@/components/casepicker.tsx';
import { Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { VersionInput } from '@/components/ui.tsx';
import {
  can, caseKey, executedCount, passRate,
  type Execution, type Project, type Run, type RunCase,
} from '@/lib/domain/index.ts';
import { getProject, getRun, listTestPlans, listVersions, readyCasesForRun } from '@/lib/service/index.ts';
import { current, page, plural, t } from '@/lib/web/page.ts';
import { caseVersionUrl, executionUrl, runUrl } from '@/lib/web/urls.ts';

// O conjunto de casos e as execuções da run.
export default page(({ app, user, id }) => {
  const { project } = getProject(app, user, id('projectId'));
  const { run, cases, executions, access } = getRun(app, user, id('runId'));
  if (run.projectId !== project.id) notFound();
  const executes = can(access, 'runs.execute');
  return (
    <AppLayout title={run.name}>
      <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold">{run.name}</h2>
          <div className="mt-1.5 text-xs"><RunBadges run={run} /></div>
          {run.description && <p className="mt-2 max-w-2xl text-sm text-muted">{run.description}</p>}
          {run.assignees.length > 0 && (
            <p className="mt-2 text-xs text-muted">{t('runs.assignees')}: {run.assignees.map(({ name }) => name).join(', ')}</p>
          )}
        </div>
        {executes && (
          <div className="flex flex-wrap gap-2">
            <Form action={startExecution.bind(null, project.id, run.id)} className="flex items-center gap-2">
              <label className="text-xs text-muted" htmlFor="build">{t('runs.build')}</label>
              {/* A versão da última execução é o melhor palpite para a próxima. */}
              <VersionInput
                id="build" value={executions.at(0)?.build ?? run.build} versions={listVersions(app, user, project.id)}
                className="input w-28 py-1 text-sm"
              />
              <button type="submit" className="btn-primary btn-sm" disabled={run.caseCount === 0}>{t('runs.start_execution')}</button>
            </Form>
            <Link href={runUrl(project.id, run.id, 'edit')} className="btn-secondary btn-sm">{t('common.edit')}</Link>
            {run.archived ? (
              <>
                <Form action={restoreRun.bind(null, project.id, run.id)}>
                  <button type="submit" className="btn-secondary btn-sm">{t('common.restore')}</button>
                </Form>
                {can(access, 'project.manage') && (
                  <Form action={deleteRun.bind(null, project.id, run.id)} confirm={t('common.confirm_delete')}>
                    <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
                  </Form>
                )}
              </>
            ) : (
              <Form action={archiveRun.bind(null, project.id, run.id)}>
                <button type="submit" className="btn-secondary btn-sm">{t('common.archive')}</button>
              </Form>
            )}
          </div>
        )}
      </div>
      <div className="grid gap-4 lg:grid-cols-[1fr_20rem]">
        <section className="card overflow-hidden">
          <div className="border-line flex items-center justify-between border-b px-4 py-3">
            <h3 className="text-sm font-semibold">{t('runs.cases')}</h3>
            <span className="text-sm text-muted">{plural('count.cases', cases.length)}</span>
          </div>
          {cases.length === 0 ? <p className="px-4 py-6 text-center text-sm text-muted">{t('runs.no_cases')}</p> : (
            <table className="w-full">
              <tbody className="divide-line divide-y">
                {cases.map((item) => <CaseRow key={item.caseId} project={project} run={run} item={item} executes={executes} />)}
              </tbody>
            </table>
          )}
          {executes && <div className="border-line space-y-4 border-t bg-surface-2 px-4 py-4"><AddCases project={project} run={run} /></div>}
        </section>
        <Executions projectId={project.id} executions={executions} />
      </div>
    </AppLayout>
  );
});

const CaseRow = ({ project, run, item, executes }: { project: Project; run: Run; item: RunCase; executes: boolean }) => (
  <tr className="hover:bg-surface-2">
    <td className="table-cell w-24 font-mono text-xs text-muted">{caseKey(project.key, item.seq)}</td>
    <td className="table-cell">
      <Link href={caseVersionUrl(project.id, item.caseId, item.versionId)} className="hover:underline">{item.title}</Link>
      <div className="mt-1 flex flex-wrap items-center gap-1.5">
        <span className="badge bg-surface-3 text-muted">{t('plans.pinned_version')} {item.version}</span>
        <PriorityBadge priority={item.priority} />
      </div>
    </td>
    <td className="table-cell w-24 text-right">
      {executes && (
        <Form action={removeCase.bind(null, project.id, run.id, item.caseId)}>
          <button type="submit" className="btn-secondary btn-sm">{t('common.remove')}</button>
        </Form>
      )}
    </td>
  </tr>
);

function AddCases({ project, run }: { project: Project; run: Run }) {
  const { app, user } = current();
  const plans = listTestPlans(app, user, project.id, true);
  return (
    <>
      {plans.length > 0 && (
        <Form id="add-plan" action={addPlan.bind(null, project.id, run.id)} className="flex items-end gap-2">
          <div className="min-w-32 flex-1">
            <label className="label text-xs" htmlFor="plan_id">{t('runs.add_plan')}</label>
            <select id="plan_id" name="plan_id" className="input" required>
              <option value="">{t('runs.select_plan')}</option>
              {plans.map((plan) => <option key={plan.id} value={plan.id}>{plan.name}</option>)}
            </select>
          </div>
          <button type="submit" className="btn-secondary">{t('common.add')}</button>
        </Form>
      )}
      <CasePicker
        project={project} options={readyCasesForRun(app, user, run.id)} add={addCase.bind(null, project.id, run.id)}
        addFiltered={addFiltered.bind(null, project.id, run.id)}
      />
    </>
  );
}

const Executions = ({ projectId, executions }: { projectId: number; executions: Execution[] }) => (
  <section className="card h-fit overflow-hidden">
    <h3 className="border-line border-b px-4 py-3 text-sm font-semibold">{t('runs.executions')}</h3>
    {executions.length === 0 ? <p className="px-4 py-6 text-center text-sm text-muted">{t('runs.no_executions')}</p> : (
      <ul className="divide-line divide-y">
        {executions.map((execution) => (
          <li key={execution.id}>
            <Link href={executionUrl(projectId, execution.runId, execution.id)} className="block px-4 py-3 hover:bg-surface-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium">
                  {t('runs.execution_number', execution.number)}{' '}
                  {execution.build && <span className="badge ml-1 bg-surface-3 font-mono font-normal text-muted">{execution.build}</span>}
                </span>
                <ExecutionBadge execution={execution} />
              </div>
              <ProgressBar progress={execution.progress} />
              <p className="mt-1.5 text-xs text-muted">
                {executedCount(execution.progress)}/{execution.progress.total} · {t('exec.pass_rate')} {passRate(execution.progress)}%
              </p>
            </Link>
          </li>
        ))}
      </ul>
    )}
  </section>
);
