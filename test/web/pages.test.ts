import assert from 'node:assert/strict';
import { test } from 'node:test';

import { maxFileSize } from '../../lib/files.ts';
import * as service from '../../lib/service/index.ts';
import { demo } from '../demo.ts';
import { newMember } from '../helpers.ts';
import { Browser, file, newSite, rootPassword } from './site.ts';

// Chave de tradução que escapou para a tela, como "cases.title".
const rawKey = new RegExp('>\\s*(month|count|cases|suites|runs|plans|bugs|bugstatus|exec|docs|reports|common|nav|dashboard|err|login|account|'
  + 'accounts|agent|import|sheet|status|event|tags|rules|perm|profiles|twofactor)\\.[a-z_.]+\\s*<');

test('todas as telas abrem, sem texto por traduzir', async () => {
  const { app, root, browser } = await newSite();
  const { pages } = demo(app, root);
  await browser.login(root.email);

  for (const path of pages) {
    const screen = await browser.open(path);
    assert.equal(screen.status, 200, path);
    assert.equal(rawKey.exec(screen.html)?.[0], undefined, `${path}: texto sem tradução`);
    assert.ok(!/\bundefined\b|\[object Object\]|\bNaN\b/.test(screen.text), `${path}: valor que não era para aparecer`);
  }

  const home = await (await browser.fetch('/')).text();
  assert.match(home, /--org-primary:\s*#2563eb/, 'a paleta da organização');
  assert.match(home, /prefers-color-scheme: dark/, 'o script do tema');
});

// Quem está fora do projeto recebe 404 em tudo, sem saber se ele existe.
test('quem está fora do projeto não vê nada', async () => {
  const { app, root, browser } = await newSite();
  const { pages } = demo(app, root);
  await browser.enterAs(root, await newMember(app, root, 'De fora', 'fora@batata.test'));

  for (const path of pages.filter((page) => /^\/(projects\/|organization|case-types|users)/.test(page))) {
    const { status } = await browser.open(path);
    assert.ok(status === 404 || status === 403, `${path}: deveria ser negado, veio ${status}`);
  }
});

test('o que não existe responde 404, também nos downloads', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.login(root.email);
  for (const path of ['/nada', '/projects/999', '/projects/abc', `/projects/${project.id}/bugs/999`, '/attachments/999',
    '/projects/999/docs/export.zip', `/projects/${project.id}/runs/1/executions/99/summary/export.csv`]) {
    assert.equal((await browser.open(path)).status, 404, path);
  }
});

test('sem sessão, só a entrada; e outro site não envia formulários', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  for (const path of ['/projects', `/projects/${project.id}/cases`, `/projects/${project.id}/docs/export.zip`]) {
    assert.equal((await browser.open(path)).path, '/login', path);
  }
  await browser.call('cases#createSuite', [project.id, 0], { name: 'Intrusa' });
  await browser.login(root.email);

  const origin = 'https://outro-site.test';
  assert.equal(await browser.call('cases#createSuite', [project.id, 0], { name: 'Intrusa' }, { origin }), 500);
  assert.deepEqual(service.listSuitesFlat(app, root, project.id).map(({ suite }) => suite.name), ['Login']);
  await browser.call('cases#createSuite', [project.id, 0], { name: 'Convidada' });
  assert.equal(service.listSuitesFlat(app, root, project.id).length, 2, 'a mesma ação, pelo próprio site, funciona');
});

// Trocar a senha tira a conta dos outros aparelhos, sem derrubar quem trocou. E o banco
// não guarda o que abriria uma sessão.
test('trocar a senha encerra as outras sessões', async () => {
  const { app, root, browser: here } = await newSite();
  const there = new Browser(app);
  await here.login(root.email);
  await there.login(root.email);
  for (const [name, value] of there.cookies) {
    assert.equal(app.db.find('SELECT 1 FROM sessions WHERE id = ?', value), undefined, `o cookie ${name} está legível no banco`);
  }

  const next = 'outra-senha-secreta';
  const changed = await here.submit('/account/password', 'name="new_password"', {
    current_password: rootPassword, new_password: next, confirm_password: next,
  });
  changed.has('Senha alterada', root.email);
  assert.equal((await there.open('/account')).path, '/login', 'o outro aparelho continuou dentro da conta');
  await there.login(root.email, next);
});

test('a lista de casos tem páginas e ações em lote', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const suite = service.createSuite(app, root, project.id, null, 'Volume');
  const ids = Array.from({ length: 105 }, (_, i) => service.createCase(app, root, project.id, suite.id, {
    title: `Caso de volume ${i}`, priority: 'low', steps: [{ action: 'Abrir', expected: 'Abre' }],
  }).case.id);
  await browser.login(root.email);

  const list = `/projects/${project.id}/cases?suite=${suite.id}`;
  const count = async (path: string) => (await browser.open(path)).html.match(/>Caso de volume \d+</g)?.length ?? 0;
  assert.deepEqual([await count(list), await count(`${list}&page=2`)], [100, 5]);
  await browser.call('cases#bulk', [project.id], { action: 'archive', case_ids: ids });
  assert.equal(await count(list), 0);
});

// Sem entrar, ninguém ocupa o servidor com arquivos grandes.
test('o envio de arquivos tem limite', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const bug = `/projects/${project.id}/bugs/1`;
  const big = (size: number) => file('video.mp4', new Uint8Array(size));

  const visitor = new Browser(app);
  assert.equal(await visitor.call('bugs#attachToBug', [project.id, 1], { file: big(5 << 20) }), 413);
  await browser.login(root.email);
  (await browser.submit(bug, 'name="file"', { file: big(5 << 20) })).has('video.mp4');
  assert.equal(await browser.call('bugs#attachToBug', [project.id, 1], { file: big(maxFileSize + (2 << 20)) }), 413);
});

test('o navegador pede os vídeos em trechos', async () => {
  const { app, root, browser } = await newSite();
  demo(app, root);
  const { id } = await service.attachToBug(app, root, 1, { filename: 'gravacao.mp4', mime: '', content: [Buffer.from('quadro'.repeat(1000))] });
  await browser.login(root.email);
  const part = await browser.fetch(`/attachments/${id}`, { headers: { range: 'bytes=6-11' } });
  assert.deepEqual([part.status, await part.text(), part.headers.get('content-type')], [206, 'quadro', 'video/mp4']);
});
