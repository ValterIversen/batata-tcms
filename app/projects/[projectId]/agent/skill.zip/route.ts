import { skillSlug, skillZip } from '@/lib/agentkit/index.ts';
import { publicUrl } from '@/lib/http.ts';
import { getProject } from '@/lib/service/index.ts';
import { route } from '@/lib/web/page.ts';

// GET entrega a skill com o endereço e o projeto preenchidos. O token fica de fora: ela
// costuma ir para o repositório da equipe.
export const GET = route(({ app, user, id, locale }, request) => {
  const { project } = getProject(app, user, id('projectId'));
  return new Response(skillZip(locale, project, publicUrl(app, request.headers), app.now()), {
    headers: { 'Content-Type': 'application/zip', 'Content-Disposition': `attachment; filename="${skillSlug(project)}.zip"` },
  });
});
