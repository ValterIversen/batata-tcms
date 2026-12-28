import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as service from '../../lib/service/index.ts';
import { getTestCase } from '../../lib/store/index.ts';
import { caseInput, fails, join, newMember, newProject, newViewer, readyCase, withRoot, withRun, withSuite } from '../helpers.ts';

test('o caso nasce como rascunho, com número do projeto', async () => {
  const { app, root, project, suite } = await withSuite();
  const { case: first, version } = service.createCase(app, root, project.id, suite.id, caseInput('Cadastrar cupom por valor'));
  assert.deepEqual([version.status, version.version, first.seq], ['draft', 1, 1]);
  assert.deepEqual([version.steps.length, version.tags.length], [2, 2]);
  assert.equal(service.createCase(app, root, project.id, suite.id, caseInput('Consultar cupom')).case.seq, 2);
  await fails(() => service.createCase(app, root, project.id, suite.id, caseInput('', { steps: [] })), {
    title: 'err.required', steps: 'err.steps_required',
  });
});

test('versão pronta não muda', async () => {
  const { app, root, project, suite } = await withSuite();
  const { case: testCase, version } = service.createCase(app, root, project.id, suite.id, caseInput('Cadastrar cupom'));
  service.updateCaseVersion(app, root, testCase.id, version.id, caseInput('Cadastrar cupom por valor'));
  service.markVersionReady(app, root, testCase.id, version.id);
  await fails(() => service.updateCaseVersion(app, root, testCase.id, version.id, caseInput('Outro')), 'version_locked');
  await fails(() => service.markVersionReady(app, root, testCase.id, version.id), 'version_locked');
});

// A versão informada precisa pertencer ao caso informado.
test('trocar os ids na URL não alcança a versão de outro caso', async () => {
  const { app, root, project, suite } = await withSuite();
  const first = service.createCase(app, root, project.id, suite.id, caseInput('Primeiro caso'));
  const second = service.createCase(app, root, project.id, suite.id, caseInput('Segundo caso'));
  const [caseId, versionId] = [second.case.id, first.version.id];
  await fails(() => service.updateCaseVersion(app, root, caseId, versionId, caseInput('Invasão')), 'not_found');
  await fails(() => service.markVersionReady(app, root, caseId, versionId), 'not_found');
  await fails(() => service.newDraftFrom(app, root, caseId, versionId), 'not_found');
  await fails(() => service.getCase(app, root, caseId, versionId), 'not_found');
  const { version } = service.getCase(app, root, first.case.id);
  assert.deepEqual([version.title, version.status], ['Primeiro caso', 'draft']);
});

test('nova versão copia a pronta e aposenta a anterior', async () => {
  const { app, root, suite } = await withSuite();
  const { case: testCase, version: v1 } = readyCase(app, root, suite, 'Cadastrar cupom');
  const v2 = service.newDraftFrom(app, root, testCase.id, v1.id);
  assert.deepEqual([v2.version, v2.status, v2.title, v2.steps.length, v2.tags.length], [2, 'draft', 'Cadastrar cupom', 2, 2]);
  assert.equal(service.newDraftFrom(app, root, testCase.id, v1.id).id, v2.id, 'reaproveita o rascunho aberto');
  service.markVersionReady(app, root, testCase.id, v2.id);
  const { history } = service.getCase(app, root, testCase.id);
  assert.deepEqual(history.map((version) => [version.version, version.status]), [[2, 'ready'], [1, 'obsolete']]);
});

test('Leitor lê, mas não edita', async () => {
  const { app, root, project, suite } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  await fails(() => service.createCase(app, viewer, project.id, suite.id, caseInput('Tentativa')), 'forbidden');
  await fails(() => service.createSuite(app, viewer, project.id, null, 'Tentativa'), 'forbidden');
  service.listCases(app, viewer, project.id);
});

