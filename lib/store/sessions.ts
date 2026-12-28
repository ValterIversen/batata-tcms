import type { User } from '../domain/index.ts';
import { toDate, type Db } from './db.ts';
import { getUser, userFromRow } from './users.ts';

export const createSession = (
  db: Db, session: { id: string; userId: number; expiresAt: Date; ip: string; userAgent: string }, now: Date,
): void =>
  db.run('INSERT INTO sessions (id, user_id, created_at, expires_at, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?)',
    session.id, session.userId, now, session.expiresAt, session.ip, session.userAgent);

// sessionUser devolve o usuário dono de uma sessão ainda válida, ou null.
export function sessionUser(db: Db, sessionId: string, now: Date): User | null {
  const row = db.find('SELECT u.* FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.id = ? AND s.expires_at > ?', sessionId, now);
  return row ? userFromRow(row) : null;
}

export const deleteSession = (db: Db, id: string): void => db.run('DELETE FROM sessions WHERE id = ?', id);

// deleteUserSessions derruba as sessões de um usuário e as entradas que ainda
// esperam o código, usado ao trocar a senha ou desativar a conta.
export function deleteUserSessions(db: Db, userId: number): void {
  deleteUserLoginCodes(db, userId);
  db.run('DELETE FROM sessions WHERE user_id = ?', userId);
}

export const deleteExpiredSessions = (db: Db, now: Date): void => db.run('DELETE FROM sessions WHERE expires_at <= ?', now);

// takeLoginAttempt registra uma tentativa de entrar e devolve o id dela, ou null
// quando a conta já fez limit tentativas desde o instante informado. Contar e
// gravar em um comando só impede que várias requisições ao mesmo tempo passem
// juntas pelo limite.
export function takeLoginAttempt(db: Db, email: string, ip: string, now: Date, since: Date, limit: number): number | null {
  const row = db.find(`
    INSERT INTO login_attempts (email, ip, at)
    SELECT :email, :ip, :now
    WHERE (SELECT COUNT(*) FROM login_attempts WHERE lower(email) = lower(:email) AND at > :since) < :limit
    RETURNING id`, { email, ip, now, since, limit });
  return row ? row.id : null;
}

export const deleteLoginAttempt = (db: Db, id: number): void => db.run('DELETE FROM login_attempts WHERE id = ?', id);

export const clearLoginAttempts = (db: Db, email: string): void =>
  db.run('DELETE FROM login_attempts WHERE lower(email) = lower(?)', email);

export const deleteOldLoginAttempts = (db: Db, before: Date): void => db.run('DELETE FROM login_attempts WHERE at <= ?', before);

// --- Recuperação de senha ---

export const createPasswordReset = (db: Db, tokenHash: string, userId: number, expiresAt: Date, now: Date): void =>
  db.run('INSERT INTO password_resets (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)', tokenHash, userId, expiresAt, now);

// passwordResetUser devolve a conta dona de um pedido ainda válido, ou null.
export function passwordResetUser(db: Db, tokenHash: string, now: Date): User | null {
  const row = db.find('SELECT user_id FROM password_resets WHERE token_hash = ? AND expires_at > ?', tokenHash, now);
  return row ? getUser(db, row.user_id) : null;
}

export const countRecentPasswordResets = (db: Db, userId: number, since: Date): number =>
  db.value('SELECT COUNT(*) FROM password_resets WHERE user_id = ? AND created_at > ?', userId, since);

export const deleteUserPasswordResets = (db: Db, userId: number): void =>
  db.run('DELETE FROM password_resets WHERE user_id = ?', userId);

export const deleteExpiredPasswordResets = (db: Db, now: Date): void =>
  db.run('DELETE FROM password_resets WHERE expires_at <= ?', now);

// --- Confirmação em duas etapas ---

// LoginCode é um código enviado por e-mail, à espera de ser digitado. purpose diz
// para que ele serve: entrar ou ligar a segunda etapa.
export interface LoginCode {
  userId: number;
  purpose: 'login' | 'enable';
  codeHash: string;
  createdAt: Date;
}

export const createLoginCode = (db: Db, tokenHash: string, code: LoginCode, expiresAt: Date): void =>
  db.run('INSERT INTO login_codes (token_hash, user_id, purpose, code_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)',
    tokenHash, code.userId, code.purpose, code.codeHash, expiresAt, code.createdAt);

// getLoginCode devolve um código que ainda não venceu, ou null.
export function getLoginCode(db: Db, tokenHash: string, now: Date): LoginCode | null {
  const row = db.find('SELECT * FROM login_codes WHERE token_hash = ? AND expires_at > ?', tokenHash, now);
  return row ? { userId: row.user_id, purpose: row.purpose, codeHash: row.code_hash, createdAt: toDate(row.created_at) } : null;
}

export const countRecentLoginCodes = (db: Db, userId: number, since: Date): number =>
  db.value('SELECT COUNT(*) FROM login_codes WHERE user_id = ? AND created_at > ?', userId, since);

export const deleteLoginCode = (db: Db, tokenHash: string): void => db.run('DELETE FROM login_codes WHERE token_hash = ?', tokenHash);

export const deleteUserLoginCodes = (db: Db, userId: number): void => db.run('DELETE FROM login_codes WHERE user_id = ?', userId);

export const deleteOldLoginCodes = (db: Db, before: Date): void => db.run('DELETE FROM login_codes WHERE created_at <= ?', before);
