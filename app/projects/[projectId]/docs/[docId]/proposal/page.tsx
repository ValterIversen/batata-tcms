import { redirect } from 'next/navigation';

import { approveDoc, discardDoc } from '@/app/projects/[projectId]/docs/actions.tsx';
import { Tabs } from '@/components/client/disclosure.tsx';
import { Form } from '@/components/client/form.tsx';
import { DocsLayout, DocTrail } from '@/components/docs/layout.tsx';
import { DocAuthor, DocBody, DocChangeBadge, DocChanges } from '@/components/docs/parts.tsx';
import { Link } from '@/components/link.tsx';
import { TagBadges } from '@/components/ui.tsx';
import { render } from '@/lib/docs/index.ts';
import { can, isPublished } from '@/lib/domain/index.ts';
import { docProposal, getDoc } from '@/lib/service/index.ts';
import { loadDocsFrame } from '@/lib/web/docsframe.ts';
import { page, t } from '@/lib/web/page.ts';
import { docUrl } from '@/lib/web/urls.ts';

// A proposta ao lado do que vale hoje, para uma pessoa decidir.
export default page((viewed) => {
  const { app, user, id } = viewed;
  const page = getDoc(app, user, id('projectId'), id('docId'));
  // Sem proposta, outra pessoa já decidiu: a página é o melhor lugar para voltar.
  if (!page.pending) redirect(docUrl(page.projectId, page.id));
  const { proposal } = docProposal(app, user, page.projectId, page.id);
  const frame = loadDocsFrame(viewed, page.id);
  const result = <DocBody html={render(proposal.body).html} />;
  const published = { number: page.version, title: page.title, body: page.body, tags: page.tags };
  return (
    <DocsLayout title={page.title} frame={frame}>
      <div className="card p-5 sm:p-6">
        <DocTrail frame={frame} />
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-xl font-semibold">{proposal.title}</h2>
          <span className="badge bg-brand/15 text-brand-text">{t('docs.proposal')}</span>
          <DocChangeBadge version={proposal} />
        </div>
        <div className="mt-1.5"><DocAuthor name={proposal.authorName} via={proposal.via} at={proposal.createdAt} /></div>
        {proposal.note && <p className="mt-3 whitespace-pre-wrap text-sm">{proposal.note}</p>}
        {isPublished(page) && proposal.base !== page.version && (
          <p className="mt-3 rounded-lg bg-danger/10 px-4 py-3 text-sm">{t('docs.outdated')}</p>
        )}
        {can(frame.access, 'docs.write') && !page.archived && (
          <div className="mt-4 flex flex-wrap gap-2">
            <Form action={approveDoc.bind(null, page.projectId, page.id, proposal.id)}>
              <button type="submit" className="btn-primary">{t('docs.approve')}</button>
            </Form>
            <Link href={`${docUrl(page.projectId, page.id, 'edit')}?proposal=1`} className="btn-secondary">{t('docs.adjust')}</Link>
            <Form action={discardDoc.bind(null, page.projectId, page.id, proposal.id)} confirm={t('docs.confirm_discard')}>
              <button type="submit" className="btn-danger">{t('docs.discard')}</button>
            </Form>
          </div>
        )}
        {/* Em uma página nova não há com o que comparar. */}
        {isPublished(page) ? (
          <Tabs
            tabs={[
              { label: t('docs.what_changes'), content: <DocChanges before={published} after={proposal} projectId={page.projectId} /> },
              { label: t('docs.result'), content: result },
            ]}
          />
        ) : (
          <div className="border-line mt-5 space-y-4 border-t pt-4">
            {proposal.tags.length > 0 && <div className="flex flex-wrap gap-1.5"><TagBadges tags={proposal.tags} /></div>}
            {result}
          </div>
        )}
      </div>
    </DocsLayout>
  );
});
