'use server';

import * as service from '@/lib/service/index.ts';
import { invalid, nextPendingCase, validResultStatus, type ResultStatus } from '@/lib/domain/index.ts';
import { action, orFlash, type ActionContext, type Done } from '@/lib/web/action.ts';
import { caseFilterFrom } from '@/lib/web/casefilter.ts';
import type { Fields } from '@/lib/web/fields.ts';
import { executionCaseUrl, executionUrl, projectUrl, runUrl } from '@/lib/web/urls.ts';

const inputFrom = (form: Fields): service.RunInput => ({
  name: form.text('name'), description: form.text('description'), environment: form.text('environment'), build: form.text('build'),
  assigneeIds: form.ids('assignee_ids'),
});

export const createRun = action(({ app, user, form }, projectId: number) => {
  const run = service.createRun(app, user, projectId, inputFrom(form));
  return { to: runUrl(projectId, run.id), flash: 'runs.created' };
});

export const updateRun = action(({ app, user, form }, projectId: number, runId: number) => {
  service.updateRun(app, user, runId, inputFrom(form));
  return { to: runUrl(projectId, runId), flash: 'runs.updated' };
});

export const deleteRun = action(({ app, user }, projectId: number, runId: number) => orFlash(runUrl(projectId, runId), () => {
  service.deleteRun(app, user, runId);
  return { to: projectUrl(projectId, 'runs'), flash: 'runs.deleted' };
}));

// runAction muda a run e volta para ela.
const runAction = <A extends number[]>(flash: string, run: (context: ActionContext, runId: number, ...args: A) => void) =>
  action((context, projectId: number, runId: number, ...args: A): Promise<Done> => orFlash(runUrl(projectId, runId), () => {
    run(context, runId, ...args);
    return { to: runUrl(projectId, runId), flash };
  }));

export const archiveRun = runAction('runs.archived_ok', ({ app, user }, runId) => service.setRunArchived(app, user, runId, true));

export const restoreRun = runAction('runs.restored_ok', ({ app, user }, runId) => service.setRunArchived(app, user, runId, false));

export const addCase = runAction('runs.case_added', ({ app, user, form }, runId) => service.addCaseToRun(app, user, runId, form.id('case_id')));

export const removeCase = runAction('runs.case_removed', ({ app, user }, runId, caseId: number) =>
  service.removeCaseFromRun(app, user, runId, caseId));

// addPlan traz todos os casos de um plano de uma vez.
export const addPlan = action(({ app, user, form }, projectId: number, runId: number) => {
  const added = service.addPlanToRun(app, user, runId, form.id('plan_id'));
  return { to: runUrl(projectId, runId), flash: 'runs.cases_added', count: added };
});

export const addFiltered = action(({ app, user, form }, projectId: number, runId: number) => {
  const added = service.addCasesToRun(app, user, runId, caseFilterFrom((name) => form.text(name)));
  const to = runUrl(projectId, runId);
  return added > 0 ? { to, flash: 'runs.cases_added', count: added } : { to, error: 'picker.none' };
});

// startExecution abre uma execução e já leva para a tela dela.
export const startExecution = action(({ app, user, form }, projectId: number, runId: number) => orFlash(runUrl(projectId, runId), () => ({
  to: executionUrl(projectId, runId, service.startExecution(app, user, runId, form.text('build')).id),
})));

export const closeExecution = action(({ app, user }, projectId: number, runId: number, executionId: number) => {
  const to = executionUrl(projectId, runId, executionId);
  return orFlash(to, () => {
    service.closeExecution(app, user, executionId);
    return { to, flash: 'exec.closed_ok' };
  });
});

// recordResult grava o resultado de um caso e avança para o próximo pendente, que é como
// trabalha quem executa em sequência.
export const recordResult = action(({ app, user, form }, projectId: number, runId: number, executionId: number, caseId: number) =>
  orFlash(executionCaseUrl(projectId, runId, executionId, caseId), () => {
    service.recordResult(app, user, executionId, caseId, {
      status: form.text('status') as ResultStatus,
      comment: form.raw('comment'),
      steps: form.all('step_status').flatMap((status, position) => (validResultStatus(status) ? [{ position, status }] : [])),
    });
    const { results } = service.getExecution(app, user, executionId);
    const next = nextPendingCase(results, caseId, user.id) || caseId;
    return { to: executionCaseUrl(projectId, runId, executionId, next), flash: 'exec.recorded' };
  }));

export const assignResult = action(({ app, user, form }, projectId: number, runId: number, executionId: number, caseId: number) => {
  const to = executionCaseUrl(projectId, runId, executionId, caseId);
  return orFlash(to, () => {
    service.assignResult(app, user, executionId, caseId, form.id('assignee_id') || null);
    return { to, flash: 'exec.recorded' };
  });
});

// attachToResult guarda uma evidência: print, vídeo ou log.
export const attachToResult = action(({ app, user, form }, projectId: number, runId: number, executionId: number, caseId: number) => {
  const to = executionCaseUrl(projectId, runId, executionId, caseId);
  return orFlash(to, async () => {
    const [file] = form.uploads('file');
    if (!file) throw invalid('file', 'err.required');
    await service.attachToResult(app, user, executionId, caseId, file);
    return { to, flash: 'exec.attached' };
  });
});
