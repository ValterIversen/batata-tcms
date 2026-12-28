import assert from 'node:assert/strict';
import { test } from 'node:test';

import { can } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import { demo } from '../demo.ts';
import { profileId } from '../helpers.ts';
import { defaults, newSite } from './site.ts';

// O Root cria um perfil, corrige o nome repetido sem perder o que marcou, muda as
// permissões e apaga quando ninguém mais usa.
test('os perfis guardam as escolhas, e o que está em uso não sai', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.login(root.email);
  (await browser.open('/profiles')).has('Dev', 'PO', 'QA', 'Gestor', 'Gerenciar casos de teste', '0 pessoas', 'href="/profiles/new"');

  const repeated = await browser.submit('/profiles/new', 'name="permissions"', { name: 'QA', permissions: ['bugs.manage', 'reports.view'] });
  repeated.has('Já existe um perfil com este nome.');

  (await browser.submit('/profiles/new', 'name="permissions"', { name: 'Suporte', permissions: 'bugs.create' })).has('Perfil criado.', 'Suporte');
  const support = profileId(app, 'Suporte');
  const edit = `/profiles/${support}/edit`;
  const { user: person } = await service.createUser(app, root, {
    name: 'Ana', email: 'ana@batata.test', locale: 'pt-BR', projectId: project.id, profileId: support,
  });
  const inUse = await browser.open(edit);
  inUse.has('A mudança vale na hora para 1 pessoa').lacks('Excluir perfil');
  assert.deepEqual(defaults(inUse.form('name="permissions"')).getAll('permissions'), ['bugs.create']);
  await browser.call('profiles#deleteProfile', [support]);
  (await browser.open('/profiles')).has('Este perfil está em uso.', 'Suporte');

  (await browser.submit(edit, 'name="permissions"', { name: 'Atendimento', permissions: 'bugs.manage' }))
    .has('Perfil atualizado.', 'Atendimento').lacks('Suporte');
  const access = service.accessFor(app, person, project.id);
  assert.ok(can(access, 'bugs.manage') && can(access, 'bugs.create'), 'a mudança vale na hora');

  service.removeProjectMember(app, root, project.id, person.id);
  (await browser.submit(edit, 'Excluir perfil')).has('Perfil excluído.').lacks('Atendimento');
  assert.equal((await browser.open('/profiles/999/edit')).status, 404);
});

// Quem gerencia o projeto monta o time sozinho: cadastra gente nova, troca o perfil dos
// outros e cria projetos. O próprio perfil e os perfis em si, não.
test('quem gerencia o projeto monta o time', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const manager = await browser.enter(root, project.id, 'Gestor');
  const home = `/projects/${project.id}`;
  assert.equal((await browser.open('/profiles')).status, 403, 'a tela de perfis é do Root');
  (await browser.open(home)).has('Cadastrar uma pessoa nova', 'O que cada perfil pode fazer', `href="${home}/reports"`)
    .lacks('href="/profiles', `id="profile-${manager.id}"`);

  const values = { name: 'Ana', email: 'sem arroba', profile_id: profileId(app, 'Dev') };
  (await browser.submit(home, 'name="email"', values)).has('Informe um e-mail válido.');
  (await browser.submit(home, 'name="email"', { ...values, email: 'ana@batata.test' })).has('Senha temporária', 'ana@batata.test');
  const again = await browser.open(home);
  again.lacks('Senha temporária');

  const ana = Number(/id="profile-(\d+)"/.exec(again.html)?.[1]);
  (await browser.submit(home, `id="profile-${ana}"`, { profile_id: profileId(app, 'QA') })).has('Pessoas do projeto atualizadas.');
  await browser.call('projects#setMember', [project.id], { user_id: manager.id, profile_id: profileId(app, 'Dev') });
  (await browser.open(home)).has('Ninguém muda o próprio perfil.');
  (await browser.submit('/projects/new', 'name="key"', { key: 'WEB', name: 'Portal' })).has('Projeto criado.', 'Portal', manager.name);
});

// Cada tela mostra só o que o perfil deixa fazer.
test('as telas seguem o perfil', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const home = `/projects/${project.id}`;
  const rootPlan = `${home}/plans/${service.listTestPlans(app, root, project.id)[0].id}`;
  const rootBug = `${home}/bugs/1`;

  const dev = await browser.enter(root, project.id, 'Dev');
  (await browser.open(`${home}/cases`)).has(`${home}/cases/new`)
    .lacks(`href="${home}/reports"`, `href="${home}"`, 'href="/profiles"', 'href="/projects/new"');
  for (const path of [`${home}/reports`, '/projects/new', `${home}/webhooks`, `${rootPlan}/edit`, `${rootBug}/edit`]) {
    assert.equal((await browser.open(path)).status, 403, path);
  }
  // Sem relatórios, o projeto abre nos casos.
  (await browser.open('/')).has(`href="${home}/cases"`);

  // O plano de outra pessoa é só leitura; o próprio, não.
  assert.ok(!(await browser.open(rootPlan)).hasForm('name="case_id"'));
  const own = await browser.submit(`${home}/plans/new`, 'name="name"', { name: 'Fumaça do dev' });
  assert.notEqual(own.path, rootPlan);
  own.has(`${own.path}/edit`);

  // Ao registrar um bug, a situação não aparece; no detalhe, só o que é da pessoa.
  (await browser.open(`${home}/bugs/new`)).lacks('<select id="status"');
  const bug = await browser.submit(`${home}/bugs/new`, 'name="title"', { title: 'Botão some', severity: 'high', assignee_id: dev.id });
  bug.has('Botão some', '/edit', 'value="in_progress"', 'value="resolved"').lacks('value="not_a_bug"', '>Excluir<');
  (await browser.open(rootBug)).lacks('/bugs/1/edit', 'name="status"');

  // PO não executa testes, mas gerencia qualquer plano.
  await browser.enter(root, project.id, 'PO');
  (await browser.open(`${home}/runs`)).lacks(`${home}/runs/new`);
  assert.equal((await browser.open(`${home}/runs/new`)).status, 403);
  (await browser.open(rootPlan)).has(`${rootPlan}/edit`);
});

// Trocar de projeto mantém a seção, menos quando o perfil no outro não a abre.
test('o seletor de projeto respeita o outro perfil', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const other = service.createProject(app, root, { key: 'WEB', name: 'Portal', description: '' });
  const person = await browser.enter(root, project.id, 'Gestor');
  service.setProjectMember(app, root, other.id, person.id, profileId(app, 'Dev'));
  const [from, to] = [project, other].map(({ id }) => `/projects/${id}`);
  for (const section of ['cases', 'reports', 'webhooks']) {
    const { html } = await browser.open(`${from}/${section}`);
    const picker = /<details\b[^>]*name="topbar".*?<\/details>/s.exec(html)?.[0] ?? '';
    assert.ok(picker.includes(`${to}/cases"`), `de ${section}: ${picker}`);
  }
});
