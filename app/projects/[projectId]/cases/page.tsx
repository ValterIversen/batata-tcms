import { bulk, dropCase, dropSuite } from '@/app/projects/[projectId]/cases/actions.tsx';
import { PriorityBadge, StatusBadge } from '@/components/badges.tsx';
import { DragAndDrop } from '@/components/client/dnd.tsx';
import { BulkBar, SelectBox, SelectionScope } from '@/components/client/selection.tsx';
import { SuitePanel, type SuiteItem, type SuiteLabels } from '@/components/client/suites.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { PagerNav } from '@/components/pager.tsx';
import { tagOptions } from '@/components/ui.tsx';
import {
  activeSuites, can, caseKey, caseStatuses, priorities, suiteAncestors,
  type CaseFilter, type CaseSummary, type Project, type SuiteNode,
} from '@/lib/domain/index.ts';
import { countCases, getProject, listCases, listCaseTags, listCaseTypes, suiteTree } from '@/lib/service/index.ts';
import { caseFilterFrom, hasFilters, newCaseUrl, suiteLabel } from '@/lib/web/casefilter.ts';
import { current, page, plural, t, type Page } from '@/lib/web/page.ts';
import { paginate, type Pager } from '@/lib/web/pager.ts';
import { caseUrl, projectUrl, withQuery } from '@/lib/web/urls.ts';

// O bastante para rolar sem paginar à toa.
const casesPerPage = 100;

// maxOpenSuites é até quantas suítes a árvore abre inteira. Acima disso, só o caminho até a
// escolhida.
const maxOpenSuites = 40;

// loadCases traz a página pedida. Na primeira, a lista vem antes: quando tudo cabe nela, o
// total é o tamanho dela, e a contagem, que percorre o projeto inteiro, fica de fora.
function loadCases({ app, user, query }: Page, projectId: number, filter: CaseFilter): { cases: CaseSummary[]; pager: Pager } {
  const url = projectUrl(projectId, 'cases');
  if (!(Number(query.get('page')) > 1)) {
    const cases = listCases(app, user, projectId, { ...filter, limit: casesPerPage });
    const total = cases.length < casesPerPage ? cases.length : countCases(app, user, projectId, filter);
    return { cases, pager: paginate(url, query, total, casesPerPage) };
  }
  const pager = paginate(url, query, countCases(app, user, projectId, filter), casesPerPage);
  return { cases: listCases(app, user, projectId, { ...filter, ...pager.range }), pager };
}

const suiteLabels = (): SuiteLabels => ({
  title: t('suites.title'), all: t('suites.all'), name: t('suites.name'), fresh: t('suites.new'), create: t('common.create'),
  empty: t('suites.empty_hint'), toggle: t('suites.toggle', '{suite}'), actions: t('common.actions'), rename: t('suites.rename'),
  save: t('common.save'), sub: t('suites.new_sub'), archive: t('common.archive'), restore: t('common.restore'), remove: t('common.delete'),
  confirmArchive: t('suites.confirm_archive'), confirmDelete: t('common.confirm_delete'),
});

// A tela principal: árvore de suítes, filtros e casos.
export default page((viewed) => {
  const { app, user, id, query } = viewed;
  const { project, access } = getProject(app, user, id('projectId'));
  const filter = caseFilterFrom((name) => query.get(name));
  const tree = suiteTree(app, user, project.id, filter.includeArchived);
  const { cases, pager } = loadCases(viewed, project.id, filter);
  const manages = can(access, 'cases.manage');

  const active = activeSuites(tree);
  const path = suiteAncestors(tree, filter.suiteId ?? 0);
  const item = ({ suite, children, caseCount }: SuiteNode): SuiteItem => ({
    id: suite.id, name: suite.name, count: caseCount,
    ...(suite.archived && { archived: true }),
    ...(children.length > 0 && {
      children: children.map(item), ...((active.length <= maxOpenSuites || path.has(suite.id)) && { open: true as const }),
    }),
  });
  return (
    <AppLayout title={t('cases.title')}>
      <DragAndDrop moves={{ case: dropCase.bind(null, project.id), suite: dropSuite.bind(null, project.id) }}>
        <div className="grid gap-4 lg:grid-cols-[18rem_1fr]">
          <SuitePanel
            projectId={project.id} suites={tree.map(item)} selected={filter.suiteId ?? 0} archived={Boolean(filter.includeArchived)}
            total={countCases(app, user, project.id, { includeArchived: filter.includeArchived })} manages={manages} labels={suiteLabels()}
          />
          <div className="min-w-0">
            <Filters projectId={project.id} filter={filter} />
            <div className="mb-3 flex items-center justify-between">
              <p className="text-sm text-muted">{plural('count.cases', pager.total)}</p>
              {manages && (
                <div className="flex gap-2">
                  <Link href={projectUrl(project.id, 'cases/import')} className="btn-secondary btn-sm">{t('import.button')}</Link>
                  <Link href={newCaseUrl(project.id, filter.suiteId)} className="btn-primary btn-sm">
                    <IconPlus />
                    {t('cases.new')}
                  </Link>
                </div>
              )}
            </div>
            {cases.length === 0 ? (
              <EmptyState title={t('cases.empty')} text={t('cases.empty_hint')}>
                {manages && (
                  <Link href={newCaseUrl(project.id, filter.suiteId)} className="btn-primary mt-3">
                    <IconPlus />
                    {t('cases.new')}
                  </Link>
                )}
              </EmptyState>
            ) : (
              <SelectionScope all={cases.map((summary) => summary.case.id)}>
                {manages && (
                  <BulkBar
                    action={bulk.bind(null, project.id)} suites={active.map((node) => ({ id: node.suite.id, label: suiteLabel(node) }))}
                    labels={{
                      all: t('cases.select_all'), selected: t('cases.selected'), target: t('cases.bulk_target'), move: t('cases.bulk_move'),
                      ready: t('cases.bulk_ready'), archive: t('common.archive'),
                    }}
                  />
                )}
                <div className="card overflow-hidden">
                  <table className="w-full">
                    <tbody className="divide-line divide-y">
                      {cases.map((summary) => <CaseRow key={summary.case.id} project={project} manages={manages} summary={summary} />)}
                    </tbody>
                  </table>
                </div>
              </SelectionScope>
            )}
            <PagerNav pager={pager} />
          </div>
        </div>
      </DragAndDrop>
    </AppLayout>
  );
});

