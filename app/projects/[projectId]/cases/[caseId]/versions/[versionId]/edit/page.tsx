import { forbidden, notFound, redirect } from 'next/navigation';

import { CaseForm } from '@/app/projects/[projectId]/cases/shared.tsx';
import { can, isEditable } from '@/lib/domain/index.ts';
import { getCase, getProject, listSuitesFlat } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';
import { caseVersionUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'cases.manage')) forbidden();
  const saved = getCase(app, user, id('caseId'), id('versionId'));
  if (saved.case.projectId !== project.id) notFound();
  const { status, tags } = saved.version;
  // Uma versão congelada não abre no editor: a tela do caso explica e oferece o rascunho.
  if (!isEditable(status)) redirect(caseVersionUrl(project.id, saved.case.id, saved.version.id));
  return <CaseForm project={project} suites={listSuitesFlat(app, user, project.id)} saved={saved} suiteId={saved.case.suiteId} tags={tags} />;
});
