import { DocsLayout } from '@/components/docs/layout.tsx';
import { DocAuthor, DocChangeItem, reviewedLabel } from '@/components/docs/parts.tsx';
import { EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink } from '@/components/ui.tsx';
import { docTemplates } from '@/lib/docs/index.ts';
import {
  flattenDocs, isPublished, isStale,
  type DocMatch, type DocNode, type DocPage, type DocVersion,
} from '@/lib/domain/index.ts';
import { docChanges, docProposals, docTree, searchDocs } from '@/lib/service/index.ts';
import { loadDocsFrame, newDocUrl, tagsOf, type DocsFrame } from '@/lib/web/docsframe.ts';
import { current, page, t } from '@/lib/web/page.ts';
import { docUrl, projectUrl } from '@/lib/web/urls.ts';

// recentChanges e recentDocs são quantas mudanças e páginas a entrada mostra.
const recentChanges = 4;
const recentDocs = 6;

// A entrada da documentação: a busca, o que espera uma pessoa e o que mudou por último.
export default page((viewed) => {
  const { app, user, query } = viewed;
  const frame = loadDocsFrame(viewed);
  const text = query.get('q')?.trim() ?? '';
  const tag = query.get('tag') ?? '';
  let content;
  if (query.has('archived')) content = <Archived projectId={frame.project.id} nodes={docTree(app, user, frame.project.id, true)} />;
  else if (frame.pages.length === 0) content = <Start projectId={frame.project.id} />;
  else {
    content = (
      <>
        <Search frame={frame} text={text} tag={tag} />
        {text || tag ? <Matches frame={frame} matches={searchDocs(app, user, frame.project.id, text, tag)} /> : <Overview frame={frame} />}
      </>
    );
  }
  return <DocsLayout title={t('docs.title')} frame={frame}>{content}</DocsLayout>;
});

// Start apresenta a documentação a quem ainda não tem nenhuma página.
const Start = ({ projectId }: { projectId: number }) => (
  <EmptyState title={t('docs.empty')} text={t('docs.empty_hint')}>
    <div className="mt-3 flex flex-wrap justify-center gap-2">
      {docTemplates.map((template) => (
        <Link key={template} href={newDocUrl(projectId, 0, template)} className="btn-primary">{t(`docs.template.${template}`)}</Link>
      ))}
      <Link href={newDocUrl(projectId)} className="btn-secondary">{t('docs.template.blank')}</Link>
    </div>
    <p className="mt-3 max-w-md text-xs text-muted">
      {t('docs.empty_agent')}{' '}
      <Link href={projectUrl(projectId, 'agent')} className="text-brand-text hover:underline">{t('agent.title')}</Link>.
    </p>
  </EmptyState>
);

function Search({ frame: { project, pages }, text, tag }: { frame: DocsFrame; text: string; tag: string }) {
  const tags = tagsOf(pages);
  const home = projectUrl(project.id, 'docs');
  const quiet = 'text-muted hover:text-body hover:underline';
  return (
    <form method="get" className="card mb-4 flex flex-wrap items-center gap-2 p-3" role="search">
      <div className="min-w-48 flex-1">
        <input type="search" name="q" className="input" placeholder={t('docs.search')} aria-label={t('docs.search')} defaultValue={text} />
      </div>
      {tags.length > 0 && (
        <select name="tag" className="input w-auto" aria-label={t('cases.tags')} defaultValue={tag}>
          <option value="">{t('cases.all_tags')}</option>
          {tags.map((name) => <option key={name} value={name}>{name}</option>)}
        </select>
      )}
      <button type="submit" className="btn-secondary">{t('common.search')}</button>
      {(text || tag) && <Link href={home} className="btn-secondary">{t('cases.clear_filters')}</Link>}
      <div className="flex w-full flex-wrap gap-x-4 gap-y-1 px-1 text-xs">
        <Link href={`${home}/rules`} className={quiet}>{t('rules.title')}</Link>
        <Link href={`${home}/changes`} className={quiet}>{t('docs.changes')}</Link>
        <a href={`${home}/export.zip`} className={quiet}>{t('docs.export')}</a>
        <Link href={`${home}?archived=1`} className={quiet}>{t('docs.show_archived')}</Link>
      </div>
    </form>
  );
}

function Matches({ frame: { project, paths }, matches }: { frame: DocsFrame; matches: DocMatch[] }) {
  if (matches.length === 0) return <EmptyState title={t('docs.no_results')} text={t('docs.no_results_hint')} />;
  return (
    <ul className="card divide-line divide-y">
      {matches.map(({ page, snippet }) => (
        <li key={page.id} className="px-5 py-3.5">
          <Link href={docUrl(project.id, page.id)} className="font-medium hover:underline">{page.title}</Link>
          {paths.get(page.id) !== page.title && <p className="text-xs text-muted">{paths.get(page.id)}</p>}
          {snippet && <p className="mt-1 text-sm text-muted">{snippet}</p>}
        </li>
      ))}
    </ul>
  );
}

