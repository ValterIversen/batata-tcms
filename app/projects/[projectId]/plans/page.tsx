import { QueryToggle } from '@/components/client/query.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState, PageHeader } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { can } from '@/lib/domain/index.ts';
import { getProject, listTestPlans } from '@/lib/service/index.ts';
import { page, plural, t } from '@/lib/web/page.ts';
import { planUrl, projectUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const inactive = query.get('inactive') === '1';
  const plans = listTestPlans(app, user, project.id, !inactive);
  const create = can(access, 'plans.create') && (
    <Link href={projectUrl(project.id, 'plans/new')} className="btn-primary btn-sm">
      <IconPlus />
      {t('plans.new')}
    </Link>
  );
  return (
    <AppLayout title={t('plans.title')}>
      <PageHeader>
        <div className="flex items-center gap-3">
          <QueryToggle name="inactive" checked={inactive} label={t('plans.show_inactive')} />
          {plans.length > 0 && create}
        </div>
      </PageHeader>
      {plans.length === 0 ? (
        <EmptyState title={t('plans.empty')} text={t('plans.empty_hint')}>{create && <div className="mt-3">{create}</div>}</EmptyState>
      ) : (
        <div className="card overflow-hidden">
          <table className="w-full">
            <tbody className="divide-line divide-y">
              {plans.map((plan) => (
                <tr key={plan.id} className="hover:bg-surface-2">
                  <td className="table-cell">
                    <Link href={planUrl(project.id, plan.id)} className="font-medium hover:underline">{plan.name}</Link>
                    {plan.description && <p className="mt-0.5 line-clamp-1 text-sm text-muted">{plan.description}</p>}
                  </td>
                  <td className="table-cell w-32 text-sm text-muted">{plural('count.cases', plan.itemCount)}</td>
                  <td className="table-cell w-24 text-right">
                    {!plan.active && <span className="badge bg-surface-3 text-muted">{t('common.inactive')}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </AppLayout>
  );
});
