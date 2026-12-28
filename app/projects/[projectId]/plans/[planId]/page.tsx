import { notFound } from 'next/navigation';

import { addCase, addFiltered, deletePlan, removeCase, syncCase } from '@/app/projects/[projectId]/plans/actions.ts';
import { PriorityBadge } from '@/components/badges.tsx';
import { CasePicker } from '@/components/casepicker.tsx';
import { Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { can, canEditPlan, caseKey, isOutdated, type PlanItem, type Project, type TestPlan } from '@/lib/domain/index.ts';
import { getProject, getTestPlan, readyCasesForPlan } from '@/lib/service/index.ts';
import { page, plural, t } from '@/lib/web/page.ts';
import { caseVersionUrl, planUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id }) => {
  const { project } = getProject(app, user, id('projectId'));
  const { plan, items, access } = getTestPlan(app, user, id('planId'));
  // Impede abrir o plano de outro projeto pelo endereço.
  if (plan.projectId !== project.id) notFound();
  // Quem só cria planos edita os próprios.
  const edits = canEditPlan(access, plan, user.id);
  return (
    <AppLayout title={plan.name}>
      <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-semibold">{plan.name}</h2>
            {!plan.active && <span className="badge bg-surface-3 text-muted">{t('common.inactive')}</span>}
          </div>
          {plan.description && <p className="mt-1 max-w-2xl text-sm text-muted">{plan.description}</p>}
        </div>
        {edits && (
          <div className="flex gap-2">
            <Link href={planUrl(project.id, plan.id, 'edit')} className="btn-secondary btn-sm">{t('common.edit')}</Link>
            {can(access, 'project.manage') && (
              <Form action={deletePlan.bind(null, project.id, plan.id)} confirm={t('common.confirm_delete')}>
                <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
              </Form>
            )}
          </div>
        )}
      </div>
      <section className="card overflow-hidden">
        <div className="border-line flex items-center justify-between border-b px-4 py-3">
          <h3 className="text-sm font-semibold">{t('plans.cases')}</h3>
          <span className="text-sm text-muted">{plural('count.cases', items.length)}</span>
        </div>
        {items.length === 0 ? <p className="px-4 py-6 text-center text-sm text-muted">{t('plans.no_cases')}</p> : (
          <table className="w-full">
            <tbody className="divide-line divide-y">
              {items.map((item) => <ItemRow key={item.caseId} project={project} plan={plan} item={item} edits={edits} />)}
            </tbody>
          </table>
        )}
        {edits && (
          <div className="border-line space-y-4 border-t bg-surface-2 px-4 py-4">
            <CasePicker
              project={project} options={readyCasesForPlan(app, user, plan.id)} add={addCase.bind(null, project.id, plan.id)}
              addFiltered={addFiltered.bind(null, project.id, plan.id)}
            />
          </div>
        )}
      </section>
    </AppLayout>
  );
});

const ItemRow = ({ project, plan, item, edits }: { project: Project; plan: TestPlan; item: PlanItem; edits: boolean }) => (
  <tr className="hover:bg-surface-2">
    <td className="table-cell w-24 font-mono text-xs text-muted">{caseKey(project.key, item.seq)}</td>
    <td className="table-cell">
      <Link href={caseVersionUrl(project.id, item.caseId, item.versionId)} className="font-medium hover:underline">{item.title}</Link>
      <div className="mt-1 flex flex-wrap items-center gap-1.5">
        <span className="badge bg-surface-3 text-muted">{t('plans.pinned_version')} {item.version}</span>
        <PriorityBadge priority={item.priority} />
        {item.typeName && <span className="badge bg-surface-3 text-muted">{item.typeName}</span>}
        {isOutdated(item) && <span className="badge bg-danger/10 text-danger" title={t('plans.outdated_hint')}>{t('plans.outdated')}</span>}
        {item.archived && <span className="badge bg-surface-3 text-muted">{t('projects.archived')}</span>}
      </div>
    </td>
    <td className="table-cell w-64">
      {edits && (
        <div className="flex justify-end gap-2">
          {isOutdated(item) && (
            <Form action={syncCase.bind(null, project.id, plan.id, item.caseId)}>
              <button type="submit" className="btn-secondary btn-sm">{t('plans.sync')}</button>
            </Form>
          )}
          <Form action={removeCase.bind(null, project.id, plan.id, item.caseId)}>
            <button type="submit" className="btn-secondary btn-sm">{t('common.remove')}</button>
          </Form>
        </div>
      )}
    </td>
  </tr>
);
