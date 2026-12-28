import { DocForm } from '@/app/projects/[projectId]/docs/shared.tsx';
import { docProposal, getDoc } from '@/lib/service/index.ts';
import { loadDocsFrame } from '@/lib/web/docsframe.ts';
import { page } from '@/lib/web/page.ts';

// O texto publicado ou, com ?proposal=1, a proposta, para a pessoa ajustar antes de
// publicar.
export default page((viewed) => {
  const { app, user, id, query } = viewed;
  const page = getDoc(app, user, id('projectId'), id('docId'));
  const frame = loadDocsFrame(viewed, page.id);
  const text = { title: page.title, body: page.body, tags: page.tags, parentId: page.parentId };
  if (!query.has('proposal')) return <DocForm frame={frame} page={page} text={text} />;
  const { proposal } = docProposal(app, user, page.projectId, page.id);
  const { body, tags, note, behavior, systemVersion } = proposal;
  return <DocForm frame={frame} page={page} proposalId={proposal.id} text={{ ...text, body, tags, note, behavior, systemVersion }} />;
});
