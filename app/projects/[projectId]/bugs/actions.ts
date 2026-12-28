'use server';

import * as service from '@/lib/service/index.ts';
import { action, orFlash, type ActionContext, type Done } from '@/lib/web/action.ts';
import type { Fields } from '@/lib/web/fields.ts';
import { bugUrl, projectUrl } from '@/lib/web/urls.ts';

const inputFrom = (form: Fields): service.BugInput => ({
  title: form.text('title'), description: form.text('description'), steps: form.text('steps'), actual: form.text('actual'),
  expected: form.text('expected'), severity: form.text('severity'), status: form.text('status'), environment: form.text('environment'),
  externalLink: form.text('external_link'), foundVersion: form.text('found_version'), fixedVersion: form.text('fixed_version'),
  tags: form.text('tags'), assigneeId: form.id('assignee_id'), caseId: form.id('case_id'), executionId: form.id('execution_id'),
});

// attach guarda no bug todos os arquivos enviados em um campo.
const attach = ({ app, user, form }: ActionContext, projectId: number, bugId: number, field: string, flash: string): Promise<Done> =>
  orFlash(bugUrl(projectId, bugId), async () => {
    for (const file of form.uploads(field)) await service.attachToBug(app, user, bugId, file);
    return { to: bugUrl(projectId, bugId), flash };
  });

export const createBug = action((context, projectId: number) => {
  const { app, user, form } = context;
  const bug = service.createBug(app, user, projectId, inputFrom(form));
  // O bug já existe: uma evidência recusada vira aviso, e dá para anexar de novo na tela
  // dele.
  return attach(context, projectId, bug.id, 'files', 'bugs.created');
});

export const updateBug = action(({ app, user, form }, projectId: number, bugId: number) => {
  service.updateBug(app, user, bugId, inputFrom(form));
  return { to: bugUrl(projectId, bugId), flash: 'bugs.updated' };
});

// changeStatus leva o bug à próxima situação, com um clique.
export const changeStatus = action(({ app, user, form }, projectId: number, bugId: number) => orFlash(bugUrl(projectId, bugId), () => {
  service.changeBugStatus(app, user, bugId, form.text('status'), form.text('fixed_version'), form.text('note'));
  return { to: bugUrl(projectId, bugId), flash: 'bugs.updated' };
}));

export const deleteBug = action(({ app, user }, projectId: number, bugId: number) => {
  service.deleteBug(app, user, bugId);
  return { to: projectUrl(projectId, 'bugs'), flash: 'bugs.deleted' };
});

export const attachToBug = action((context, projectId: number, bugId: number) => attach(context, projectId, bugId, 'file', 'exec.attached'));
