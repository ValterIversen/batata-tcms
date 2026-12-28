import {
  filtersByVersion,
  type CaseFilter, type CaseStatus, type CaseSummary, type CaseType, type CaseVersion, type Step, type TestCase,
} from '../domain/index.ts';
import { listVersionAccounts } from './accounts.ts';
import { nullDate, toDate, type Db, type Param, type Row } from './db.ts';
import { suiteTree } from './suites.ts';

// latestVersion seleciona a versão mais recente do caso c.
export const latestVersion = '(SELECT id FROM case_versions WHERE case_id = c.id ORDER BY version DESC LIMIT 1)';

// --- Tipos de caso de teste ---

export const listCaseTypes = (db: Db, onlyActive = false): CaseType[] =>
  db.all(`SELECT * FROM case_types ${onlyActive ? 'WHERE active = 1' : ''} ORDER BY name COLLATE NOCASE`).map(typeFromRow);

export const getCaseType = (db: Db, id: number): CaseType =>
  typeFromRow(db.one('SELECT * FROM case_types WHERE id = ?', id));

export const createCaseType = (db: Db, name: string, now: Date): CaseType =>
  typeFromRow(db.one('INSERT INTO case_types (name, active, created_at, updated_at) VALUES (?, 1, ?, ?) RETURNING *', name, now, now));

export const updateCaseType = (db: Db, id: number, name: string, active: boolean, now: Date): CaseType =>
  typeFromRow(db.one('UPDATE case_types SET name = ?, active = ?, updated_at = ? WHERE id = ? RETURNING *', name, active, now, id));

const typeFromRow = (row: Row): CaseType => ({ id: row.id, name: row.name, active: row.active !== 0 });

// --- Casos de teste ---

export const getTestCase = (db: Db, id: number): TestCase => caseFromRow(db.one('SELECT * FROM test_cases WHERE id = ?', id));

// caseBySeq encontra o caso pelo número visível dentro do projeto, que é como a
// API identifica os casos.
export const caseBySeq = (db: Db, projectId: number, seq: number): TestCase =>
  caseFromRow(db.one('SELECT * FROM test_cases WHERE project_id = ? AND seq = ?', projectId, seq));

// VersionContent é o que a pessoa escreve em uma versão do caso.
export interface VersionContent {
  title: string;
  description: string;
  preconditions: string;
  testData: string;
  priority: CaseVersion['priority'];
  typeId: number | null;
  automated: boolean;
  steps: Pick<Step, 'action' | 'expected'>[];
  tags: string[];
  accountIds: number[];
}

export type NewVersion = VersionContent & { status: CaseStatus; createdBy: number | null; via: string };

// createTestCase grava o caso e a sua primeira versão, em uma transação para o
// número do caso nunca ficar furado.
export function createTestCase(
  db: Db, projectId: number, suiteId: number, version: NewVersion, now: Date,
): { case: TestCase; version: CaseVersion } {
  return db.tx(() => {
    const testCase = caseFromRow(db.one(`
      INSERT INTO test_cases (project_id, suite_id, seq, position, created_at, updated_at)
      VALUES (?, ?, (SELECT COALESCE(MAX(seq), 0) + 1 FROM test_cases WHERE project_id = ?), ?, ?, ?)
      RETURNING *`, projectId, suiteId, projectId, nextCasePosition(db, suiteId), now, now));
    return { case: testCase, version: insertVersion(db, testCase.id, 1, version, now) };
  });
}

// createCaseVersion grava uma versão nova do caso, a cópia de uma versão pronta.
export function createCaseVersion(db: Db, caseId: number, version: NewVersion, now: Date): CaseVersion {
  return db.tx(() => {
    const number = db.value('SELECT COALESCE(MAX(version), 0) + 1 FROM case_versions WHERE case_id = ?', caseId);
    const created = insertVersion(db, caseId, number, version, now);
    touchCase(db, caseId, now);
    return created;
  });
}