function Overview({ frame }: { frame: DocsFrame }) {
  const { app, user } = current();
  const { project, pages } = frame;
  const proposals = docProposals(app, user, project.id);
  // As últimas mudanças no sistema são para quem volta de férias saber o que mudou.
  const changes = docChanges(app, user, project.id).slice(0, recentChanges);
  const stale = pages.filter((page) => isStale(page, app.now())).sort((a, b) => Number(a.reviewedAt) - Number(b.reviewedAt));
  const recent = pages.filter(isPublished).sort((a, b) => Number(b.updatedAt) - Number(a.updatedAt)).slice(0, recentDocs);
  return (
    <div className="space-y-4">
      {proposals.length > 0 && <Waiting frame={frame} proposals={proposals} />}
      {changes.length > 0 && (
        <section className="card">
          <div className="border-line flex flex-wrap items-center justify-between gap-2 border-b px-5 py-3">
            <h2 className="text-sm font-semibold">{t('docs.changes')}</h2>
            <Link href={projectUrl(project.id, 'docs/changes')} className="text-xs text-brand-text hover:underline">{t('docs.all_changes')}</Link>
          </div>
          <ol className="divide-line divide-y">
            {changes.map((change) => <DocChangeItem key={change.version.id} frame={frame} change={change} />)}
          </ol>
        </section>
      )}
      <ShortList frame={frame} title={t('docs.to_review')} hint={t('docs.to_review_hint')} pages={stale} />
      <ShortList frame={frame} title={t('docs.recent')} pages={recent} />
    </div>
  );
}

// Waiting é a fila de propostas: o que uma IA ou a API escreveu e ninguém aprovou ainda.
const Waiting = ({ frame: { project, paths }, proposals }: { frame: DocsFrame; proposals: DocVersion[] }) => (
  <section className="card border-brand/40">
    <div className="border-line border-b px-5 py-3">
      <h2 className="text-sm font-semibold">{t('docs.waiting')} ({proposals.length})</h2>
      <p className="mt-0.5 text-xs text-muted">{t('docs.waiting_hint')}</p>
    </div>
    <ul className="divide-line divide-y">
      {proposals.map((proposal) => (
        <li key={proposal.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-5 py-3">
          <div className="min-w-0 flex-1">
            <Link href={docUrl(project.id, proposal.pageId, 'proposal')} className="font-medium hover:underline">
              {paths.get(proposal.pageId)}
            </Link>
            {proposal.note && <p className="truncate text-sm text-muted">{proposal.note}</p>}
          </div>
          <DocAuthor name={proposal.authorName} via={proposal.via} at={proposal.createdAt} />
        </li>
      ))}
    </ul>
  </section>
);

// ShortList mostra poucas páginas. Com hint, são as que esperam revisão, e no lugar do
// autor vem quem conferiu por último.
const ShortList = ({ frame: { project, paths }, title, hint, pages }: { frame: DocsFrame; title: string; hint?: string; pages: DocPage[] }) => pages.length > 0 && (
  <section className="card">
    <div className="border-line border-b px-5 py-3">
      <h2 className="text-sm font-semibold">{title}</h2>
      {hint && <p className="mt-0.5 text-xs text-muted">{hint}</p>}
    </div>
    <ul className="divide-line divide-y">
      {pages.map((page) => (
        <li key={page.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-5 py-3">
          <Link href={docUrl(project.id, page.id)} className="min-w-0 flex-1 font-medium hover:underline">{paths.get(page.id)}</Link>
          {hint
            ? <span className="text-xs text-muted">{reviewedLabel(page)}</span>
            : <DocAuthor name={page.authorName} via={page.via} at={page.updatedAt} />}
        </li>
      ))}
    </ul>
  </section>
);

const Archived = ({ projectId, nodes }: { projectId: number; nodes: DocNode[] }) => (
  <>
    <BackLink href={projectUrl(projectId, 'docs')} label={t('docs.title')} />
    {nodes.length === 0 ? <EmptyState title={t('docs.no_archived')} text={t('docs.no_archived_hint')} /> : (
      <ul className="card divide-line divide-y">
        {flattenDocs(nodes).map(({ page, depth }) => (
          <li key={page.id} className="px-5 py-3" style={{ paddingLeft: 22 + depth * 14 }}>
            <Link href={docUrl(projectId, page.id)} className="font-medium hover:underline">{page.title}</Link>
          </li>
        ))}
      </ul>
    )}
  </>
);
