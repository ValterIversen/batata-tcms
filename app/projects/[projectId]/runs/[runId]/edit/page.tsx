import { forbidden, notFound } from 'next/navigation';

import { RunForm } from '@/app/projects/[projectId]/runs/shared.tsx';
import { can } from '@/lib/domain/index.ts';
import { getRun } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { run, access } = getRun(app, user, id('runId'));
  if (run.projectId !== id('projectId')) notFound();
  if (!can(access, 'runs.execute')) forbidden();
  return <RunForm projectId={run.projectId} run={run} />;
});
