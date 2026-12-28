import { forbidden } from 'next/navigation';

import { BugForm } from '@/app/projects/[projectId]/bugs/shared.tsx';
import { can } from '@/lib/domain/index.ts';
import { bugDraftFromResult, getExecution, getProject } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';
import { executionCaseUrl, projectUrl } from '@/lib/web/urls.ts';

// Abre o formulário em branco ou, com os parâmetros execution e case, preenchido a partir
// de um caso que falhou.
export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'bugs.create')) forbidden();
  const [executionId, caseId] = [Number(query.get('execution')), Number(query.get('case'))];
  if (!executionId || !caseId) {
    return (
      <BugForm project={project} access={access} input={{ title: '', severity: 'medium', status: 'open' }} cancel={projectUrl(project.id, 'bugs')} />
    );
  }
  const { input } = bugDraftFromResult(app, user, executionId, caseId);
  const { run } = getExecution(app, user, executionId);
  return (
    <BugForm project={project} access={access} input={input} cancel={executionCaseUrl(project.id, run.id, executionId, caseId)} />
  );
});
