import { forbidden } from 'next/navigation';

import { RunForm } from '@/app/projects/[projectId]/runs/shared.tsx';
import { can } from '@/lib/domain/index.ts';
import { getProject } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'runs.execute')) forbidden();
  return <RunForm projectId={project.id} />;
});
