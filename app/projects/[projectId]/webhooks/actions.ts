'use server';

import * as service from '@/lib/service/index.ts';
import { validWebhookEvent } from '@/lib/domain/index.ts';
import { action, orFlash } from '@/lib/web/action.ts';
import type { Fields } from '@/lib/web/fields.ts';
import { projectUrl } from '@/lib/web/urls.ts';

const inputFrom = (form: Fields): service.WebhookInput => ({
  url: form.text('url'), secret: form.text('secret'), events: form.all('events').filter(validWebhookEvent),
});

export const createWebhook = action(({ app, user, form }, projectId: number) => {
  service.createWebhook(app, user, projectId, inputFrom(form));
  return { to: projectUrl(projectId, 'webhooks'), flash: 'webhooks.created' };
});

export const updateWebhook = action(({ app, user, form }, projectId: number, webhookId: number) =>
  orFlash(projectUrl(projectId, 'webhooks'), () => {
    service.updateWebhook(app, user, webhookId, inputFrom(form), form.raw('active') !== '');
    return { to: projectUrl(projectId, 'webhooks'), flash: 'webhooks.updated' };
  }));

export const deleteWebhook = action(({ app, user }, projectId: number, webhookId: number) => {
  service.deleteWebhook(app, user, webhookId);
  return { to: projectUrl(projectId, 'webhooks'), flash: 'webhooks.deleted' };
});