// updateCaseVersion substitui o conteúdo de uma versão em rascunho, incluindo
// passos e tags.
export function updateCaseVersion(db: Db, versionId: number, version: VersionContent, now: Date): CaseVersion {
  return db.tx(() => {
    const caseId = db.value(`
      UPDATE case_versions SET
        title = ?, description = ?, preconditions = ?, test_data = ?, priority = ?, type_id = ?, automated = ?, updated_at = ?
      WHERE id = ?
      RETURNING case_id`,
    version.title, version.description, version.preconditions, version.testData, version.priority, version.typeId,
    version.automated, now, versionId);
    replaceContent(db, versionId, version);
    touchCase(db, caseId, now);
    return getCaseVersion(db, versionId);
  });
}

function insertVersion(db: Db, caseId: number, number: number, version: NewVersion, now: Date): CaseVersion {
  const id = db.value(`
    INSERT INTO case_versions (
      case_id, version, status, title, description, preconditions, test_data,
      priority, type_id, automated, created_by, via, created_at, updated_at
    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    RETURNING id`,
  caseId, number, version.status, version.title, version.description, version.preconditions, version.testData,
  version.priority, version.typeId, version.automated, version.createdBy, version.via, now, now);
  replaceContent(db, id, version);
  return getCaseVersion(db, id);
}

function replaceContent(db: Db, versionId: number, version: VersionContent): void {
  db.run('DELETE FROM case_steps WHERE version_id = ?', versionId);
  version.steps.forEach((step, position) => {
    db.run('INSERT INTO case_steps (version_id, position, action, expected) VALUES (?, ?, ?, ?)',
      versionId, position, step.action, step.expected);
  });
  db.run('DELETE FROM case_tags WHERE version_id = ?', versionId);
  for (const tag of version.tags) {
    db.run('INSERT INTO case_tags (version_id, tag) VALUES (?, ?) ON CONFLICT DO NOTHING', versionId, tag);
  }
  db.run('DELETE FROM case_accounts WHERE version_id = ?', versionId);
  for (const accountId of version.accountIds) {
    db.run('INSERT INTO case_accounts (version_id, account_id) VALUES (?, ?) ON CONFLICT DO NOTHING', versionId, accountId);
  }
}

const touchCase = (db: Db, id: number, now: Date): void => db.run('UPDATE test_cases SET updated_at = ? WHERE id = ?', now, id);

export const setCaseVersionStatus = (db: Db, versionId: number, status: CaseStatus, now: Date): void =>
  db.run('UPDATE case_versions SET status = ?, updated_at = ? WHERE id = ?', status, now, versionId);

const versionSelect = `
  SELECT v.*, COALESCE(t.name, '') AS type_name
  FROM case_versions v
  LEFT JOIN case_types t ON t.id = v.type_id`;

// getCaseVersion traz a versão já com passos, tags e contas.
export const getCaseVersion = (db: Db, id: number): CaseVersion => hydrate(db, db.one(`${versionSelect} WHERE v.id = ?`, id));

// listCaseVersions devolve as versões do caso, sem passos nem tags.
export const listCaseVersions = (db: Db, caseId: number): CaseVersion[] =>
  db.all(`${versionSelect} WHERE v.case_id = ? ORDER BY v.version DESC`, caseId).map(versionFromRow);

// latestCaseVersion é a versão de maior número. Com uma situação, só entre as
// que estão nela: a última pronta é a que entra em planos e runs, e o rascunho
// é o que está em edição.
export function latestCaseVersion(db: Db, caseId: number, status?: CaseStatus): CaseVersion | null {
  const row = db.find(`${versionSelect} WHERE v.case_id = :id AND (:status IS NULL OR v.status = :status) ORDER BY v.version DESC LIMIT 1`,
    { id: caseId, status });
  return row ? hydrate(db, row) : null;
}

function hydrate(db: Db, row: Row): CaseVersion {
  const version = versionFromRow(row);
  version.steps = db.all('SELECT position, action, expected FROM case_steps WHERE version_id = ? ORDER BY position', version.id)
    .map(({ position, action, expected }) => ({ position, action, expected }));
  version.tags = caseTags(db, version.id);
  version.accounts = listVersionAccounts(db, version.id);
  return version;
}

export const moveTestCase = (db: Db, id: number, suiteId: number, position: number, now: Date): void =>
  db.run('UPDATE test_cases SET suite_id = ?, position = ?, updated_at = ? WHERE id = ?', suiteId, position, now, id);

