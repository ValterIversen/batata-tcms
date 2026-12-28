import { archiveDoc, deleteDoc, restoreDoc, reviewDoc, shiftDoc } from '@/app/projects/[projectId]/docs/actions.tsx';
import { Menu } from '@/components/client/disclosure.tsx';
import { Form } from '@/components/client/form.tsx';
import { DocsLayout, DocTrail } from '@/components/docs/layout.tsx';
import { DocAuthor, DocBody, reviewedLabel } from '@/components/docs/parts.tsx';
import { RuleList, RulesMeter } from '@/components/docs/rules.tsx';
import { IconBook } from '@/components/icons.tsx';
import { Link } from '@/components/link.tsx';
import { TagBadges } from '@/components/ui.tsx';
import { render } from '@/lib/docs/index.ts';
import { can, isPublished, isStale, type Access, type DocPage, type DocTagUsage } from '@/lib/domain/index.ts';
import { docRules, docTagUsage, getDoc } from '@/lib/service/index.ts';
import { cx } from '@/lib/web/cx.ts';
import { changeLabel, historyUrl, loadDocsFrame, newDocUrl } from '@/lib/web/docsframe.ts';
import { longDate } from '@/lib/web/format.ts';
import { page, t } from '@/lib/web/page.ts';
import { docUrl, projectUrl, withQuery } from '@/lib/web/urls.ts';

// A página pronta para ler.
export default page((viewed) => {
  const { app, user, id } = viewed;
  const page = getDoc(app, user, id('projectId'), id('docId'));
  const frame = loadDocsFrame(viewed, page.id);
  const { project, access, pages } = frame;
  const { html, headings } = render(page.body);
  const inside = pages.filter(({ parentId }) => parentId === page.id);
  const rules = docRules(app, user, page);
  const usage = docTagUsage(app, user, project.id, page.tags);
  const writes = can(access, 'docs.write') && !page.archived;
  const stale = isStale(page, app.now());
  const url = docUrl(project.id, page.id);
  return (
    <DocsLayout title={page.title} frame={frame} headings={headings}>
      <article className="card p-5 sm:p-8 print:border-0 print:p-0 print:shadow-none">
        <DocTrail frame={frame} />
        <header className="mb-5 flex flex-wrap items-start justify-between gap-3">
          <h2 className="min-w-0 text-2xl font-semibold">{page.title}</h2>
          {writes && <Actions page={page} />}
        </header>
        <Notices page={page} access={access} stale={stale} />
        {page.hasText ? <DocBody html={html} /> : isPublished(page) && inside.length === 0 && (
          <p className="text-sm text-muted">{t('docs.no_text')}</p>
        )}
        {inside.length > 0 && <Inside pages={inside} separate={page.hasText} />}
        {rules.length > 0 && (
          <section className="border-line mt-8 border-t pt-5 print:hidden">
            <div className="mb-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
              <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('rules.title')}</h3>
              <div className="w-full sm:w-56"><RulesMeter rules={rules} /></div>
            </div>
            <RuleList frame={frame} rules={rules} />
          </section>
        )}
        {usage.length > 0 && <Usage projectId={project.id} usage={usage} />}
        {isPublished(page) && (
          <footer className="border-line mt-8 flex flex-wrap items-center gap-x-3 gap-y-2 border-t pt-4 text-xs text-muted">
            <Link href={`${url}/history`} className="hover:text-body hover:underline">{t('docs.version', page.version)}</Link>
            <DocAuthor name={page.authorName} via={page.via} at={page.updatedAt} />
            {page.lastChange && (
              <>
                <span aria-hidden="true">·</span>
                <Link href={historyUrl(project.id, page.id, page.lastChange.number)} className="hover:text-body hover:underline">
                  {t('docs.last_change', changeLabel(page.lastChange))}
                </Link>
              </>
            )}
            {page.hasText && (
              <>
                <span aria-hidden="true">·</span>
                <span>{reviewedLabel(page)}</span>
                {writes && !stale && <ReviewButton page={page} className="text-brand-text hover:underline print:hidden" />}
              </>
            )}
          </footer>
        )}
      </article>
    </DocsLayout>
  );
});

// ReviewButton confirma que o texto continua certo.
const ReviewButton = ({ page, className }: { page: DocPage; className: string }) => (
  <Form action={reviewDoc.bind(null, page.projectId, page.id)}>
    <button type="submit" className={className}>{t('docs.still_right')}</button>
  </Form>
);

