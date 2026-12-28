import { Form, type FormAction } from '@/components/client/form.tsx';
import { CitedRules } from '@/components/docs/rules.tsx';
import { IconBook } from '@/components/icons.tsx';
import { Link } from '@/components/link.tsx';
import { TagBadges, ViaBadge } from '@/components/ui.tsx';
import { diff, ruleChanges, type DiffLine, type LineKind } from '@/lib/docs/index.ts';
import {
  changedAfter,
  type DocChange, type DocPage, type DocRuleChange, type DocRuleKind, type DocVersion, type RelatedDocs,
} from '@/lib/domain/index.ts';
import type { Translate } from '@/lib/i18n/index.ts';
import { changeLabel, historyUrl, ruleHistoryUrl, type DocsFrame, type VersionText } from '@/lib/web/docsframe.ts';
import { longDate } from '@/lib/web/format.ts';
import { t } from '@/lib/web/page.ts';
import { docUrl } from '@/lib/web/urls.ts';

// DocBody é o texto em Markdown já transformado. O lib/docs não deixa passar HTML escrito
// à mão, então ele pode entrar direto.
export const DocBody = ({ html }: { html: string }) => <div className="doc-body" dangerouslySetInnerHTML={{ __html: html }} />;

// DocAuthor é quem escreveu, por onde e quando.
export const DocAuthor = ({ name, via, at }: { name: string; via: string; at: Date }) => (
  <span className="flex flex-wrap items-center gap-1.5 text-xs text-muted">
    {name && (
      <>
        <span>{name}</span>
        <span aria-hidden="true">·</span>
      </>
    )}
    <span>{longDate(at)}</span>
    <ViaBadge via={via} />
  </span>
);

// DocChangeBadge marca a versão que registrou uma mudança no sistema.
export const DocChangeBadge = ({ version: { behavior, systemVersion } }: { version: DocVersion }) => behavior && (
  <span className="badge bg-brand/15 text-brand-text">{t('docs.change')}{systemVersion && ` · ${systemVersion}`}</span>
);

// DocChangeItem é uma mudança na linha do tempo: em que versão do sistema, em que página,
// o que mudou e as regras que ela alterou.
export const DocChangeItem = ({ frame: { project, paths }, change: { version, rules } }: { frame: DocsFrame; change: DocChange }) => (
  <li className="px-5 py-3.5">
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      {version.systemVersion && <span className="badge bg-brand/15 text-brand-text">{version.systemVersion}</span>}
      <Link href={docUrl(project.id, version.pageId)} className="min-w-0 font-medium hover:underline">{paths.get(version.pageId)}</Link>
      <span className="sm:ml-auto"><DocAuthor name={version.authorName} via={version.via} at={version.createdAt} /></span>
    </div>
    {version.note && <p className="mt-1 whitespace-pre-wrap text-sm">{version.note}</p>}
    <div className="mt-2 flex flex-wrap items-center gap-1.5 text-xs">
      <DocRuleChips projectId={project.id} pageId={version.pageId} rules={rules} />
      <TagBadges tags={version.tags} />
      <Link href={historyUrl(project.id, version.pageId, version.number)} className="ml-1 text-muted hover:text-body hover:underline">
        {t('docs.see_change')}
      </Link>
    </div>
  </li>
);

const ruleColor: Record<DocRuleKind, string> = {
  added: 'bg-accent/15 text-body', changed: 'bg-brand/15 text-brand-text', removed: 'bg-danger/10 text-danger',
};

// DocRuleChips lista as regras que entraram, mudaram ou saíram. Com a página, cada uma
// leva à história dela.
export const DocRuleChips = ({ projectId, pageId, rules }: { projectId: number; pageId?: number; rules: DocRuleChange[] }) => rules.map((rule) => {
  const chip = {
    className: `badge ${ruleColor[rule.kind]}`,
    title: rule.kind === 'removed' ? rule.before : rule.after,
    children: `${rule.code} ${t(`docs.rule.${rule.kind}`)}`,
  };
  return pageId
    ? <Link key={rule.id} href={ruleHistoryUrl(projectId, pageId, rule.id)} {...chip} className={`${chip.className} hover:underline`} />
    : <span key={rule.id} {...chip} />;
});

const joinTags = (tags: string[]): string => tags.join(', ') || '—';

