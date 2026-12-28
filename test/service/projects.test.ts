import assert from 'node:assert/strict';
import { test } from 'node:test';

import { can, canView, type Bug, type TestPlan } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import { bugInput, caseInput, fails, join, newMember, newProject, profileId, withRoot, withSuite } from '../helpers.ts';

test('criar projeto confere a chave e a permissão', async () => {
  const { app, root } = await withRoot();
  const maria = await newMember(app, root, 'Maria', 'maria@batata.test');
  for (const key of ['a', '1APP', 'APP-MOBILE', 'CHAVEMUITOLONGA']) {
    await fails(() => newProject(app, root, key), { key: 'err.project_key' }, key);
  }
  assert.equal(newProject(app, root, 'app').key, 'APP');
  await fails(() => newProject(app, root, 'App', 'Outro'), { key: 'err.project_key_taken' });
  await fails(() => newProject(app, maria, 'WEB'), 'forbidden');
});

test('o acesso é por projeto', async () => {
  const { app, root } = await withRoot();
  const mobile = newProject(app, root, 'APP');
  const portal = newProject(app, root, 'WEB');
  const maria = await join(app, root, mobile.id, 'Maria', 'Gestor');
  service.setProjectMember(app, root, portal.id, maria.id, profileId(app, 'Leitor'));
  assert.ok(can(service.accessFor(app, maria, mobile.id), 'project.manage'));
  const access = service.accessFor(app, maria, portal.id);
  assert.ok(canView(access) && !can(access, 'cases.manage'));

  // Quem não é membro não enxerga o projeto; o Root enxerga todos.
  const joao = await newMember(app, root, 'João', 'joao@batata.test');
  assert.ok(!canView(service.accessFor(app, joao, mobile.id)));
  await fails(() => service.getProject(app, joao, mobile.id), 'forbidden');
  assert.equal(service.listProjects(app, joao).length, 0);
  assert.equal(service.listProjects(app, root).length, 2);

  // Quem gerencia um projeto não mexe nas pessoas de outro.
  await fails(() => service.setProjectMember(app, maria, portal.id, joao.id, profileId(app, 'QA')), 'forbidden');
  service.setProjectMember(app, maria, mobile.id, joao.id, profileId(app, 'QA'));
});

test('quem gerencia cadastra pessoas no próprio projeto', async () => {
  const { app, root } = await withRoot();
  const project = newProject(app, root);
  const maria = await join(app, root, project.id, 'Maria', 'Gestor');
  const { user } = await service.createUser(app, maria, {
    name: 'Pedro', email: 'pedro@batata.test', locale: 'pt-BR', projectId: project.id, profileId: profileId(app, 'QA'),
  });
  assert.equal(service.accessFor(app, user, project.id).profile.name, 'QA');

  const joao = await join(app, root, project.id, 'Joao', 'Leitor');
  assert.equal(service.listAssignableUsers(app, maria, project.id).length, 4);
  await fails(() => service.listAssignableUsers(app, joao, project.id), 'forbidden');
  service.setUserActive(app, root, joao.id, false);
  assert.equal(service.listAssignableUsers(app, maria, project.id).length, 3);
});

// Cada um cuida do perfil dos outros. Assim ninguém se dá mais permissões nem perde o
// próprio acesso por engano.
test('ninguém muda o próprio perfil', async () => {
  const { app, root } = await withRoot();
  const project = newProject(app, root);
  const maria = await join(app, root, project.id, 'Maria', 'Gestor');
  const joao = await join(app, maria.isRoot ? maria : root, project.id, 'Joao', 'Gestor');
  const qa = profileId(app, 'QA');
  await fails(() => service.setProjectMember(app, maria, project.id, maria.id, qa), { profile_id: 'err.own_profile' });
  await fails(() => service.removeProjectMember(app, maria, project.id, maria.id), { profile_id: 'err.own_profile' });
  service.setProjectMember(app, joao, project.id, maria.id, qa);
  await fails(() => service.setProjectMember(app, maria, project.id, joao.id, qa), 'forbidden');
  service.removeProjectMember(app, root, project.id, joao.id);
  await fails(() => service.setProjectMember(app, root, project.id, joao.id, 999), { profile_id: 'err.required' });
});