export const setTestCaseArchived = (db: Db, id: number, archivedAt: Date | null, now: Date): void =>
  db.run('UPDATE test_cases SET archived_at = ?, updated_at = ? WHERE id = ?', archivedAt, now, id);

export const deleteTestCase = (db: Db, id: number): void => db.run('DELETE FROM test_cases WHERE id = ?', id);

export const nextCasePosition = (db: Db, suiteId: number): number =>
  db.value('SELECT COALESCE(MAX(position), -1) + 1 FROM test_cases WHERE suite_id = ?', suiteId);

// caseTags lista as tags de uma versão.
export const caseTags = (db: Db, versionId: number): string[] =>
  db.all('SELECT tag FROM case_tags WHERE version_id = ? ORDER BY tag', versionId).map((row) => row.tag);

// checkCaseVersionDocs registra que a versão continua certa depois das mudanças
// no sistema registradas até agora.
export const checkCaseVersionDocs = (db: Db, versionId: number, now: Date): void =>
  db.run('UPDATE case_versions SET docs_checked_at = ? WHERE id = ?', now, versionId);

// caseHasResults diz se o caso já entrou em alguma execução.
export const caseHasResults = (db: Db, caseId: number): boolean =>
  db.value('SELECT EXISTS (SELECT 1 FROM execution_results WHERE case_id = ?)', caseId) === 1;

const summaryColumns = `
  SELECT c.id AS c_id, c.project_id, c.suite_id, c.seq, c.position, c.archived_at,
    c.created_at AS c_created_at, c.updated_at AS c_updated_at,
    v.*, COALESCE(t.name, '') AS type_name `;

// listCases devolve cada caso com a sua versão mais recente. As tags não vêm.
export function listCases(db: Db, projectId: number, filter: CaseFilter): CaseSummary[] {
  let sql: string;
  let params: Param[];
  if (filter.limit && !filtersByVersion(filter)) {
    // Sem filtro que olhe para a versão, a página é escolhida só no índice dos
    // casos, e a versão é buscada apenas para as linhas que aparecem. Do outro
    // jeito, pular até a última página leria a versão de todos os casos.
    const { where, params: values } = caseWhere(projectId, filter);
    sql = `${summaryColumns}
      FROM (SELECT c.id FROM test_cases c ${where} ORDER BY c.suite_id, c.position, c.seq LIMIT ? OFFSET ?) page
      JOIN test_cases c ON c.id = page.id
      JOIN case_versions v ON v.id = ${latestVersion}
      LEFT JOIN case_types t ON t.id = v.type_id
      ORDER BY c.suite_id, c.position, c.seq`;
    params = [...values, filter.limit, filter.offset ?? 0];
  } else {
    const { from, params: values } = caseFrom(projectId, filter);
    sql = `${summaryColumns} ${from} ORDER BY c.suite_id, c.position, c.seq`;
    params = values;
    if (filter.limit) {
      sql += ' LIMIT ? OFFSET ?';
      params.push(filter.limit, filter.offset ?? 0);
    }
  }
  return db.all(sql, ...params).map((row) => ({
    case: caseFromRow({ ...row, id: row.c_id, created_at: row.c_created_at, updated_at: row.c_updated_at }),
    version: versionFromRow(row),
  }));
}

// countCases conta os casos do filtro, ignorando a paginação.
export function countCases(db: Db, projectId: number, filter: CaseFilter): number {
  if (filtersByVersion({ ...filter, onlyReady: false })) {
    const { from, params } = caseFrom(projectId, filter);
    return db.value(`SELECT COUNT(*) ${from}`, ...params);
  }
  // Sem filtro sobre o conteúdo da versão, contar dispensa a junção com ela, que
  // é a parte cara em projetos grandes. "Só prontos" vira uma consulta ao índice
  // das versões.
  const { where, params } = caseWhere(projectId, filter);
  const ready = filter.onlyReady ? " AND EXISTS (SELECT 1 FROM case_versions WHERE case_id = c.id AND status = 'ready')" : '';
  return db.value(`SELECT COUNT(*) FROM test_cases c ${where}${ready}`, ...params);
}

