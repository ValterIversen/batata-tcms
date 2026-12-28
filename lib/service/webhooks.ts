import { createHmac } from 'node:crypto';

import { invalid, subscribes, validWebhookUrl, type User, type Webhook, type WebhookEvent } from '../domain/index.ts';
import type { Translate } from '../i18n/index.ts';
import * as store from '../store/index.ts';
import { link, orgTranslator, requirePermission, type App } from './app.ts';

// webhookTimeout limita cada entrega: um endpoint lento não pode acumular
// conexões.
const webhookTimeout = 10_000;

export interface WebhookInput {
  url: string;
  secret: string;
  events: WebhookEvent[];
}

function webhookUrl(raw: string): string {
  const url = raw.trim();
  if (!validWebhookUrl(url)) throw invalid('url', 'err.link');
  return url;
}

export function listWebhooks(app: App, actor: User, projectId: number): Webhook[] {
  // O segredo aparece na tela, então só quem gerencia o projeto vê a lista.
  requirePermission(app, actor, projectId, 'project.manage');
  return store.listWebhooks(app.db, projectId);
}

export function createWebhook(app: App, actor: User, projectId: number, input: WebhookInput): Webhook {
  requirePermission(app, actor, projectId, 'project.manage');
  return store.createWebhook(app.db, projectId, webhookUrl(input.url), input.secret.trim(), input.events, app.now());
}

export function updateWebhook(app: App, actor: User, webhookId: number, input: WebhookInput, active: boolean): Webhook {
  requirePermission(app, actor, store.getWebhook(app.db, webhookId).projectId, 'project.manage');
  return store.updateWebhook(app.db, webhookId, webhookUrl(input.url), input.secret.trim(), input.events, active, app.now());
}

export function deleteWebhook(app: App, actor: User, webhookId: number): void {
  requirePermission(app, actor, store.getWebhook(app.db, webhookId).projectId, 'project.manage');
  store.deleteWebhook(app.db, webhookId);
}

// notify dispara os webhooks de um projeto para um evento. O texto é o resumo
// legível, usado pelos aplicativos de conversa, e path é a tela do evento. A
// entrega roda em segundo plano: o usuário não espera por sistema de terceiro.
export function notify(
  app: App, projectId: number, event: WebhookEvent, text: (t: Translate) => string, path: string, data: Record<string, unknown>,
): void {
  if (!app.fetch) return;
  const hooks = store.listWebhooks(app.db, projectId, true).filter((hook) => subscribes(hook, event));
  if (hooks.length === 0) return;
  const message = text(orgTranslator(app));
  const url = link(app, path);
  for (const hook of hooks) {
    const content = chatMessage(hook.url, message, url) ?? {
      event,
      project_id: projectId,
      sent_at: app.now().toISOString().replace(/\.\d+Z$/, 'Z'),
      text: message,
      url,
      data,
    };
    deliver(app, hook, event, JSON.stringify(content))
      .catch((error) => app.log?.warn('falha ao registrar entrega de webhook', { erro: error, webhook: hook.id }));
  }
}

// chatMessage monta o corpo no formato de cada aplicativo de conversa, que recusa
// ou ignora o JSON genérico. Os títulos vêm do usuário, então as marcações que
// notificariam o canal inteiro são neutralizadas.
function chatMessage(hookUrl: string, message: string, link: string): Record<string, unknown> | null {
  const withLink = (text: string) => (link ? `${text}\n${link}` : text);
  switch (URL.parse(hookUrl)?.hostname) {
    case 'hooks.slack.com':
    case 'chat.googleapis.com':
      return { text: withLink(message.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')) };
    case 'discord.com':
    case 'discordapp.com':
      return { content: withLink(message), allowed_mentions: { parse: [] } };
    default:
      return null;
  }
}

async function deliver(app: App, hook: Webhook, event: WebhookEvent, body: string): Promise<void> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    'User-Agent': 'batata-tcms-webhook',
    'X-Batata-Event': event,
  };
  // A assinatura HMAC permite ao destino confirmar que a chamada veio daqui.
  if (hook.secret) headers['X-Batata-Signature'] = `sha256=${createHmac('sha256', hook.secret).update(body).digest('hex')}`;
  let status = 0;
  let message = '';
  try {
    const response = await app.fetch!(hook.url, { method: 'POST', headers, body, signal: AbortSignal.timeout(webhookTimeout) });
    await response.body?.cancel();
    status = response.status;
    if (status >= 400) message = `resposta ${status}`;
  } catch (error) {
    // O motivo de verdade, como a conexão recusada, vem na causa.
    const { cause } = error as Error;
    message = cause instanceof Error && cause.message ? cause.message : (error as Error).message;
  }
  store.recordWebhookDelivery(app.db, hook.id, status, message, app.now());
}
