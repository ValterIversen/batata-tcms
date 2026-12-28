import { exportDocs, zipName } from '@/lib/docs/index.ts';
import { docExport, getProject } from '@/lib/service/index.ts';
import { route } from '@/lib/web/page.ts';

// GET baixa a documentação em arquivos .md.
export const GET = route(({ app, user, id, t }) => {
  const { project } = getProject(app, user, id('projectId'));
  return new Response(exportDocs(docExport(app, user, project.id, `${t('docs.title')} · ${project.name}`)), {
    headers: { 'Content-Type': 'application/zip', 'Content-Disposition': `attachment; filename="${zipName(project.key)}"` },
  });
});
