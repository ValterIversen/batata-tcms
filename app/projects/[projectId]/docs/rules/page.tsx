import { DocsLayout } from '@/components/docs/layout.tsx';
import { RuleCases, RuleList, RulesMeter } from '@/components/docs/rules.tsx';
import { EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink, TagBadges } from '@/components/ui.tsx';
import { isCovered, type Project, type UnknownRule } from '@/lib/domain/index.ts';
import { ruleCoverage } from '@/lib/service/index.ts';
import { loadDocsFrame, tagsOf } from '@/lib/web/docsframe.ts';
import { page, t } from '@/lib/web/page.ts';
import { docUrl, projectUrl } from '@/lib/web/urls.ts';

// O que falta testar: as regras sem caso de teste, página por página.
export default page((viewed) => {
  const { app, user, query } = viewed;
  const frame = loadDocsFrame(viewed);
  const { project, paths } = frame;
  const tag = query.get('tag') ?? '';
  const coverage = ruleCoverage(app, user, project.id);
  const rules = coverage.rules.filter((rule) => !tag || rule.page.tags.includes(tag));
  const unknown = coverage.unknown.filter((rule) => !tag || rule.tag.startsWith(`${tag}:`));
  const tags = tagsOf(frame.pages);
  const byPage = Map.groupBy(rules, (rule) => rule.page.id);
  return (
    <DocsLayout title={t('rules.title')} frame={frame}>
      <BackLink href={projectUrl(project.id, 'docs')} label={t('docs.title')} />
      <div className="card mb-4 p-5">
        <h2 className="text-lg font-semibold">{t('rules.title')}</h2>
        <p className="mt-1 text-sm text-muted">{t('rules.intro')}</p>
        {rules.length > 0 && <div className="mt-4 max-w-md"><RulesMeter rules={rules} /></div>}
        {tags.length > 1 && (
          <form method="get" className="mt-4 flex flex-wrap items-center gap-2">
            <select name="tag" className="input w-auto" aria-label={t('cases.tags')} defaultValue={tag}>
              <option value="">{t('cases.all_tags')}</option>
              {tags.map((name) => <option key={name} value={name}>{name}</option>)}
            </select>
            <button type="submit" className="btn-secondary">{t('reports.apply')}</button>
            {tag && <Link href={projectUrl(project.id, 'docs/rules')} className="btn-secondary">{t('cases.clear_filters')}</Link>}
          </form>
        )}
      </div>
      {rules.length === 0 ? <EmptyState title={t('rules.empty')} text={t('rules.empty_hint')} /> : (
        <div className="space-y-4">
          {[...byPage].map(([pageId, own]) => {
            const pending = own.filter((rule) => !isCovered(rule) || rule.openBugs > 0);
            return (
              <section key={pageId} className="card">
                <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-5 py-3">
                  <h3 className="min-w-0 text-sm font-semibold">
                    <Link href={docUrl(project.id, pageId)} className="hover:underline">{paths.get(pageId)}</Link>
                  </h3>
                  <div className="w-full sm:w-56"><RulesMeter rules={own} /></div>
                </div>
                {pending.length > 0 && <div className="border-line border-t px-5 py-1.5"><RuleList frame={frame} rules={pending} /></div>}
              </section>
            );
          })}
        </div>
      )}
      {unknown.length > 0 && <Unknown project={project} rules={unknown} />}
    </DocsLayout>
  );
});

// Unknown avisa dos casos que citam uma regra que não está na documentação.
const Unknown = ({ project, rules }: { project: Project; rules: UnknownRule[] }) => (
  <section className="card mt-4">
    <div className="border-line border-b px-5 py-3">
      <h3 className="text-sm font-semibold">{t('rules.unknown')}</h3>
      <p className="mt-0.5 text-xs text-muted">{t('rules.unknown_hint')}</p>
    </div>
    <ul className="divide-line divide-y px-5">
      {rules.map(({ tag, cases }) => (
        <li key={tag} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
          <TagBadges tags={[tag]} />
          <RuleCases project={project} cases={cases} tag={tag} />
        </li>
      ))}
    </ul>
  </section>
);
