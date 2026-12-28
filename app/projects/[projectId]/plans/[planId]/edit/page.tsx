import { forbidden, notFound } from 'next/navigation';

import { PlanForm } from '@/app/projects/[projectId]/plans/shared.tsx';
import { canEditPlan } from '@/lib/domain/index.ts';
import { getTestPlan } from '@/lib/service/index.ts';
import { page } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { plan, access } = getTestPlan(app, user, id('planId'));
  if (plan.projectId !== id('projectId')) notFound();
  if (!canEditPlan(access, plan, user.id)) forbidden();
  return <PlanForm projectId={plan.projectId} plan={plan} />;
});
