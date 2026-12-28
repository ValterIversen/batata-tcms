'use server';

import * as service from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';

export const saveOrganization = action(async ({ app, user, form }) => {
  service.updateOrganization(app, user, {
    name: form.text('name'), colorPrimary: form.text('color_primary'), colorSecondary: form.text('color_secondary'),
    colorAccent: form.text('color_accent'), locale: form.text('locale'), logo: await form.logo(),
  });
  return { to: '/organization', flash: 'org.updated' };
}, { root: true });

export const requireTwoFactor = action(({ app, user, form }) => {
  const on = form.text('require') === '1';
  service.requireTwoFactor(app, user, on);
  return { to: '/organization', flash: on ? 'twofactor.org_enabled' : 'twofactor.org_released' };
}, { root: true });