test('excluir projeto exige arquivar antes', async () => {
  const { app, root } = await withRoot();
  const project = newProject(app, root);
  await fails(() => service.deleteProject(app, root, project.id), { project: 'err.archive_first' });
  service.setProjectArchived(app, root, project.id, true);
  assert.equal(service.listProjects(app, root).length, 0);
  assert.equal(service.listProjects(app, root, true).length, 1);
  service.deleteProject(app, root, project.id);
  assert.equal(service.listProjects(app, root, true).length, 0);
});

test('o que cada perfil inicial pode fazer', async () => {
  const { app, root, project, suite } = await withSuite();
  const rootPlan = service.createTestPlan(app, root, project.id, 'Plano do Root');
  const rootBug = service.createBug(app, root, project.id, bugInput('Bug do Root'));

  // Na ordem em que rodam: editar o próprio depende de ter criado.
  const everything = [
    'casos', 'criar plano', 'editar o próprio plano', 'editar plano alheio', 'runs', 'registrar bug', 'editar o próprio bug',
    'editar bug alheio', 'fechar bug', 'documentação', 'relatórios', 'projeto', 'criar projeto',
  ];
  const allowed: Record<string, string[]> = {
    Dev: ['casos', 'criar plano', 'editar o próprio plano', 'runs', 'registrar bug', 'editar o próprio bug', 'documentação'],
    PO: ['casos', 'criar plano', 'editar o próprio plano', 'editar plano alheio', 'registrar bug', 'editar o próprio bug', 'documentação'],
    QA: [
      'casos', 'criar plano', 'editar o próprio plano', 'editar plano alheio', 'runs', 'registrar bug', 'editar o próprio bug',
      'editar bug alheio', 'fechar bug', 'documentação',
    ],
    Gestor: everything,
  };
  for (const [name, list] of Object.entries(allowed)) {
    const person = await join(app, root, project.id, name, name);
    let plan: TestPlan;
    let bug: Bug;
    const actions: Record<string, () => unknown> = {
      casos: () => service.createCase(app, person, project.id, suite.id, caseInput(`Caso de ${name}`)),
      'criar plano': () => { plan = service.createTestPlan(app, person, project.id, `Plano de ${name}`); },
      'editar o próprio plano': () => service.updateTestPlan(app, person, plan.id, `Plano novo de ${name}`, '', true),
      'editar plano alheio': () => service.updateTestPlan(app, person, rootPlan.id, 'Plano do Root', `Visto por ${name}`, true),
      runs: () => service.createRun(app, person, project.id, { name: `Run de ${name}` }),
      'registrar bug': () => { bug = service.createBug(app, person, project.id, bugInput(`Bug de ${name}`)); },
      'editar o próprio bug': () => service.updateBug(app, person, bug.id, bugInput(`Bug novo de ${name}`)),
      'editar bug alheio': () => service.updateBug(app, person, rootBug.id, bugInput(`Visto por ${name}`)),
      'fechar bug': () => service.changeBugStatus(app, person, bug.id, 'closed'),
      documentação: () => service.createDoc(app, person, project.id, { title: `Página de ${name}`, body: 'Texto' }),
      relatórios: () => service.projectReport(app, person, project.id, { period: 'all', version: '', tag: '' }),
      projeto: () => service.updateProject(app, person, project.id, { ...project, description: `Por ${name}` }),
      'criar projeto': () => newProject(app, person, 'NOVO', `Projeto de ${name}`),
    };
    for (const action of everything) {
      if (list.includes(action)) assert.doesNotThrow(actions[action], `${name} deveria poder: ${action}`);
      else await fails(actions[action], 'forbidden', `${name}, ${action}`);
    }
    // Ver não depende de permissão.
    service.getBug(app, person, rootBug.id);
  }
});

