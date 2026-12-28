import { forbidden } from 'next/navigation';

import { ProjectForm } from '@/app/projects/shared.tsx';
import { can } from '@/lib/domain/index.ts';
import { getProject } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'project.manage')) forbidden();
  return <ProjectForm project={project} />;
});
