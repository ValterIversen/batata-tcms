import type { TestAccount } from '../domain/index.ts';
import { toDate, type Db, type Row } from './db.ts';

export type NewAccount = Pick<TestAccount, 'name' | 'login' | 'password' | 'environment' | 'notes'>;

// listTestAccounts devolve as contas do projeto com a contagem de casos que usam
// cada uma.
export const listTestAccounts = (db: Db, projectId: number): TestAccount[] =>
  db.all(`
    SELECT a.*, (
      SELECT COUNT(DISTINCT v.case_id)
      FROM case_accounts ca
      JOIN case_versions v ON v.id = ca.version_id
      WHERE ca.account_id = a.id
    ) AS case_count
    FROM test_accounts a
    WHERE a.project_id = ?
    ORDER BY a.name COLLATE NOCASE`, projectId).map(accountFromRow);

export const getTestAccount = (db: Db, id: number): TestAccount =>
  accountFromRow(db.one('SELECT * FROM test_accounts WHERE id = ?', id));

export const createTestAccount = (db: Db, projectId: number, account: NewAccount, now: Date): TestAccount =>
  accountFromRow(db.one(`
    INSERT INTO test_accounts (project_id, name, login, password, environment, notes, created_at, updated_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    RETURNING *`,
  projectId, account.name, account.login, account.password, account.environment, account.notes, now, now));

export const updateTestAccount = (db: Db, id: number, account: NewAccount, now: Date): TestAccount =>
  accountFromRow(db.one(`
    UPDATE test_accounts SET name = ?, login = ?, password = ?, environment = ?, notes = ?, updated_at = ?
    WHERE id = ?
    RETURNING *`,
  account.name, account.login, account.password, account.environment, account.notes, now, id));

export const deleteTestAccount = (db: Db, id: number): void => db.run('DELETE FROM test_accounts WHERE id = ?', id);

export const listVersionAccounts = (db: Db, versionId: number): TestAccount[] =>
  db.all(`
    SELECT a.*
    FROM case_accounts ca
    JOIN test_accounts a ON a.id = ca.account_id
    WHERE ca.version_id = ?
    ORDER BY a.name COLLATE NOCASE`, versionId).map(accountFromRow);

const accountFromRow = (row: Row): TestAccount => ({
  id: row.id,
  projectId: row.project_id,
  name: row.name,
  login: row.login,
  password: row.password,
  environment: row.environment,
  notes: row.notes,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
  caseCount: row.case_count ?? 0,
});