test('filtros da lista de casos', async () => {
  const { app, root, project, suite } = await withSuite();
  const child = service.createSuite(app, root, project.id, suite.id, 'Desconto');
  service.createCase(app, root, project.id, suite.id, caseInput('Cadastrar cupom por valor'));
  const { case: ready } = readyCase(app, root, child, 'Consultar cupom por ID', { priority: 'low', tags: 'consulta' });
  const found = (filter: Parameters<typeof service.listCases>[3]) =>
    service.listCases(app, root, project.id, filter).map((item) => item.case.seq).sort();
  assert.deepEqual(found({}), [1, 2]);
  for (const filter of [
    { suiteId: child.id }, { status: 'ready' }, { priority: 'low' }, { tag: 'consulta' },
    { query: '2' }, { query: '#2' }, { query: 'APP-2' }, { query: 'app-2' },
  ] as const) assert.deepEqual(found(filter), [ready.seq], JSON.stringify(filter));
  assert.deepEqual(found({ query: 'valor' }), [1]);
});

test('arquivar, excluir e mover casos', async () => {
  const { app, root, project, suite } = await withSuite();
  const { case: testCase } = service.createCase(app, root, project.id, suite.id, caseInput('Cadastrar cupom'));
  const target = service.createSuite(app, root, project.id, null, 'Checkout');
  service.moveCase(app, root, testCase.id, target.id);
  assert.equal(service.listCases(app, root, project.id, { suiteId: target.id }).length, 1);
  const other = newProject(app, root, 'WEB', 'Portal');
  const foreign = service.createSuite(app, root, other.id, null, 'Raiz');
  await fails(() => service.moveCase(app, root, testCase.id, foreign.id), 'forbidden');

  await fails(() => service.deleteCase(app, root, testCase.id), { case: 'err.archive_first' });
  service.setCaseArchived(app, root, testCase.id, true);
  assert.equal(service.listCases(app, root, project.id).length, 0);
  assert.equal(service.listCases(app, root, project.id, { includeArchived: true }).length, 1);
  service.deleteCase(app, root, testCase.id);
});

test('regras das suítes', async () => {
  const { app, root, project, suite } = await withSuite();
  const child = service.createSuite(app, root, project.id, suite.id, 'Desconto');
  const grandchild = service.createSuite(app, root, project.id, child.id, 'Cupom');
  await fails(() => service.moveSuite(app, root, suite.id, grandchild.id), { parent_id: 'err.suite_cycle' });
  await fails(() => service.deleteSuite(app, root, child.id), { suite: 'err.suite_not_empty' });
  service.deleteSuite(app, root, grandchild.id);
  const tree = service.suiteTree(app, root, project.id);
  assert.deepEqual([tree.length, tree[0].children.length], [1, 1]);
});

// Excluir a suíte leva os casos dela em cascata, e com eles os resultados já
// registrados. Um caso arquivado continua contando como conteúdo.
test('suíte com caso arquivado não é excluída', async () => {
  const { app, root, suite } = await withSuite();
  const { case: testCase } = readyCase(app, root, suite, 'Login');
  service.setCaseArchived(app, root, testCase.id, true);
  await fails(() => service.deleteSuite(app, root, suite.id), { suite: 'err.suite_not_empty' });
  assert.ok(getTestCase(app.db, testCase.id));
});

test('arquivar a suíte leva tudo que está dentro, e restaurar traz de volta', async () => {
  const { app, root, project, suite, clock } = await withSuite();
  // Relógio próprio: é o horário que separa um arquivamento do outro.
  clock.now = new Date(Date.UTC(2026, 0, 1, 12));
  const child = service.createSuite(app, root, project.id, suite.id, 'Desconto');
  const { case: inside } = readyCase(app, root, child, 'Dentro');
  const { case: before } = readyCase(app, root, child, 'Arquivado antes');
  service.setCaseArchived(app, root, before.id, true);

  clock.now = new Date(Date.UTC(2026, 0, 1, 13));
  service.setSuiteArchived(app, root, suite.id, true);
  assert.equal(service.suiteTree(app, root, project.id).length, 0);
  assert.equal(service.suiteTree(app, root, project.id, true)[0].children.length, 1);
  assert.equal(service.countCases(app, root, project.id), 0);

  // Nada entra nem volta para dentro de uma suíte arquivada.
  const archived = { suite_id: 'err.suite_archived' };
  await fails(() => service.setCaseArchived(app, root, inside.id, false), archived);
  await fails(() => service.setSuiteArchived(app, root, child.id, false), archived);
  await fails(() => service.createCase(app, root, project.id, child.id, caseInput('Novo')), archived);

  clock.now = new Date(Date.UTC(2026, 0, 1, 14));
  service.setSuiteArchived(app, root, suite.id, false);
  assert.deepEqual(service.listCases(app, root, project.id).map((item) => item.case.id), [inside.id]);
});

