import { decodeEvents, encodeEvents, type ApiToken, type Webhook, type WebhookEvent } from '../domain/index.ts';
import { nullDate, toDate, type Db, type Row } from './db.ts';

// --- Tokens de API ---

export const createApiToken = (
  db: Db, userId: number, name: string, hash: string, prefix: string, now: Date,
): ApiToken =>
  tokenFromRow(db.one(`
    INSERT INTO api_tokens (user_id, name, token_hash, prefix, created_at)
    VALUES (?, ?, ?, ?, ?)
    RETURNING *`, userId, name, hash, prefix, now));

// apiTokenByHash encontra o token ativo correspondente ao hash recebido.
export const apiTokenByHash = (db: Db, hash: string): ApiToken =>
  tokenFromRow(db.one('SELECT * FROM api_tokens WHERE token_hash = ? AND revoked_at IS NULL', hash));

export const getApiToken = (db: Db, id: number): ApiToken =>
  tokenFromRow(db.one('SELECT * FROM api_tokens WHERE id = ?', id));

export const listApiTokens = (db: Db, userId: number): ApiToken[] =>
  db.all('SELECT * FROM api_tokens WHERE user_id = ? ORDER BY created_at DESC', userId).map(tokenFromRow);

// touchApiToken registra o último uso, para o usuário saber se o token está
// realmente em uso antes de revogá-lo.
export const touchApiToken = (db: Db, id: number, now: Date): void =>
  db.run('UPDATE api_tokens SET last_used_at = ? WHERE id = ?', now, id);

export const revokeApiToken = (db: Db, id: number, now: Date): void =>
  db.run('UPDATE api_tokens SET revoked_at = ? WHERE id = ?', now, id);

const tokenFromRow = (row: Row): ApiToken => ({
  id: row.id,
  userId: row.user_id,
  name: row.name,
  prefix: row.prefix,
  lastUsedAt: nullDate(row.last_used_at),
  revokedAt: nullDate(row.revoked_at),
  createdAt: toDate(row.created_at),
});

// --- Webhooks ---

export const getWebhook = (db: Db, id: number): Webhook =>
  webhookFromRow(db.one('SELECT * FROM webhooks WHERE id = ?', id));

export const listWebhooks = (db: Db, projectId: number, onlyActive = false): Webhook[] =>
  db.all(`SELECT * FROM webhooks WHERE project_id = ?${onlyActive ? ' AND active = 1' : ''} ORDER BY created_at`, projectId)
    .map(webhookFromRow);

export const createWebhook = (
  db: Db, projectId: number, url: string, secret: string, events: WebhookEvent[], now: Date,
): Webhook =>
  webhookFromRow(db.one(`
    INSERT INTO webhooks (project_id, url, secret, events, active, created_at, updated_at)
    VALUES (?, ?, ?, ?, 1, ?, ?)
    RETURNING *`, projectId, url, secret, encodeEvents(events), now, now));

export const updateWebhook = (
  db: Db, id: number, url: string, secret: string, events: WebhookEvent[], active: boolean, now: Date,
): Webhook =>
  webhookFromRow(db.one(`
    UPDATE webhooks SET url = ?, secret = ?, events = ?, active = ?, updated_at = ?
    WHERE id = ?
    RETURNING *`, url, secret, encodeEvents(events), active, now, id));

export const deleteWebhook = (db: Db, id: number): void => db.run('DELETE FROM webhooks WHERE id = ?', id);

// recordWebhookDelivery guarda o resultado da última tentativa de entrega.
export const recordWebhookDelivery = (db: Db, id: number, status: number, error: string, now: Date): void =>
  db.run('UPDATE webhooks SET last_status = ?, last_error = ?, last_sent_at = ? WHERE id = ?', status || null, error, now, id);

const webhookFromRow = (row: Row): Webhook => ({
  id: row.id,
  projectId: row.project_id,
  url: row.url,
  secret: row.secret,
  events: decodeEvents(row.events),
  active: row.active !== 0,
  lastStatus: row.last_status ?? 0,
  lastError: row.last_error,
  lastSentAt: nullDate(row.last_sent_at),
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});
