'use server';

import { isRule, setup } from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';
import { startSession } from '@/lib/web/session.ts';

export const setupOrganization = action(async ({ app, form }) => {
  let user;
  try {
    user = await setup(app, {
      name: form.text('org_name'),
      colorPrimary: form.text('color_primary'),
      colorSecondary: form.text('color_secondary'),
      colorAccent: form.text('color_accent'),
      locale: form.text('locale'),
      logo: await form.logo(),
      rootName: form.text('root_name'),
      rootEmail: form.text('root_email'),
      rootPassword: form.raw('root_password'),
    });
  } catch (error) {
    if (isRule(error, 'already_setup')) return { to: '/' };
    throw error;
  }
  // Já entra logado: a organização acabou de ser criada por esta pessoa.
  await startSession(user);
  return { to: '/', flash: 'setup.done' };
}, { setup: true });