function Actions({ page: { id, projectId } }: { page: DocPage }) {
  const url = docUrl(projectId, id);
  const item = 'rounded-lg px-3 py-2 text-left hover:bg-surface-3';
  return (
    <div className="flex shrink-0 items-center gap-2 print:hidden">
      <Link href={`${url}/edit`} className="btn-secondary btn-sm">{t('common.edit')}</Link>
      <Menu label={t('common.actions')}>
        <Link href={newDocUrl(projectId, id)} className={item}>{t('docs.new_inside')}</Link>
        <Link href={`${url}/history`} className={item}>{t('docs.history')}</Link>
        <Form action={shiftDoc.bind(null, projectId, id)} className="flex flex-col">
          <button type="submit" name="direction" value="up" className={item}>{t('docs.move_up')}</button>
          <button type="submit" name="direction" value="down" className={item}>{t('docs.move_down')}</button>
        </Form>
        <Form
          action={archiveDoc.bind(null, projectId, id)} confirm={t('docs.confirm_archive')} className="border-line mt-1 border-t pt-1"
        >
          <button type="submit" className="w-full rounded-lg px-3 py-2 text-left text-danger hover:bg-danger/10">{t('common.archive')}</button>
        </Form>
      </Menu>
    </div>
  );
}

// Notices avisa o que muda a confiança no texto: arquivada, sem aprovação, com proposta
// esperando ou velha demais.
function Notices({ page, access, stale }: { page: DocPage; access: Access; stale: boolean }) {
  const writes = can(access, 'docs.write');
  if (page.archived) {
    return (
      <div className="mb-5 flex flex-wrap items-center gap-3 rounded-lg bg-surface-2 px-4 py-3 text-sm">
        <span className="flex-1">{t('docs.is_archived')}</span>
        {writes && (
          <Form action={restoreDoc.bind(null, page.projectId, page.id)}>
            <button type="submit" className="btn-secondary btn-sm">{t('common.restore')}</button>
          </Form>
        )}
        {can(access, 'project.manage') && (
          <Form action={deleteDoc.bind(null, page.projectId, page.id)} confirm={t('docs.confirm_delete')}>
            <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
          </Form>
        )}
      </div>
    );
  }
  return (
    <>
      {page.pending ? (
        <div className="mb-5 flex flex-wrap items-center gap-3 rounded-lg bg-brand/10 px-4 py-3 text-sm print:hidden">
          <span className="flex-1">{isPublished(page) ? t('docs.has_proposal') : t('docs.not_approved')}</span>
          <Link href={docUrl(page.projectId, page.id, 'proposal')} className="btn-primary btn-sm">{t('docs.see_proposal')}</Link>
        </div>
      ) : !isPublished(page) && <p className="mb-5 rounded-lg bg-surface-2 px-4 py-3 text-sm">{t('docs.waiting_children')}</p>}
      {stale && (
        <div className="mb-5 flex flex-wrap items-center gap-3 rounded-lg bg-danger/10 px-4 py-3 text-sm print:hidden">
          <span className="flex-1">{t('docs.stale', page.reviewedAt ? longDate(page.reviewedAt) : '—')}</span>
          {writes && <ReviewButton page={page} className="btn-secondary btn-sm" />}
        </div>
      )}
    </>
  );
}

const Inside = ({ pages, separate }: { pages: DocPage[]; separate: boolean }) => (
  <section className={cx(separate && 'border-line mt-8 border-t pt-5')}>
    <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted">{t('docs.inside')}</h3>
    <ul className="grid gap-2 sm:grid-cols-2">
      {pages.map((page) => (
        <li key={page.id}>
          <Link
            href={docUrl(page.projectId, page.id)}
            className="border-line flex items-center gap-2 rounded-lg border px-3.5 py-2.5 text-sm font-medium hover:bg-surface-2"
          >
            <span className="text-muted"><IconBook /></span>
            <span className="min-w-0 truncate">{page.title}</span>
          </Link>
        </li>
      ))}
    </ul>
  </section>
);

// Usage liga a página ao que o projeto tem sobre o mesmo módulo.
const Usage = ({ projectId, usage }: { projectId: number; usage: DocTagUsage[] }) => (
  <section className="border-line mt-8 border-t pt-5 print:hidden">
    <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted">{t('docs.module')}</h3>
    <ul className="space-y-1.5 text-sm">
      {usage.map(({ tag, cases, openBugs }) => (
        <li key={tag} className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <TagBadges tags={[tag]} />
          <Link href={withQuery(projectUrl(projectId, 'cases'), { tag })} className="text-muted hover:text-body hover:underline">
            {t('cases.title')}: {cases}
          </Link>
          <Link href={withQuery(projectUrl(projectId, 'bugs'), { tag })} className="text-muted hover:text-body hover:underline">
            {t('docs.open_bugs')}: {openBugs}
          </Link>
        </li>
      ))}
    </ul>
  </section>
);
