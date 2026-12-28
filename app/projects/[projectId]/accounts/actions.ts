'use server';

import * as service from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';
import { projectUrl } from '@/lib/web/urls.ts';

// saveAccount cria a conta, com id zero, ou altera a que já existe.
export const saveAccount = action(({ app, user, form }, projectId: number, accountId: number) => {
  const input = {
    name: form.text('name'), login: form.text('login'), environment: form.text('environment'), notes: form.text('notes'),
    // Espaço pode fazer parte da senha.
    password: form.raw('password'),
  };
  if (accountId) service.updateTestAccount(app, user, projectId, accountId, input);
  else service.createTestAccount(app, user, projectId, input);
  return { to: projectUrl(projectId, 'accounts'), flash: 'accounts.saved' };
});

export const deleteAccount = action(({ app, user }, projectId: number, accountId: number) => {
  service.deleteTestAccount(app, user, projectId, accountId);
  return { to: projectUrl(projectId, 'accounts'), flash: 'accounts.deleted' };
});
