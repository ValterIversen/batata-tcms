import type { User } from '../domain/index.ts';
import { toDate, type Db, type Row } from './db.ts';

// NewUser reúne os dados necessários para criar um usuário.
export interface NewUser {
  email: string;
  name: string;
  passwordHash: string;
  isRoot: boolean;
  mustChangePassword: boolean;
  locale: string;
  theme: string;
}

export const getUser = (db: Db, id: number): User => userFromRow(db.one('SELECT * FROM users WHERE id = ?', id));

// getUserWithHash devolve o usuário junto do hash da senha, usado apenas na
// autenticação, ou null quando o e-mail não tem conta.
export function getUserWithHash(db: Db, email: string): { user: User; hash: string } | null {
  const row = db.find('SELECT * FROM users WHERE lower(email) = lower(?)', email);
  return row ? { user: userFromRow(row), hash: row.password_hash } : null;
}

export const getUserHash = (db: Db, id: number): string => db.value('SELECT password_hash FROM users WHERE id = ?', id);

export const listUsers = (db: Db): User[] => db.all('SELECT * FROM users ORDER BY name COLLATE NOCASE').map(userFromRow);

export const createUser = (db: Db, user: NewUser, now: Date): User =>
  userFromRow(db.one(`
    INSERT INTO users (email, name, password_hash, is_root, must_change_password, locale, theme, active, created_at, updated_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
    RETURNING *`,
  user.email, user.name, user.passwordHash, user.isRoot, user.mustChangePassword, user.locale, user.theme, now, now));

export const updateUser = (
  db: Db, id: number, user: Pick<User, 'name' | 'email' | 'locale' | 'theme'>, now: Date,
): User =>
  userFromRow(db.one('UPDATE users SET name = ?, email = ?, locale = ?, theme = ?, updated_at = ? WHERE id = ? RETURNING *',
    user.name, user.email, user.locale, user.theme, now, id));

export const updateUserPassword = (db: Db, id: number, hash: string, mustChange: boolean, now: Date): void =>
  db.run('UPDATE users SET password_hash = ?, must_change_password = ?, updated_at = ? WHERE id = ?', hash, mustChange, now, id);

export const setUserActive = (db: Db, id: number, active: boolean, now: Date): void =>
  db.run('UPDATE users SET active = ?, updated_at = ? WHERE id = ?', active, now, id);

export const setUserTwoFactor = (db: Db, id: number, on: boolean, now: Date): void =>
  db.run('UPDATE users SET two_factor = ?, updated_at = ? WHERE id = ?', on, now, id);

// deleteUser nunca remove o Root.
export const deleteUser = (db: Db, id: number): void => db.run('DELETE FROM users WHERE id = ? AND is_root = 0', id);

export const userFromRow = (row: Row): User => ({
  id: row.id,
  email: row.email,
  name: row.name,
  isRoot: row.is_root !== 0,
  mustChangePassword: row.must_change_password !== 0,
  locale: row.locale,
  theme: row.theme,
  active: row.active !== 0,
  twoFactor: row.two_factor !== 0,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
  via: '',
});