// caseFrom escreve o FROM e o WHERE comuns à listagem e à contagem.
function caseFrom(projectId: number, filter: CaseFilter): { from: string; params: Param[] } {
  const { where, params } = caseWhere(projectId, filter);
  const ready = filter.onlyReady ? "AND status = 'ready'" : '';
  const from = `
    FROM test_cases c
    JOIN case_versions v ON v.id = (SELECT id FROM case_versions WHERE case_id = c.id ${ready} ORDER BY version DESC LIMIT 1)
    LEFT JOIN case_types t ON t.id = v.type_id
    ${where}`;
  return { from, params };
}

// caseWhere escreve o WHERE do filtro. As condições sobre a versão usam o
// apelido v, então só valem junto com o FROM de caseFrom.
function caseWhere(projectId: number, filter: CaseFilter): { where: string; params: Param[] } {
  const conditions = ['c.project_id = ?'];
  const params: Param[] = [projectId];
  const add = (condition: string, ...values: Param[]) => {
    conditions.push(condition);
    params.push(...values);
  };
  if (!filter.includeArchived) add('c.archived_at IS NULL');
  if (filter.suiteId) {
    add(filter.includeSubSuites ? `c.suite_id IN (${suiteTree} SELECT id FROM tree)` : 'c.suite_id = ?', filter.suiteId);
  }
  if (filter.excludeRunId) add('c.id NOT IN (SELECT case_id FROM run_cases WHERE run_id = ?)', filter.excludeRunId);
  if (filter.excludePlanId) add('c.id NOT IN (SELECT case_id FROM test_plan_items WHERE plan_id = ?)', filter.excludePlanId);
  if (filter.status) add('v.status = ?', filter.status);
  if (filter.priority) add('v.priority = ?', filter.priority);
  if (filter.typeId) add('v.type_id = ?', filter.typeId);
  if (filter.tag) add('EXISTS (SELECT 1 FROM case_tags ct WHERE ct.version_id = v.id AND ct.tag = ?)', filter.tag);
  const query = filter.query?.trim();
  if (query) {
    // Busca pelo título ou pelo número do caso (a pessoa digita "123", "#123" ou
    // "APP-123"). O LIKE do SQLite já ignora maiúsculas, e o número só entra na
    // conta quando o texto tem cara de número.
    const byTitle = "v.title LIKE '%' || ? || '%' ESCAPE '\\'";
    const ref = caseRef(query);
    if (ref) {
      add(`(${byTitle} OR (c.seq = ? AND ? IN ('', (SELECT upper(key) FROM projects WHERE id = ?))))`,
        escapeLike(query), ref.seq, ref.prefix, projectId);
    } else {
      add(byTitle, escapeLike(query));
    }
  }
  return { where: `WHERE ${conditions.join(' AND ')}`, params };
}

// escapeLike faz o % e o _ digitados valerem como texto no LIKE.
const escapeLike = (text: string): string => text.replace(/[\\%_]/g, '\\$&');

// caseRef lê o número de um caso digitado como "123", "#123" ou "APP-123",
// devolvendo a chave do projeto em maiúsculas (vazia quando não veio).
function caseRef(query: string): { prefix: string; seq: number } | null {
  const match = /^#?(?:(.+)-)?(\d+)$/.exec(query);
  if (!match) return null;
  const seq = Number(match[2]);
  return seq > 0 && Number.isSafeInteger(seq) ? { prefix: (match[1] ?? '').toUpperCase(), seq } : null;
}

const caseFromRow = (row: Row): TestCase => ({
  id: row.id,
  projectId: row.project_id,
  suiteId: row.suite_id,
  seq: row.seq,
  position: row.position,
  archived: row.archived_at !== null,
  archivedAt: nullDate(row.archived_at),
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});

const versionFromRow = (row: Row): CaseVersion => ({
  id: row.id,
  caseId: row.case_id,
  version: row.version,
  status: row.status,
  title: row.title,
  description: row.description,
  preconditions: row.preconditions,
  testData: row.test_data,
  priority: row.priority,
  typeId: row.type_id,
  typeName: row.type_name,
  automated: row.automated !== 0,
  createdBy: row.created_by,
  via: row.via,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
  docsCheckedAt: nullDate(row.docs_checked_at),
  steps: [],
  tags: [],
  accounts: [],
});
