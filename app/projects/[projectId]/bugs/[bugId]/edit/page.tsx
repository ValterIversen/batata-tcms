import { forbidden, notFound } from 'next/navigation';

import { BugForm } from '@/app/projects/[projectId]/bugs/shared.tsx';
import { canEditBug } from '@/lib/domain/index.ts';
import { getBug, getProject, inputFromBug } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';
import { bugUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id }) => {
  const { project } = getProject(app, user, id('projectId'));
  const { bug, access } = getBug(app, user, id('bugId'));
  if (bug.projectId !== project.id) notFound();
  if (!canEditBug(access, bug, user.id)) forbidden();
  return <BugForm project={project} access={access} bug={bug} input={inputFromBug(bug)} cancel={bugUrl(project.id, bug.id)} />;
});