test('ações em vários casos', async () => {
  const { app, root, project, suite } = await withSuite();
  const target = service.createSuite(app, root, project.id, null, 'Destino');
  const ready = readyCase(app, root, suite, 'Já pronto').case;
  const draft = service.createCase(app, root, project.id, suite.id, caseInput('Rascunho')).case;
  const ids = [ready.id, draft.id];
  assert.equal(service.markCasesReady(app, root, ids), 1, 'só o rascunho muda');
  assert.equal(service.moveCases(app, root, ids, target.id), 2);
  assert.equal(service.countCases(app, root, project.id, { suiteId: target.id, status: 'ready' }), 2);
  const viewer = await newViewer(app, root, project.id);
  await fails(() => service.archiveCases(app, viewer, ids), 'forbidden');
  assert.equal(service.archiveCases(app, root, ids), 2);
});

test('tipos de caso são do Root', async () => {
  const { app, root } = await withRoot();
  const maria = await newMember(app, root, 'Maria', 'maria@batata.test');
  const type = service.createCaseType(app, root, 'End-to-end');
  await fails(() => service.createCaseType(app, maria, 'Carga'), 'forbidden');
  await fails(() => service.createCaseType(app, root, 'end-to-end'), { name: 'err.case_type_taken' });
  service.updateCaseType(app, root, type.id, 'End-to-end', false);
  assert.equal(service.listCaseTypes(app, true).length, 0);
  assert.equal(service.listCaseTypes(app).length, 1);
});

test('caso já executado não é excluído', async () => {
  const { app, root, run, cases } = await withRun();
  service.startExecution(app, root, run.id);
  service.setCaseArchived(app, root, cases[0].id, true);
  await fails(() => service.deleteCase(app, root, cases[0].id), { case: 'err.case_has_results' });
});

test('casos vindos de fora entram todos ou nenhum', async () => {
  const { app, root, project } = await withSuite();
  const viewer = await join(app, root, project.id, 'Leitor', 'Leitor');
  service.createTestAccount(app, root, project.id, { name: 'Assinante', login: 'a', password: '', environment: '', notes: '' });
  const steps = [{ action: 'Aplicar', expected: 'Desconto' }];
  const drafts: service.CaseDraft[] = [
    { title: 'Cupom válido', steps, tags: 'cupom', priority: '', suite: ['produto', 'Cupom'], accounts: ['assinante'] },
    { title: 'Cupom vencido', steps, priority: '', suite: ['Produto', 'Cupom'] },
  ];
  const bad = [...drafts, { title: 'Sem passos', steps: [], priority: '', suite: [], type: 'Inexistente' }];
  await fails(() => service.createCases(app, root, project.id, bad), {
    'cases[2].steps': 'err.steps_required', 'cases[2].suite': 'err.required', 'cases[2].type': 'err.not_found',
  });
  assert.equal(service.countCases(app, root, project.id), 0);
  await fails(() => service.createCases(app, viewer, project.id, drafts), 'forbidden');

  const results = service.createCases(app, root, project.id, drafts);
  assert.deepEqual(results.map(({ version }) => [version.status, version.priority]), [['draft', 'medium'], ['draft', 'medium']]);
  // A suíte existente é aproveitada, sem ligar para maiúsculas.
  assert.equal(service.listSuitesFlat(app, root, project.id).length, 2);
  const again = service.createCases(app, root, project.id, drafts);
  assert.ok(again.every((result) => result.existing));
  assert.equal(again[0].case.id, results[0].case.id);

  // Mudar um caso pronto cria um rascunho e preserva a versão aprovada.
  service.markVersionReady(app, root, results[0].case.id, results[0].version.id);
  const { version } = service.saveCaseDraft(app, root, 'APP', 'APP-1', { title: 'Cupom válido e ativo', steps, priority: '', suite: [] });
  assert.deepEqual([version.status, version.version], ['draft', 2]);
  const approved = service.getCase(app, root, results[0].case.id, results[0].version.id).version;
  assert.deepEqual([approved.title, approved.status], ['Cupom válido', 'ready']);
});
