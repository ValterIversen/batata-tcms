import { notFound } from 'next/navigation';

import { restoreVersion } from '@/app/projects/[projectId]/docs/actions.tsx';
import { Form } from '@/components/client/form.tsx';
import { AutoSelect } from '@/components/client/query.tsx';
import { DocsLayout } from '@/components/docs/layout.tsx';
import { DocAuthor, DocBody, DocChangeBadge, DocChanges } from '@/components/docs/parts.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink } from '@/components/ui.tsx';
import { allRules, render, ruleHistory } from '@/lib/docs/index.ts';
import { can, type DocPage, type DocRule, type DocRuleStep, type DocVersion } from '@/lib/domain/index.ts';
import { docHistory } from '@/lib/service/index.ts';
import { cx } from '@/lib/web/cx.ts';
import { historyUrl, loadDocsFrame } from '@/lib/web/docsframe.ts';
import { page, t } from '@/lib/web/page.ts';
import { docUrl } from '@/lib/web/urls.ts';

// As versões de uma página, com o que mudou na escolhida, comparada com a anterior ou com
// outra. Com ?rule=rn-02, mostra só a história daquela regra.
export default page((viewed) => {
  const { app, user, id, query } = viewed;
  const { page, versions } = docHistory(app, user, id('projectId'), id('docId'));
  const frame = loadDocsFrame(viewed, page.id);
  const rules = allRules(versions);
  const ruleId = query.get('rule');
  const rule = ruleId ? rules.find((known) => known.id === ruleId) : undefined;
  const number = Number(query.get('version')) || 0;
  const selected = number ? versions.find((version) => version.number === number) : versions.at(0);
  if ((ruleId && !rule) || (number && !selected)) notFound();
  return (
    <DocsLayout title={page.title} frame={frame}>
      <BackLink href={docUrl(page.projectId, page.id)} label={page.title} />
      <div className="space-y-4">
        <section className="card">
          <div className="border-line flex flex-wrap items-center justify-between gap-2 border-b px-5 py-2.5">
            <h2 className="text-sm font-semibold">{t('docs.history')}</h2>
            {rules.length > 0 && (
              <form method="get" className="flex items-center gap-2">
                <label htmlFor="doc_rule" className="text-xs text-muted">{t('docs.rule_title')}</label>
                <AutoSelect id="doc_rule" name="rule" className="input w-auto py-1 text-sm" defaultValue={rule?.id}>
                  <option value="">{t('docs.whole_page')}</option>
                  {rules.map((known) => <option key={known.id} value={known.id}>{known.code}</option>)}
                </AutoSelect>
              </form>
            )}
          </div>
          <ol className="divide-line max-h-80 divide-y overflow-y-auto">
            {versions.map((version) => (
              <li key={version.id}>
                <Link
                  href={historyUrl(page.projectId, page.id, version.number)}
                  className={cx('flex flex-wrap items-center gap-x-3 gap-y-1 px-5 py-2.5 text-sm hover:bg-surface-2', !rule && version === selected && 'bg-surface-3')}
                >
                  <span className="font-medium">{t('docs.version', version.number)}</span>
                  <DocChangeBadge version={version} />
                  <span className="min-w-0 flex-1 truncate text-muted">{version.note}</span>
                  <DocAuthor name={version.authorName} via={version.via} at={version.createdAt} />
                </Link>
              </li>
            ))}
          </ol>
        </section>
        {rule ? <RuleSteps page={page} rule={rule} steps={ruleHistory(versions, rule.id)} /> : selected && (
          <VersionChanges
            page={page} versions={versions} selected={selected} compare={Number(query.get('compare'))}
            restores={can(frame.access, 'docs.write') && !page.archived && selected.number !== page.version}
          />
        )}
      </div>
    </DocsLayout>
  );
});

// VersionChanges é o que mudou na versão escolhida, comparada com a anterior ou com outra.
function VersionChanges({ page, versions, selected, compare, restores }: {
  page: DocPage; versions: DocVersion[]; selected: DocVersion; compare: number; restores: boolean;
}) {
  const others = versions.filter((version) => version !== selected);
  const other = others.find((version) => version.number === compare);
  // A primeira versão é comparada com uma página em branco de mesmo nome.
  const previous = other ?? versions.at(versions.indexOf(selected) + 1) ?? { number: 0, title: selected.title, body: '', tags: [] };
  // A comparação vai sempre da mais antiga para a mais nova.
  const [before, after] = previous.number > selected.number ? [selected, previous] : [previous, selected];
  return (
    <section className="card p-5">
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <h3 className="mr-auto text-sm font-semibold">
          {other ? t('docs.comparing', before.number, after.number) : t('docs.what_changed', selected.number)}
        </h3>
        {others.length > 0 && (
          <form method="get" className="flex items-center gap-2">
            <input type="hidden" name="version" value={selected.number} />
            <label htmlFor="doc_compare" className="text-xs text-muted">{t('docs.compare_with')}</label>
            <AutoSelect id="doc_compare" name="compare" className="input w-auto py-1 text-sm" defaultValue={other?.number}>
              <option value="">{t('docs.previous_version')}</option>
              {others.map(({ number }) => <option key={number} value={number}>{t('docs.from_version', number)}</option>)}
            </AutoSelect>
          </form>
        )}
        {restores && (
          <Form action={restoreVersion.bind(null, page.projectId, page.id, selected.number)}>
            <button type="submit" className="btn-secondary btn-sm">{t('docs.restore_version')}</button>
          </Form>
        )}
      </div>
      {!other && (
        <div className="mb-4 space-y-1.5 text-sm">
          {selected.behavior && <p className="flex flex-wrap items-center gap-2"><DocChangeBadge version={selected} /></p>}
          {selected.note && <p className="whitespace-pre-wrap">{selected.note}</p>}
          {selected.approvedBy && <p className="text-xs text-muted">{t('docs.approved_by', selected.approvedBy)}</p>}
        </div>
      )}
      <DocChanges before={before} after={after} projectId={page.projectId} pageId={page.id} />
      <details className="mt-4">
        <summary className="cursor-pointer text-sm text-muted hover:text-body">{t('docs.full_text')}</summary>
        <div className="mt-3"><DocBody html={render(selected.body).html} /></div>
      </details>
    </section>
  );
}

// RuleSteps mostra só as versões em que o texto de uma regra mudou.
const RuleSteps = ({ page, rule, steps }: { page: DocPage; rule: DocRule; steps: DocRuleStep[] }) => (
  <section className="card p-5">
    <h3 className="text-sm font-semibold">{t('docs.rule_history', rule.code)}</h3>
    <p className="mt-0.5 text-xs text-muted">{t('docs.rule_history_hint')}</p>
    <ol className="mt-4 space-y-5">
      {steps.map(({ version, change }) => (
        <li key={version.id} className="border-line border-l-2 pl-4">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <Link href={historyUrl(page.projectId, page.id, version.number)} className="font-medium hover:underline">
              {t(`docs.rule_step.${change.kind}`, version.number)}
            </Link>
            <DocChangeBadge version={version} />
            <DocAuthor name={version.authorName} via={version.via} at={version.createdAt} />
          </div>
          {version.note && <p className="mt-1 whitespace-pre-wrap text-sm text-muted">{version.note}</p>}
          <div className="mt-2 space-y-1 text-sm">
            {change.before && <p><del className="rounded bg-danger/10 px-1">{change.before}</del></p>}
            {change.after && <p><ins className="rounded bg-accent/15 px-1 no-underline">{change.after}</ins></p>}
          </div>
        </li>
      ))}
    </ol>
  </section>
);