// DocChanges mostra o que muda entre duas versões: as regras, o título, as tags e o texto.
export function DocChanges({ before, after, projectId, pageId }: { before: VersionText; after: VersionText; projectId: number; pageId?: number }) {
  const lines = diff(before.body, after.body);
  const rules = ruleChanges(before.body, after.body);
  const [oldTags, newTags] = [joinTags(before.tags), joinTags(after.tags)];
  if (lines.length === 0 && before.title === after.title && oldTags === newTags) {
    return <p className="text-sm text-muted">{t('docs.no_changes')}</p>;
  }
  return (
    <>
      {rules.length > 0 && (
        <div className="mb-3 flex flex-wrap items-center gap-1.5 text-xs">
          <DocRuleChips projectId={projectId} pageId={pageId} rules={rules} />
        </div>
      )}
      {before.title !== after.title && <FieldChange label={t('docs.page_title')} before={before.title} after={after.title} />}
      {oldTags !== newTags && <FieldChange label={t('cases.tags')} before={oldTags} after={newTags} />}
      {lines.length > 0 && <DocDiff lines={lines} t={t} />}
    </>
  );
}

const FieldChange = ({ label, before, after }: { label: string; before: string; after: string }) => (
  <p className="mb-3 text-sm">
    <span className="text-muted">{label}:</span>{' '}
    <del className="rounded bg-danger/10 px-1">{before}</del>{' '}
    <span aria-hidden="true">→</span>{' '}
    <ins className="rounded bg-accent/15 px-1 no-underline">{after}</ins>
  </p>
);

const lineColor: Record<LineKind, string> = { same: '', added: 'bg-accent/15', removed: 'bg-danger/10', skipped: 'bg-surface-2 text-muted' };
const lineSign: Record<LineKind, string> = { same: '', added: '+', removed: '−', skipped: '' };

// DocDiff é a comparação linha a linha. O sinal acompanha a cor, para não depender só
// dela. Recebe a tradução porque uma ação também o monta, fora de uma tela.
export const DocDiff = ({ lines, t }: { lines: DiffLine[]; t: Translate }) => (
  <div className="border-line overflow-x-auto rounded-lg border font-mono text-xs leading-relaxed">
    {lines.map(({ kind, text, skipped }, i) => (
      <div key={i} className={`flex gap-3 px-3 py-0.5 ${lineColor[kind]}`}>
        <span className="w-3 shrink-0 select-none text-muted">{lineSign[kind]}</span>
        {kind === 'skipped' ? <span>{t('docs.lines_skipped', skipped)}</span> : (
          <span className="min-w-0 whitespace-pre-wrap break-words">
            {kind !== 'same' && <span className="sr-only">{t(`docs.line_${kind}`)} </span>}
            {text}
          </span>
        )}
      </div>
    ))}
  </div>
);

interface DocsForProps {
  projectId: number;
  related: RelatedDocs;
  // since é a última revisão do caso, para avisar das páginas que registraram uma mudança
  // no sistema depois dela: o caso pode ter ficado para trás.
  since?: Date;
  // confirm tira o aviso, depois de alguém conferir.
  confirm?: FormAction;
}

// DocsFor leva do caso ou do bug às páginas do mesmo módulo e às regras que ele cita.
export function DocsFor({ projectId, related: { pages, rules }, since, confirm }: DocsForProps) {
  if (pages.length === 0) return null;
  const isNews = ({ lastChange }: DocPage): boolean => changedAfter(lastChange, since ?? null);
  return (
    <>
      <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
        <span className="inline-flex items-center gap-1.5 text-xs text-muted">
          <IconBook />
          {t('docs.title')}:
        </span>
        {pages.map((page) => (
          <span key={page.id} className="inline-flex flex-wrap items-center gap-1.5">
            <Link href={docUrl(projectId, page.id)} className="text-brand-text hover:underline">{page.title}</Link>
            {isNews(page) && (
              <Link
                href={historyUrl(projectId, page.id, page.lastChange!.number)} title={t('docs.changed_after_case')}
                className="badge bg-danger/10 text-danger hover:underline"
              >
                {t('docs.changed_badge', changeLabel(page.lastChange!))}
              </Link>
            )}
          </span>
        ))}
        {pages.some(isNews) && (
          <div className="flex w-full flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
            <span>{t('docs.changed_after_case')}</span>
            {confirm && (
              <Form action={confirm}>
                <button type="submit" className="font-medium text-brand-text hover:underline">{t('cases.still_right')}</button>
              </Form>
            )}
          </div>
        )}
      </div>
      <CitedRules projectId={projectId} rules={rules} />
    </>
  );
}

// reviewedLabel diz quem conferiu a página por último.
export const reviewedLabel = ({ reviewedBy, reviewedAt }: DocPage): string => {
  const date = reviewedAt ? longDate(reviewedAt) : '—';
  return reviewedBy ? t('docs.reviewed_by', reviewedBy, date) : t('docs.reviewed_at', date);
};
