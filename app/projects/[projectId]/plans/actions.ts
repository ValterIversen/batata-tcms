'use server';

import * as service from '@/lib/service/index.ts';
import { action, orFlash, type ActionContext, type Done } from '@/lib/web/action.ts';
import { caseFilterFrom } from '@/lib/web/casefilter.ts';
import { planUrl, projectUrl } from '@/lib/web/urls.ts';

export const createPlan = action(({ app, user, form }, projectId: number) => {
  const plan = service.createTestPlan(app, user, projectId, form.text('name'), form.text('description'));
  return { to: planUrl(projectId, plan.id), flash: 'plans.created' };
});

export const updatePlan = action(({ app, user, form }, projectId: number, planId: number) => {
  service.updateTestPlan(app, user, planId, form.text('name'), form.text('description'), form.raw('active') !== '');
  return { to: planUrl(projectId, planId), flash: 'plans.updated' };
});

export const deletePlan = action(({ app, user }, projectId: number, planId: number) => {
  service.deleteTestPlan(app, user, planId);
  return { to: projectUrl(projectId, 'plans'), flash: 'plans.deleted' };
});

// addFiltered traz todos os casos que combinam com o filtro.
export const addFiltered = action(({ app, user, form }, projectId: number, planId: number) => {
  const added = service.addCasesToPlan(app, user, planId, caseFilterFrom((name) => form.text(name)));
  const to = planUrl(projectId, planId);
  return added > 0 ? { to, flash: 'runs.cases_added', count: added } : { to, error: 'picker.none' };
});

// planAction muda os casos do plano e volta para ele.
const planAction = <A extends number[]>(flash: string, run: (context: ActionContext, planId: number, ...args: A) => void) =>
  action((context, projectId: number, planId: number, ...args: A): Promise<Done> => orFlash(planUrl(projectId, planId), () => {
    run(context, planId, ...args);
    return { to: planUrl(projectId, planId), flash };
  }));

export const addCase = planAction('plans.case_added', ({ app, user, form }, planId) =>
  service.addCaseToPlan(app, user, planId, form.id('case_id')));

export const removeCase = planAction('plans.case_removed', ({ app, user }, planId, caseId: number) =>
  service.removeCaseFromPlan(app, user, planId, caseId));

// syncCase troca a versão fixada no plano pela última pronta.
export const syncCase = planAction('plans.synced', ({ app, user }, planId, caseId: number) =>
  service.addCaseToPlan(app, user, planId, caseId));
