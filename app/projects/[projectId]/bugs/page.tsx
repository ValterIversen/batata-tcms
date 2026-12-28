import { BugStatusBadge, SeverityBadge } from '@/components/badges.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState, PageHeader } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { PagerNav } from '@/components/pager.tsx';
import { TagBadges, tagOptions } from '@/components/ui.tsx';
import { bugKey, bugStatuses, can, severities, validBugStatus, validSeverity, type BugFilter } from '@/lib/domain/index.ts';
import { bugAssignees, bugFilterOptions, countBugs, getProject, listBugs } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { paginate } from '@/lib/web/pager.ts';
import { bugUrl, projectUrl, withQuery } from '@/lib/web/urls.ts';

// O bastante para rolar sem paginar à toa, como na lista de casos.
const bugsPerPage = 100;

const filterFrom = (query: URLSearchParams): BugFilter => {
  const [status, severity] = [query.get('status') ?? '', query.get('severity') ?? ''];
  return {
    status: validBugStatus(status) ? status : '',
    severity: validSeverity(severity) ? severity : '',
    assigneeId: Number(query.get('assignee')) || 0,
    executionId: Number(query.get('execution')) || 0,
    query: query.get('q')?.trim(),
    tag: query.get('tag')?.trim(),
    version: query.get('version')?.trim(),
  };
};

export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const filter = filterFrom(query);
  const pager = paginate(projectUrl(project.id, 'bugs'), query, countBugs(app, user, project.id, filter), bugsPerPage);
  const bugs = listBugs(app, user, project.id, { ...filter, ...pager.range });
  const people = bugAssignees(app, user, project.id);
  const { tags, versions, retest } = bugFilterOptions(app, user, project.id);
  return (
    <AppLayout title={t('bugs.title')}>
      <PageHeader>
        <div className="flex flex-wrap gap-2">
          {retest > 0 && (
            <Link href={withQuery(projectUrl(project.id, 'bugs'), { status: 'resolved' })} className="btn-secondary btn-sm">
              {t('bugs.to_retest')}
              <span className="badge bg-accent/15 text-accent-text">{retest}</span>
            </Link>
          )}
          {can(access, 'bugs.create') && (
            <Link href={projectUrl(project.id, 'bugs/new')} className="btn-primary btn-sm">
              <IconPlus />
              {t('bugs.new')}
            </Link>
          )}
        </div>
      </PageHeader>
      <form method="get" className="card mb-3 flex flex-wrap items-end gap-2 p-3">
        <div className="min-w-48 flex-1">
          <input type="search" name="q" className="input" placeholder={t('bugs.search')} defaultValue={filter.query} />
        </div>
        <select name="status" className="input w-auto" defaultValue={filter.status}>
          <option value="">{t('bugs.all_status')}</option>
          {bugStatuses.map((status) => (
            <option key={status} value={status}>{t(`bugstatus.${status}`)}</option>
          ))}
        </select>
        <select name="severity" className="input w-auto" defaultValue={filter.severity}>
          <option value="">{t('bugs.all_severities')}</option>
          {severities.map((severity) => (
            <option key={severity} value={severity}>{t(`severity.${severity}`)}</option>
          ))}
        </select>
        {tags.length > 0 && (
          <select name="tag" className="input w-auto" aria-label={t('cases.tags')} defaultValue={filter.tag}>
            <option value="">{t('cases.all_tags')}</option>
            {tagOptions(tags, filter.tag)}
          </select>
        )}
        {versions.length > 0 && (
          <select name="version" className="input w-auto" aria-label={t('runs.build')} defaultValue={filter.version}>
            <option value="">{t('bugs.all_versions')}</option>
            {versions.map((version) => (
              <option key={version} value={version}>{version}</option>
            ))}
          </select>
        )}
        {people.length > 0 && (
          <select name="assignee" className="input w-auto" defaultValue={filter.assigneeId || ''}>
            <option value="">{t('bugs.all_assignees')}</option>
            {people.map((person) => (
              <option key={person.id} value={person.id}>{person.name}</option>
            ))}
          </select>
        )}
        <button type="submit" className="btn-secondary">{t('common.search')}</button>
        <Link href={projectUrl(project.id, 'bugs')} className="btn-secondary">{t('cases.clear_filters')}</Link>
      </form>
      {bugs.length === 0 ? (
        <EmptyState title={t('bugs.empty')} text={t('bugs.empty_hint')}>
          {can(access, 'bugs.create') && (
            <Link href={projectUrl(project.id, 'bugs/new')} className="btn-primary mt-3">
              <IconPlus />
              {t('bugs.new')}
            </Link>
          )}
        </EmptyState>
      ) : (
        <>
          <div className="card overflow-hidden">
            <table className="w-full">
              <tbody className="divide-line divide-y">
                {bugs.map((bug) => (
                  <tr key={bug.id} className="hover:bg-surface-2">
                    <td className="table-cell w-24 font-mono text-xs text-muted">{bugKey(project.key, bug.seq)}</td>
                    <td className="table-cell">
                      <Link href={bugUrl(project.id, bug.id)} className="font-medium hover:underline">{bug.title}</Link>
                      <div className="mt-1 flex flex-wrap items-center gap-1.5">
                        <SeverityBadge severity={bug.severity} />
                        <BugStatusBadge status={bug.status} />
                        {bug.assigneeName && <span className="badge bg-surface-3 text-muted">{bug.assigneeName}</span>}
                        {bug.foundVersion && <span className="badge bg-surface-3 font-mono text-muted">{bug.foundVersion}</span>}
                        <TagBadges tags={bug.tags} />
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <PagerNav pager={pager} />
        </>
      )}
    </AppLayout>
  );
});
