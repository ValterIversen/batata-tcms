import { deleteTag } from '@/app/projects/[projectId]/tags/actions.ts';
import { Form } from '@/components/client/form.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink } from '@/components/ui.tsx';
import { can } from '@/lib/domain/index.ts';
import { getProject, tagUsage } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { projectUrl, withQuery } from '@/lib/web/urls.ts';

// O registro de tags do projeto, com onde cada uma é usada.
export default page(({ app, user, id }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const tags = tagUsage(app, user, project.id);
  return (
    <AppLayout title={t('tags.title')}>
      <div className="max-w-3xl space-y-4">
        <BackLink href={projectUrl(project.id)} label={t('nav.project_settings')} />
        <p className="text-sm text-muted">{t('tags.intro')}</p>
        {tags.length === 0 ? <EmptyState title={t('tags.empty')} text={t('tags.empty_hint')} /> : (
          <div className="card overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="text-left text-xs text-muted">
                  <th className="table-cell font-medium">{t('tags.one')}</th>
                  <th className="table-cell text-right font-medium">{t('cases.title')}</th>
                  <th className="table-cell text-right font-medium">{t('bugs.title')}</th>
                  <th className="table-cell text-right font-medium">{t('docs.title')}</th>
                  <th className="table-cell" />
                </tr>
              </thead>
              <tbody className="divide-line divide-y">
                {tags.map((tag) => (
                  <tr key={tag.name} className="hover:bg-surface-2">
                    <td className="table-cell"><span className="badge bg-brand/10 text-brand-text whitespace-nowrap">{tag.name}</span></td>
                    {(['cases', 'bugs', 'docs'] as const).map((section) => (
                      <td key={section} className="table-cell text-right tabular-nums">
                        {tag[section] === 0 ? <span className="text-muted">0</span> : (
                          <Link href={withQuery(projectUrl(project.id, section), { tag: tag.name })} className="hover:underline">{tag[section]}</Link>
                        )}
                      </td>
                    ))}
                    <td className="table-cell text-right">
                      {!tag.inUse && can(access, 'cases.manage') && (
                        <Form action={deleteTag.bind(null, project.id, tag.name)}>
                          <button type="submit" className="btn-secondary btn-sm" aria-label={`${t('common.remove')}: ${tag.name}`}>
                            {t('common.remove')}
                          </button>
                        </Form>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </AppLayout>
  );
});
