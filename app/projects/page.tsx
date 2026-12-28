import { QueryToggle } from '@/components/client/query.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState, PageHeader } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { ProfileBadge } from '@/components/ui.tsx';
import { listProjects } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { projectHome, projectUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, query, canCreateProjects }) => {
  const archived = query.get('archived') === '1';
  const projects = listProjects(app, user, archived);
  return (
    <AppLayout title={t('projects.title')}>
      <PageHeader title={t('projects.title')}>
        <div className="flex items-center gap-3">
          <QueryToggle name="archived" checked={archived} label={t('projects.show_archived')} />
          {canCreateProjects && (
            <Link href="/projects/new" className="btn-primary btn-sm">
              <IconPlus />
              {t('projects.new')}
            </Link>
          )}
        </div>
      </PageHeader>
      {projects.length === 0 ? (
        <EmptyState title={t('projects.empty')} text={t('projects.empty_hint')}>
          {canCreateProjects && (
            <Link href="/projects/new" className="btn-primary mt-3">
              <IconPlus />
              {t('projects.new')}
            </Link>
          )}
        </EmptyState>
      ) : (
        <div className="card overflow-hidden">
          <table className="w-full">
            <thead className="border-line border-b bg-surface-2">
              <tr>
                <th className="table-header">{t('projects.key')}</th>
                <th className="table-header">{t('common.name')}</th>
                <th className="table-header max-sm:hidden">{t('profiles.one')}</th>
                <th className="table-header" />
              </tr>
            </thead>
            <tbody className="divide-line divide-y">
              {projects.map((m) => (
                <tr key={m.project.id} className="hover:bg-surface-2">
                  <td className="table-cell font-mono text-xs text-muted">{m.project.key}</td>
                  <td className="table-cell">
                    <Link href={projectHome(m)} className="font-medium hover:underline">{m.project.name}</Link>
                    {m.project.archived && <span className="badge ml-2 bg-surface-3 text-muted">{t('projects.archived')}</span>}
                  </td>
                  <td className="table-cell hidden sm:table-cell"><ProfileBadge access={m.access} /></td>
                  <td className="table-cell text-right">
                    <Link href={projectUrl(m.project.id)} className="text-sm text-muted hover:text-body">
                      {t('nav.project_settings')}
                    </Link>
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
