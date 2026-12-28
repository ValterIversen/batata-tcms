import { forbidden } from 'next/navigation';

import { ProjectForm } from '@/app/projects/shared.tsx';
import { page } from '@/lib/web/page.ts';

export default page(({ canCreateProjects }) => {
  if (!canCreateProjects) forbidden();
  return <ProjectForm />;
});
