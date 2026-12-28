import { RunBadges } from '@/app/projects/[projectId]/runs/shared.tsx';
import { QueryToggle } from '@/components/client/query.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState, PageHeader } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { can } from '@/lib/domain/index.ts';
import { getProject, listRuns } from '@/lib/service/index.ts';
import { page, plural, t } from '@/lib/web/page.ts';
import { projectUrl, runUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const archived = query.get('archived') === '1';
  const runs = listRuns(app, user, project.id, archived);
  const create = can(access, 'runs.execute') && (
    <Link href={projectUrl(project.id, 'runs/new')} className="btn-primary btn-sm">
      <IconPlus />
      {t('runs.new')}
    </Link>
  );
  return (
    <AppLayout title={t('runs.title')}>
      <PageHeader>
        <div className="flex items-center gap-3">
          <QueryToggle name="archived" checked={archived} label={t('runs.show_archived')} />
          {runs.length > 0 && create}
        </div>
      </PageHeader>
      {runs.length === 0 ? (
        <EmptyState title={t('runs.empty')} text={t('runs.empty_hint')}>{create && <div className="mt-3">{create}</div>}</EmptyState>
      ) : (
        <div className="card overflow-hidden">
          <table className="w-full">
            <tbody className="divide-line divide-y">
              {runs.map((run) => (
                <tr key={run.id} className="hover:bg-surface-2">
                  <td className="table-cell">
                    <Link href={runUrl(project.id, run.id)} className="font-medium hover:underline">{run.name}</Link>
                    <div className="mt-1 text-xs"><RunBadges run={run} /></div>
                  </td>
                  <td className="table-cell w-32 text-sm text-muted">{plural('count.cases', run.caseCount)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </AppLayout>
  );
});
