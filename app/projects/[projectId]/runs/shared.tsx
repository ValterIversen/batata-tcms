import { createRun, updateRun } from '@/app/projects/[projectId]/runs/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { VersionInput } from '@/components/ui.tsx';
import { isOpen, type Execution, type ResultStatus, type Run } from '@/lib/domain/index.ts';
import { caseAssignees, listVersions } from '@/lib/service/index.ts';
import { current, t } from '@/lib/web/page.ts';
import { executionUrl, projectUrl, runUrl } from '@/lib/web/urls.ts';

export const RunBadges = ({ run: { environment, build, archived } }: { run: Run }) => (
  <div className="flex flex-wrap items-center gap-1.5 text-muted">
    {environment && <span className="badge bg-surface-3">{environment}</span>}
    {build && <span className="badge bg-surface-3 font-mono">{build}</span>}
    {archived && <span className="badge bg-surface-3">{t('projects.archived')}</span>}
  </div>
);

export const ExecutionBadge = ({ execution }: { execution: Execution }) => (isOpen(execution)
  ? <span className="badge bg-brand/15 text-brand-text">{t('exec.open')}</span>
  : <span className="badge bg-surface-3 text-muted">{t('exec.closed')}</span>);

// RunForm serve para criar e editar a run.
export function RunForm({ projectId, run }: { projectId: number; run?: Run }) {
  const { app, user } = current();
  const people = caseAssignees(app, user, projectId);
  const assigned = run?.assignees.map(({ id }) => id) ?? [];
  const optional = <span className="font-normal text-muted">({t('common.optional')})</span>;
  return (
    <AppLayout title={run ? t('runs.edit') : t('runs.new')}>
      <div className="max-w-lg">
        <Form action={run ? updateRun.bind(null, projectId, run.id) : createRun.bind(null, projectId)} className="card p-6">
          <div className="space-y-4">
            <div>
              <label className="label" htmlFor="name">{t('runs.name')}</label>
              <input id="name" name="name" type="text" className="input" defaultValue={run?.name} placeholder="Regressivo v3.2" required autoFocus />
              <FieldError field="name" />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="environment">{t('runs.environment')}</label>
                <input
                  id="environment" name="environment" type="text" className="input" defaultValue={run?.environment} placeholder="Staging"
                />
              </div>
              <div>
                <label className="label" htmlFor="build">{t('runs.build')}</label>
                <VersionInput id="build" value={run?.build} versions={listVersions(app, user, projectId)} />
              </div>
            </div>
            <div>
              <label className="label" htmlFor="description">{t('common.description')} {optional}</label>
              <textarea id="description" name="description" rows={3} className="input" defaultValue={run?.description} />
            </div>
            {people.length > 0 && (
              <fieldset>
                <legend className="label">{t('runs.assignees')} {optional}</legend>
                <div className="flex flex-wrap gap-x-4 gap-y-2">
                  {people.map((person) => (
                    <label key={person.id} className="flex cursor-pointer items-center gap-2 text-sm">
                      <input
                        type="checkbox" name="assignee_ids" value={person.id} className="rounded border-line"
                        defaultChecked={assigned.includes(person.id)}
                      />
                      {person.name}
                    </label>
                  ))}
                </div>
                <p className="hint">{t('runs.assignees_hint')}</p>
                <FieldError field="assignees" />
              </fieldset>
            )}
          </div>
          <div className="mt-6 flex gap-2">
            <button type="submit" className="btn-primary">{t('common.save')}</button>
            <Link href={run ? runUrl(projectId, run.id) : projectUrl(projectId, 'runs')} className="btn-secondary">{t('common.cancel')}</Link>
          </div>
        </Form>
      </div>
    </AppLayout>
  );
}

const resultColor: Record<ResultStatus, string> = {
  passed: 'bg-passed/15 text-passed-text', failed: 'bg-danger/10 text-danger', blocked: 'bg-blocked/15 text-blocked-text',
  skipped: 'bg-surface-3 text-muted', not_run: 'bg-surface-3 text-muted',
};

export const ResultBadge = ({ status }: { status: ResultStatus }) => (
  <span className={`badge whitespace-nowrap ${resultColor[status]}`}>{t(`result.${status}`)}</span>
);

// ExecutionTrail são os links de volta para a run e a execução.
export const ExecutionTrail = ({ projectId, run, execution, title }: { projectId: number; run: Run; execution: Execution; title?: string }) => {
  const number = t('runs.execution_number', execution.number);
  return (
    <div className="flex items-center gap-2 text-sm text-muted">
      {!title && (
        <>
          <Link href={projectUrl(projectId, 'runs')} className="hover:text-body">{t('runs.title')}</Link>
          <span>/</span>
        </>
      )}
      <Link href={runUrl(projectId, run.id)} className="hover:text-body">{run.name}</Link>
      <span>/</span>
      {title ? (
        <>
          <Link href={executionUrl(projectId, run.id, execution.id)} className="hover:text-body">{number}</Link>
          <span>/</span>
          <span className="text-body">{title}</span>
        </>
      ) : <span className="text-body">{number}</span>}
    </div>
  );
};
