import assert from 'node:assert/strict';
import { DatabaseSync } from 'node:sqlite';
import { test } from 'node:test';

import { hashToken } from '../../lib/auth.ts';
import { encodePermissions, initialProfiles } from '../../lib/domain/index.ts';
import { Db, getUser, migrate, sessionUser, setUserTwoFactor, twoFactorInUse } from '../../lib/store/index.ts';

// upgrade cria um banco em uma versão antiga, com os dados de quem já usava o Batata,
// e o atualiza até a última.
function upgrade(version: number, data: string): Db {
  const raw = new DatabaseSync(':memory:');
  raw.exec('PRAGMA foreign_keys = ON');
  const db = new Db(raw);
  migrate(db, version);
  db.exec(data);
  migrate(db);
  return db;
}

const users = (...names: string[]) => names.map((name, i) => `
  INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES (${i + 1}, '${name}', '${name}@batata.test', 'x', 1, 1);`).join('');
const project = "INSERT INTO projects (id, key, name, created_at, updated_at) VALUES (1, 'APP', 'Aplicativo', 1, 1);";
const suite = "INSERT INTO suites (id, project_id, name, position, created_at, updated_at) VALUES (1, 1, 'Login', 0, 1, 1);";
const testCase = 'INSERT INTO test_cases (id, project_id, suite_id, seq, created_at, updated_at) VALUES (1, 1, 1, 1, 1, 1);';

// A migração precisa completar o que os bugs e as execuções antigos não tinham.
test('8: bugs e execuções ganham versão, tags e histórico', () => {
  const db = upgrade(7, `${users('Ana')}${project}${suite}${testCase}
    INSERT INTO case_versions (id, case_id, version, status, title, priority, created_at, updated_at) VALUES
      (1, 1, 1, 'ready', 'Entrar', 'high', 1, 1), (2, 1, 2, 'ready', 'Entrar', 'high', 1, 1);
    INSERT INTO case_tags (version_id, tag) VALUES (1, 'antiga'), (2, 'login');
    INSERT INTO runs (id, project_id, name, build, created_at, updated_at) VALUES (1, 1, 'Sprint 1', '3.2.0', 1, 1);
    INSERT INTO executions (id, run_id, number, status, created_at, updated_at) VALUES (1, 1, 1, 'open', 1, 1);
    INSERT INTO bugs (id, project_id, seq, title, severity, status, case_id, execution_id, reporter_id, created_at, updated_at) VALUES
      (1, 1, 1, 'Erro 500', 'high', 'closed', 1, 1, 1, 10, 90), (2, 1, 2, 'Solto', 'low', 'open', NULL, NULL, 1, 20, 20);`);
  for (const [query, want] of [
    ['SELECT build FROM executions WHERE id = 1', '3.2.0'],
    ['SELECT found_version FROM bugs WHERE id = 1', '3.2.0'],
    ['SELECT found_version FROM bugs WHERE id = 2', ''],
    ['SELECT group_concat(tag) FROM bug_tags WHERE bug_id = 1', 'login'],
    ['SELECT count(*) FROM bug_tags WHERE bug_id = 2', 0],
    ["SELECT group_concat(from_status || '>' || to_status || '@' || created_at) FROM bug_events WHERE bug_id = 1", '>open@10,open>closed@90'],
    ["SELECT group_concat(from_status || '>' || to_status) FROM bug_events WHERE bug_id = 2", '>open'],
  ] as const) assert.equal(db.value(query), want, query);
});

// A tabela de anexos é refeita: as evidências precisam continuar com o mesmo id,
// porque os bugs apontam para elas.
test('9: os anexos continuam no lugar', () => {
  const db = upgrade(8, `INSERT INTO attachments (id, owner_type, owner_id, filename, size, storage_key, created_at) VALUES
    (3, 'bug', 1, 'tela.png', 10, 'aa/1', 5), (7, 'result', 2, 'log.txt', 20, 'bb/2', 6)`);
  assert.equal(db.value("SELECT group_concat(id || ':' || owner_type || ':' || storage_key) FROM attachments"), '3:bug:aa/1,7:result:bb/2');
  db.exec("INSERT INTO attachments (owner_type, owner_id, filename, storage_key, created_at) VALUES ('doc', 1, 'a.png', 'cc/3', 7)");
});

test('10: as versões já publicadas viram correções de texto', () => {
  const db = upgrade(9, `${project}
    INSERT INTO doc_pages (id, project_id, title, body, version, created_at, updated_at) VALUES (1, 1, 'Cupom', 'RN-01 x', 1, 1, 1);
    INSERT INTO doc_versions (page_id, number, title, body, note, created_at) VALUES (1, 1, 'Cupom', 'RN-01 x', 'Primeira', 1);`);
  assert.deepEqual({ ...db.one('SELECT behavior, system_version, note FROM doc_versions') }, { behavior: 0, system_version: '', note: 'Primeira' });
});

