import assert from 'node:assert/strict';
import { test } from 'node:test';

import { unzipSync } from 'fflate';

import * as service from '../../lib/service/index.ts';
import { withDemo } from '../demo.ts';
import { newViewer } from '../helpers.ts';
import { newAgent } from './client.ts';

// O caminho de um texto da IA: ela lê, propõe, e uma pessoa aprova.
test('o agente propõe um texto e uma pessoa aprova', async () => {
  const { app, root, project } = await withDemo();
  // O token é de um Leitor: propor texto não exige editar o projeto.
  const dev = await newViewer(app, root, project.id);
  const agent = newAgent(app, dev);

  let out = await agent.call('GET', '/projects/APP/docs?path=entrada&body=true', 200);
  assert.equal(out.total, 2);
  assert.partialDeepStrictEqual(out.docs[0], { path: 'Entrada', pending: true });
  assert.partialDeepStrictEqual(out.docs[1], { version: 0, body: '' });
  out = await agent.call('GET', '/projects/APP/docs?q=TENTATIVAS', 200);
  assert.equal(out.total, 1);
  assert.match(out.docs[0].snippet, /Cinco tentativas/);
  assert.equal((await agent.call('GET', '/projects/APP/docs?tag=nada', 200)).total, 0);

  const image = await agent.attach('/projects/APP/docs/attachments', 'tela.png', 'imagem');
  const body = `RN-01 Um por pedido\n\n${image.markdown}`;
  out = await agent.call('POST', '/projects/APP/docs', 201, { path: 'Checkout / Cupom', tags: ['cupom'], note: 'Li o código', body: `# Cupom\n\n${body}` });
  assert.equal(out.proposed, 1);
  assert.equal(out.docs[0].status, 'proposed');
  const { id } = out.docs[0];
  assert.partialDeepStrictEqual(await agent.call('GET', `/projects/APP/docs/${id}`, 200), { version: 0, proposal: { via: 'Agente' } });
  // Outra pessoa não passa por cima da proposta que está esperando.
  out = await agent.call('POST', '/projects/APP/docs', 422, { docs: [{ path: 'Entrada', body: 'Outra ideia' }] });
  assert.equal(out.fields.path, 'err.doc_pending');

  service.approveDoc(app, dev, project.id, id, service.docProposal(app, dev, project.id, id).proposal.id);
  assert.equal((await agent.call('POST', '/projects/APP/docs', 201, { path: 'Checkout/Cupom', body })).unchanged, 1);
  await agent.call('GET', '/projects/APP/docs/999', 404);
  await agent.call('GET', '/projects/APP/docs/xyz', 404);

  const archive = unzipSync(new Uint8Array(await (await agent.request(200, 'GET', '/projects/APP/docs/export.zip')).arrayBuffer()));
  for (const name of ['entrada.md', 'checkout/cupom.md', 'anexos/', 'README.md']) {
    assert.ok(Object.keys(archive).some((file) => file.includes(name)), `faltou ${name} no zip`);
  }
});

test('a linha do tempo e as versões', async () => {
  const { app, root, project } = await withDemo();
  const agent = newAgent(app, await newViewer(app, root, project.id));
  const entry = service.listDocs(app, root, project.id).find((page) => page.title === 'Entrada')!;
  service.updateDoc(app, root, project.id, entry.id, {
    title: 'Entrada', tags: 'fumaça', base: 2, behavior: true, systemVersion: '3.3.0', note: 'Agora são seis tentativas',
    body: 'Como entrar.\n\n## Regras\n\n- **RN-01** Seis tentativas.\n- **RN-02** Bloqueio de 15 minutos.',
  });

  let out = await agent.call('GET', '/projects/APP/docs/changes?tag=fumaça', 200);
  assert.equal(out.total, 1);
  assert.equal(out.changes[0].system_version, '3.3.0');
  assert.partialDeepStrictEqual(out.changes[0].rules[1], { code: 'RN-02', change: 'added' });
  assert.equal((await agent.call('GET', '/projects/APP/docs/changes?since=2999-01-01', 200)).total, 0);
  const today = new Date();
  const day = [today.getFullYear(), today.getMonth() + 1, today.getDate()].map((part) => String(part).padStart(2, '0')).join('-');
  assert.equal((await agent.call('GET', `/projects/APP/docs/changes?since=${day}&until=${day}`, 200)).total, 1, 'o fim do período inclui o dia');
  for (const wrong of ['ontem', '2026-02-31']) {
    assert.equal((await agent.call('GET', `/projects/APP/docs/changes?until=${wrong}`, 422)).fields.until, 'err.invalid_date');
  }

  const page = `/projects/APP/docs/${entry.id}`;
  out = await agent.call('GET', `${page}/versions`, 200);
  assert.equal(out.total, 3);
  assert.equal(out.versions[0].behavior, true);
  assert.equal('body' in out.versions[0], false);
  assert.equal(out.versions[2].rules[0].change, 'added');
  out = await agent.call('GET', `${page}/versions/1`, 200);
  assert.match(out.body, /Três tentativas/);
  assert.equal(out.behavior, false);
  await agent.call('GET', `${page}/versions/9`, 404);
  assert.partialDeepStrictEqual((await agent.call('GET', page, 200)).last_change, { version: 3, system_version: '3.3.0' });
});

test('as regras com e sem caso', async () => {
  const { app, root, project } = await withDemo();
  const coupon = service.createDoc(app, root, project.id, {
    title: 'Cupom', tags: 'cupom', body: '- **RN-01** Um cupom por pedido.\n- **RN-02** O cupom vencido é recusado.',
  });
  service.createDoc(app, root, project.id, { title: 'Frete', body: 'RN-01 Grátis acima de 200.' });
  const [{ suite }] = service.listSuitesFlat(app, root, project.id);
  for (const tags of ['cupom:rn-02', 'cupom:rn-09']) {
    service.createCase(app, root, project.id, suite.id, { title: tags, priority: 'low', tags, steps: [{ action: 'A', expected: 'B' }] });
  }
  service.createBug(app, root, project.id, { title: 'Aceita vencido', severity: 'high', status: 'open', tags: 'cupom:rn-02' });

  const agent = newAgent(app, await newViewer(app, root, project.id));
  let out = await agent.call('GET', '/projects/APP/docs/rules?tag=cupom&covered=false', 200);
  assert.equal(out.rules.length, 1);
  assert.partialDeepStrictEqual(out.rules[0], { tag: 'cupom:rn-01', text: 'Um cupom por pedido.' });
  assert.deepEqual([out.total, out.covered], [2, 1]);
  assert.deepEqual(out.unknown_tags, [{ tag: 'cupom:rn-09', cases: ['APP-3'] }]);
  out = await agent.call('GET', '/projects/APP/docs/rules?covered=true', 200);
  assert.partialDeepStrictEqual(out.rules[0], { cases: ['APP-2'], open_bugs: 1 });
  assert.equal(out.total, 4);
  assert.ok(out.rules[0].page.url.endsWith(`/projects/${project.id}/docs/${coupon}#rn-02`));
});
