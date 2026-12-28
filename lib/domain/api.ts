// ApiToken é um token pessoal usado pelo pipeline de CI. O valor em si nunca é
// guardado: o banco tem apenas o hash e o prefixo, que serve para identificar o
// token na tela.
export interface ApiToken {
  id: number;
  userId: number;
  name: string;
  prefix: string;
  lastUsedAt: Date | null;
  revokedAt: Date | null;
  createdAt: Date;
}

// WebhookEvent é um acontecimento que dispara um webhook: uma execução
// encerrada ou um bug registrado.
export type WebhookEvent = 'execution.closed' | 'bug.created';

export const webhookEvents: WebhookEvent[] = ['execution.closed', 'bug.created'];

export const validWebhookEvent = (value: string): value is WebhookEvent =>
  (webhookEvents as string[]).includes(value);

// Webhook é um endereço avisado quando algo acontece no projeto.
export interface Webhook {
  id: number;
  projectId: number;
  url: string;
  secret: string;
  events: WebhookEvent[];
  active: boolean;
  lastStatus: number;
  lastError: string;
  lastSentAt: Date | null;
  createdAt: Date;
  updatedAt: Date;
}

// subscribes diz se o webhook quer ser avisado de um evento. Sem eventos
// escolhidos, ele recebe todos.
export const subscribes = (webhook: Webhook, event: WebhookEvent): boolean =>
  webhook.events.length === 0 || webhook.events.includes(event);

// encodeEvents guarda os eventos como uma lista separada por vírgula.
export const encodeEvents = (events: WebhookEvent[]): string => events.join(',');

// decodeEvents lê a lista guardada, descartando o que não for conhecido.
export const decodeEvents = (raw: string): WebhookEvent[] =>
  raw.split(',').map((part) => part.trim()).filter(validWebhookEvent);

// validWebhookUrl aceita apenas http e https, e recusa endereços vazios.
export const validWebhookUrl = (url: string): boolean => /^https?:\/\//i.test(url.trim());

// parseCaseKey extrai o número do caso a partir do identificador visível
// ("APP-12" → 12). Também aceita só o número, que é como alguns pipelines
// mandam. Devolve null quando não há número.
export function parseCaseKey(projectKey: string, value: string): number | null {
  value = value.trim();
  const prefix = `${projectKey.toUpperCase()}-`;
  if (value.toUpperCase().startsWith(prefix)) value = value.slice(prefix.length);
  if (!/^\d+$/.test(value)) return null;
  const seq = Number(value);
  return seq > 0 && Number.isSafeInteger(seq) ? seq : null;
}

// parseBugKey extrai o número do bug a partir do identificador visível
// ("APP-B7" → 7). Também aceita "B7" e "7".
export function parseBugKey(projectKey: string, value: string): number | null {
  value = value.trim().toUpperCase();
  const prefix = `${projectKey.toUpperCase()}-`;
  if (value.startsWith(prefix)) value = value.slice(prefix.length);
  if (value.startsWith('B')) value = value.slice(1);
  return parseCaseKey('', value);
}