// O registro nasce com as tags em uso, sem repetir, e recebe cada tag nova sozinho.
test('11: o registro de tags', () => {
  const db = upgrade(10, `${project}${suite}${testCase}
    INSERT INTO projects (id, key, name, created_at, updated_at) VALUES (2, 'ADM', 'Admin', 1, 1);
    INSERT INTO case_versions (id, case_id, version, status, title, priority, created_at, updated_at) VALUES (1, 1, 1, 'ready', 'Entrar', 'high', 1, 1);
    INSERT INTO case_tags (version_id, tag) VALUES (1, 'login'), (1, 'smoke');
    INSERT INTO bugs (id, project_id, seq, title, severity, status, created_at, updated_at) VALUES
      (1, 1, 1, 'Erro 500', 'high', 'open', 1, 1), (2, 2, 1, 'Outro projeto', 'low', 'open', 1, 1);
    INSERT INTO bug_tags (bug_id, tag) VALUES (1, 'login'), (2, 'login');
    INSERT INTO doc_pages (id, project_id, title, created_at, updated_at) VALUES (1, 1, 'Cupom', 1, 1);
    INSERT INTO doc_tags (page_id, tag) VALUES (1, 'cupom');`);
  const registry = () => db.all('SELECT project_id, name FROM tags ORDER BY project_id, name').map((row) => `${row.project_id}:${row.name}`).join();
  assert.equal(registry(), '1:cupom,1:login,1:smoke,2:login');
  db.exec(`
    INSERT INTO case_tags (version_id, tag) VALUES (1, 'checkout');
    INSERT INTO bug_tags (bug_id, tag) VALUES (2, 'painel');
    INSERT INTO doc_tags (page_id, tag) VALUES (1, 'login');`);
  assert.equal(registry(), '1:checkout,1:cupom,1:login,1:smoke,2:login,2:painel');
});

// Admin, Membro e Leitor viram o perfil mais parecido com o que cada um podia fazer.
test('13: os papéis viram perfis', () => {
  const installation = (locale: string, members: string) => upgrade(12, `${users('Ana', 'Bia', 'Caio')}${project}
    INSERT INTO organization (id, name, default_locale, created_at, updated_at) VALUES (1, 'Loja', '${locale}', 1, 1);
    INSERT INTO test_plans (id, project_id, name, created_at, updated_at) VALUES (1, 1, 'Regressivo', 1, 1);
    INSERT INTO project_members (project_id, user_id, role, created_at) VALUES ${members};`);
  const profiles = (db: Db) => db.all('SELECT name, permissions FROM profiles ORDER BY id');

  const db = installation('pt-BR', "(1, 1, 'admin', 5), (1, 2, 'member', 6), (1, 3, 'viewer', 7)");
  assert.deepEqual(profiles(db).map((row) => row.name), ['Dev', 'PO', 'QA', 'Gestor', 'Leitor']);
  assert.deepEqual(
    db.all('SELECT p.name, m.created_at AS at FROM project_members m JOIN profiles p ON p.id = m.profile_id ORDER BY m.user_id').map((row) => [row.name, row.at]),
    [['Gestor', 5], ['QA', 6], ['Leitor', 7]],
  );
  assert.equal(db.value('SELECT created_by FROM test_plans'), null);
  // Quem atualiza recebe os mesmos perfis de uma instalação nova.
  assert.deepEqual(
    profiles(db).slice(0, 4).map((row) => ({ ...row })),
    initialProfiles('Gestor').map(({ name, permissions }) => ({ name, permissions: encodePermissions(permissions) })),
  );
  // Em inglês muda o nome do gestor, e sem leitores o quinto perfil não aparece.
  assert.deepEqual(profiles(installation('en', "(1, 1, 'admin', 5)")).map((row) => row.name), ['Dev', 'PO', 'QA', 'Manager']);
});

test('14: a segunda etapa começa desligada', () => {
  const db = upgrade(13, `${users('Ana')} INSERT INTO organization (id, name, created_at, updated_at) VALUES (1, 'Batata QA', 1, 1);`);
  assert.ok(!getUser(db, 1).twoFactor && !twoFactorInUse(db));
  setUserTwoFactor(db, 1, true, new Date());
  assert.ok(twoFactorInUse(db));
});

// Quem estava com o sistema aberto continua dentro, e o banco deixa de guardar o que
// abre a sessão.
test('15: as sessões viram resumos', () => {
  const db = upgrade(14, `${users('Ana')}
    INSERT INTO sessions (id, user_id, created_at, expires_at) VALUES ('primeira', 1, 1, 100), ('segunda', 1, 1, 100);`);
  for (const id of ['primeira', 'segunda']) {
    assert.equal(sessionUser(db, hashToken(id), new Date(50_000))?.id, 1);
    assert.equal(sessionUser(db, id, new Date(50_000)), null);
  }
});

test('migrar de novo não faz nada', () => {
  const db = upgrade(15, '');
  const count = db.value('SELECT count(*) FROM goose_db_version');
  migrate(db);
  assert.equal(db.value('SELECT count(*) FROM goose_db_version'), count);
});