test('perfis: criar, mudar e excluir', async () => {
  const { app, root, project, suite } = await withSuite();
  const manager = await join(app, root, project.id, 'Edu', 'Gestor');
  // Os perfis valem em todos os projetos: só o Root mexe neles.
  await fails(() => service.saveProfile(app, manager, 0, 'Meu', []), 'forbidden');
  await fails(() => service.saveProfile(app, root, 0, '  ', []), { name: 'err.required' });
  await fails(() => service.saveProfile(app, root, 0, 'qa', []), { name: 'err.profile_name_taken' });
  const support = service.saveProfile(app, root, 0, ' Suporte ', ['bugs.create', 'inventada']);
  assert.equal(support.name, 'Suporte');
  assert.deepEqual(support.permissions, ['bugs.create']);

  const ana = await newMember(app, root, 'Ana', 'ana@batata.test');
  service.setProjectMember(app, manager, project.id, ana.id, support.id);
  const create = () => service.createCase(app, ana, project.id, suite.id, caseInput('Caso da Ana'));
  await fails(create, 'forbidden');
  // Mudar o perfil vale na hora para quem já o tem, e o nome pode continuar igual.
  service.saveProfile(app, root, support.id, 'Suporte', ['bugs.create', 'cases.manage']);
  create();
  await fails(() => service.saveProfile(app, root, 999, 'Fantasma', []), 'not_found');

  // Em uso, não sai; depois que ninguém mais tem, sai.
  await fails(() => service.deleteProfile(app, root, support.id), { profile: 'err.profile_in_use' });
  service.removeProjectMember(app, manager, project.id, ana.id);
  await fails(() => service.deleteProfile(app, manager, support.id), 'forbidden');
  service.deleteProfile(app, root, support.id);
});

// Quem gerencia um projeto pode criar outros e entra neles com o mesmo perfil, sem
// depender do Root. Excluir de vez continua só do Root.
test('quem gerencia cria projetos', async () => {
  const { app, root, project } = await withSuite();
  const edu = await join(app, root, project.id, 'Edu', 'Gestor');
  const created = newProject(app, edu, 'WEB', 'Portal');
  assert.equal(service.accessFor(app, edu, created.id).profile.name, 'Gestor');
  service.setProjectArchived(app, edu, created.id, true);
  await fails(() => service.deleteProject(app, edu, created.id), 'forbidden');
  service.deleteProject(app, root, created.id);
});

test('contas de teste fazem parte do caso', async () => {
  const { app, root, project, suite } = await withSuite();
  const viewer = await join(app, root, project.id, 'Leitor', 'Leitor');
  const other = newProject(app, root, 'WEB', 'Site');
  const input = { name: 'Assinante', login: 'assinante@exemplo.test', password: ' com espaço ', environment: '', notes: '' };
  await fails(() => service.createTestAccount(app, viewer, project.id, input), 'forbidden');
  const account = service.createTestAccount(app, root, project.id, input);
  const shouted = { ...input, name: 'ASSINANTE' };
  await fails(() => service.createTestAccount(app, root, project.id, shouted), { name: 'err.account_name_taken' });
  const foreign = service.createTestAccount(app, root, other.id, shouted);
  await fails(() => service.deleteTestAccount(app, root, project.id, foreign.id), 'not_found');

  const content = caseInput('Renovar assinatura', { description: 'Confere a renovação', testData: 'Plano anual' });
  await fails(() => service.createCase(app, root, project.id, suite.id, { ...content, accountIds: [account.id, foreign.id] }), {
    accounts: 'err.not_found',
  });
  const { case: testCase, version } = service.createCase(app, root, project.id, suite.id, { ...content, accountIds: [account.id] });
  service.markVersionReady(app, root, testCase.id, version.id);

  // A senha muda no cadastro e vale até para versões já congeladas.
  service.updateTestAccount(app, root, project.id, account.id, { ...input, password: 'nova' });
  const read = service.getCase(app, viewer, testCase.id).version;
  assert.equal(read.accounts[0].password, 'nova');
  assert.equal(read.description, 'Confere a renovação');
  // A cópia e o rascunho novo levam a conta junto.
  const draft = service.newDraftFrom(app, root, testCase.id, version.id);
  assert.equal(draft.accounts.length, 1);
  assert.equal(draft.testData, 'Plano anual');

  service.deleteTestAccount(app, root, project.id, account.id);
  assert.equal(service.getCase(app, root, testCase.id).version.accounts.length, 0);
});