function Filters({ projectId, filter }: { projectId: number; filter: CaseFilter }) {
  const { app, user } = current();
  const types = listCaseTypes(app);
  const tags = listCaseTags(app, user, projectId);
  return (
    <form method="get" className="card mb-3 flex flex-wrap items-end gap-2 p-3">
      {filter.suiteId !== 0 && <input type="hidden" name="suite" value={filter.suiteId} />}
      <div className="min-w-48 flex-1">
        <input
          type="search" name="q" className="input" placeholder={t('cases.search')} aria-label={t('cases.search')} defaultValue={filter.query}
        />
      </div>
      <select name="status" className="input w-auto" aria-label={t('bugs.status')} defaultValue={filter.status}>
        <option value="">{t('cases.all_status')}</option>
        {caseStatuses.map((status) => <option key={status} value={status}>{t(`status.${status}`)}</option>)}
      </select>
      <select name="priority" className="input w-auto" aria-label={t('cases.priority')} defaultValue={filter.priority}>
        <option value="">{t('cases.all_priorities')}</option>
        {priorities.map((priority) => <option key={priority} value={priority}>{t(`priority.${priority}`)}</option>)}
      </select>
      {types.length > 0 && (
        <select name="type" className="input w-auto" aria-label={t('cases.type')} defaultValue={filter.typeId || ''}>
          <option value="">{t('cases.all_types')}</option>
          {types.map((type) => <option key={type.id} value={type.id}>{type.name}</option>)}
        </select>
      )}
      {tags.length > 0 && (
        <select name="tag" className="input w-auto" aria-label={t('cases.tags')} defaultValue={filter.tag}>
          <option value="">{t('cases.all_tags')}</option>
          {tagOptions(tags, filter.tag)}
        </select>
      )}
      <label className="flex cursor-pointer items-center gap-2 text-sm text-muted">
        <input type="checkbox" name="archived" value="1" className="rounded border-line" defaultChecked={filter.includeArchived} />
        {t('cases.show_archived')}
      </label>
      <button type="submit" className="btn-secondary">{t('common.search')}</button>
      {hasFilters(filter) && (
        <Link href={withQuery(projectUrl(projectId, 'cases'), { suite: filter.suiteId })} className="btn-secondary">{t('cases.clear_filters')}</Link>
      )}
    </form>
  );
}

function CaseRow({ project, manages, summary: { case: testCase, version } }: { project: Project; manages: boolean; summary: CaseSummary }) {
  const key = caseKey(project.key, testCase.seq);
  const drag = manages && { draggable: true, 'data-drag-kind': 'case', 'data-drag-id': testCase.id };
  return (
    <tr className="hover:bg-surface-2" {...drag}>
      {manages && <td className="w-10 pl-4"><SelectBox id={testCase.id} label={t('cases.select_one', key)} /></td>}
      <td className="table-cell w-24 font-mono text-xs text-muted">{key}</td>
      <td className="table-cell">
        <Link href={caseUrl(project.id, testCase.id)} className="font-medium hover:underline">{version.title}</Link>
        <div className="mt-1 flex flex-wrap items-center gap-1.5">
          <StatusBadge status={version.status} />
          <PriorityBadge priority={version.priority} />
          {version.typeName && <span className="badge bg-surface-3 text-muted">{version.typeName}</span>}
          {version.automated && <span className="badge bg-surface-3 text-muted">{t('cases.automated')}</span>}
          {testCase.archived && <span className="badge bg-surface-3 text-muted">{t('projects.archived')}</span>}
        </div>
      </td>
      <td className="table-cell w-20 text-right text-xs text-muted">v{version.version}</td>
    </tr>
  );
}
