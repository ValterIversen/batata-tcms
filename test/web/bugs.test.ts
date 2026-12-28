import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as service from '../../lib/service/index.ts';
import { accountPassword, demo } from '../demo.ts';
import { upload } from '../helpers.ts';
import { file, newSite } from './site.ts';

// O caminho de um defeito: registrar com evidências, corrigir e retestar.
test('do bug com evidência ao reteste', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.enter(root, project.id, 'QA');
  const bugs = `/projects/${project.id}/bugs`;

  const bug = await browser.submit(`${bugs}/new`, 'name="title"', {
    title: 'Cupom vencido é aceito', severity: 'high', status: 'open', tags: 'Cupom, checkout', found_version: '3.2.0',
    files: [file('gravacao.mp4', 'quadro'.repeat(1000)), file('pedidos.csv', 'id\n1\n')],
  });
  bug.has('<video', 'gravacao.mp4', 'pedidos.csv', '>cupom<', '>checkout<', '3.2.0', 'Registrado', 'Mudar a situação para');

  (await browser.submit(bug.path, 'name="fixed_version"', { status: 'resolved', fixed_version: '3.2.1' }))
    .has('Passou: fechar o bug', 'Falhou: reabrir', '3.2.1');
  (await browser.open(bugs)).has('Para retestar');
  (await browser.submit(bug.path, 'Falhou: reabrir', { status: 'open', note: 'Ainda aceita o cupom' })).has('Reaberto', 'Ainda aceita o cupom');
});

// Quem acompanha o projeto vê as evidências e as contas de teste, mas não muda nada.
test('o leitor vê tudo e não muda nada', async () => {
  const { app, root, browser } = await newSite();
  const { project, pages } = demo(app, root);
  const { id } = await service.attachToBug(app, root, 1, upload('tela.png', 'imagem'));
  await browser.enter(root, project.id, 'Leitor');
  const home = `/projects/${project.id}`;

  const bug = await browser.open(`${home}/bugs/1`);
  bug.has(`/attachments/${id}`).lacks('name="status"', '>Excluir<', 'name="file"');
  const accounts = await browser.open(`${home}/accounts`);
  accounts.has(accountPassword).lacks('name="login"');

  // A senha aparece para quem lê ou executa, e não vai para o que se exporta.
  for (const path of pages.filter((page) => /\/report$|\/summary|\.csv$/.test(page))) (await browser.open(path)).lacks(accountPassword);
});

// Quem é responsável pelo bug, sem gerenciar os outros, só avisa que começou e que corrigiu.
test('o responsável marca o próprio bug como resolvido', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const dev = await browser.enter(root, project.id, 'Leitor');
  const { id } = service.createBug(app, root, project.id, { title: 'Cupom vencido', severity: 'high', status: 'open', assigneeId: dev.id });
  const path = `/projects/${project.id}/bugs/${id}`;
  const screen = await browser.open(path);
  screen.lacks(`${path}/edit`);
  assert.deepEqual([...screen.html.matchAll(/<button[^>]*name="status"[^>]*value="(\w+)"|<button[^>]*value="(\w+)"[^>]*name="status"/g)]
    .map((match) => match[1] ?? match[2]), ['in_progress', 'resolved']);
  (await browser.submit(path, 'name="fixed_version"', { status: 'resolved', fixed_version: '3.2.1' })).has('3.2.1').lacks('name="status"');
});

test('o formulário de contas de teste', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.enter(root, project.id, 'QA');
  const path = `/projects/${project.id}/accounts`;
  const save = async (values: Record<string, string>) => {
    assert.equal(await browser.call('accounts#saveAccount', [project.id, 0], values), 200);
    return browser.open(path);
  };
  (await save({ name: 'CLIENTE', login: 'outro@exemplo.test', password: 'x' })).lacks('outro@exemplo.test');
  (await save({ name: 'Administrador', login: 'admin@exemplo.test', password: ' com espaço ' })).has('admin@exemplo.test', '> com espaço <');
});

test('o relatório segue os filtros', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.enter(root, project.id, 'Leitor');
  const path = `/projects/${project.id}/reports`;
  (await browser.open(path)).has(
    '<option value="12m" selected="">', 'Registrados', 'Corrigidos', `/projects/${project.id}/bugs?tag=login`,
    `/projects/${project.id}/bugs?version=3.2.0`,
    // Ninguém é responsável por bugs ainda: no lugar da tabela, a dica.
    'Defina o responsável de cada bug',
  );
  // O recorte da tela vale também para a planilha.
  (await browser.open(`${path}?period=1m&version=3.2.1&tag=login`)).has('/reports/export.csv?period=1m&amp;version=3.2.1&amp;tag=login');
  const rows = async (query: string) => (await (await browser.fetch(`${path}/export.csv${query}`)).text()).trim().split('\n').length - 1;
  assert.equal(await rows('?version=3.2.0'), 1);
  // A 3.2.1 existe só como versão de correção: ninguém a executou.
  assert.equal(await rows('?version=3.2.1'), 0);
  assert.equal((await browser.open(`${path}?period=xyz&version=nada&tag=%3Cb%3E`)).status, 200);
});

// Toda tag salva vira sugestão em qualquer formulário do projeto e só sai do registro
// quando nada mais a usa.
test('o registro de tags', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const other = service.createProject(app, root, { key: 'OUT', name: 'Outro', description: '' });
  await browser.login(root.email);
  const home = `/projects/${project.id}`;
  // As sugestões vão com os dados da tela, e não no HTML.
  const raw = async (path: string) => (await browser.fetch(path)).text();
  for (const form of ['cases/new', 'bugs/new', 'docs/new']) {
    const html = await raw(`${home}/${form}`);
    assert.ok(html.includes('\\"name\\":\\"fumaça\\"') && html.includes('\\"name\\":\\"login\\"'), form);
  }
  assert.ok(!(await raw(`/projects/${other.id}/bugs/new`)).includes('fumaça'), 'a sugestão de um projeto apareceu no outro');

  const bug = { title: 'Total errado', severity: 'low', status: 'open' };
  const { id } = service.createBug(app, root, project.id, { ...bug, tags: 'cupon' });
  const remove = async () => {
    await browser.call('tags#deleteTag', [project.id, 'cupon']);
    return browser.open(`${home}/tags`);
  };
  (await remove()).has('Esta tag ainda está em uso', '>cupon<');
  // Corrigido o erro de digitação, a tag errada pode sair.
  service.updateBug(app, root, id, { ...bug, tags: 'cupom' });
  (await remove()).has('Tag removida do registro', '>cupom<').lacks('cupon<');
});
