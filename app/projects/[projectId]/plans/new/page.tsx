import { forbidden } from 'next/navigation';

import { PlanForm } from '@/app/projects/[projectId]/plans/shared.tsx';
import { can } from '@/lib/domain/index.ts';
import { getProject } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'plans.create')) forbidden();
  return <PlanForm projectId={project.id} />;
});
