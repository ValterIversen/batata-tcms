import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as service from '../../lib/service/index.ts';
import { demo } from '../demo.ts';
import { actions, file, newSite } from './site.ts';

const actionNamed = (name: string) => actions.find((action) => action.name === name)!;

// Escrever na documentação é uma permissão à parte: vale mesmo para quem não mexe em casos
// nem bugs. Excluir de vez fica com quem gerencia o projeto.
test('quem escreve cuida da documentação', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.enter(root, project.id, 'Leitor');
  const docs = `/projects/${project.id}/docs`;
  (await browser.open(`${docs}/new?template=module`)).has('## Regras de negócio', '**RN-01**');

  (await browser.submit(`${docs}/new`, 'name="body"', { title: '', body: 'Sem título' })).has('field-error');
  const page = await browser.submit(`${docs}/new`, 'name="body"', { title: 'Cupom', tags: 'login', body: '- **RN-01** <b>Um</b> por pedido\r\n' });
  page.has('Página publicada.', '<li id="rn-01">', 'Pessoa Leitor');
  assert.ok(!page.html.includes('<b>Um</b>'), 'o HTML escrito na página vira texto');
  const id = Number(page.path.split('/').at(-1));

  await browser.call('docs#archiveDoc', [project.id, id]);
  (await browser.open(page.path)).has('Restaurar').lacks('Excluir');
  assert.equal(await browser.call('docs#deleteDoc', [project.id, id]), 403);
  await browser.submit(page.path, 'Restaurar');
  assert.equal(service.getDoc(app, root, project.id, id).archived, false);

  // O bug e o caso do mesmo módulo levam à página.
  (await browser.open(`/projects/${project.id}/bugs/1`)).has(`href="${page.path}"`);
  (await browser.open(`/projects/${project.id}/cases/1`)).has('>Entrada</a>').lacks(page.path);

  // A imagem colada no editor volta como Markdown, e a prévia não executa o que é escrito.
  const attached = await browser.send(actionNamed('docs#attachToDocs'), [project.id, '$K1'], { file: file('tela.png', 'imagem') });
  const [markdown] = /!\[tela\.png\]\(\/attachments\/\d+\)/.exec(attached.text) ?? assert.fail(attached.text);
  const { text } = await browser.send(actionNamed('docs#previewDoc'), [project.id, `${markdown}\n<script>alert(1)</script>`], {});
  assert.match(text, /<img src=\\"\/attachments\/|<img src="\/attachments\//);
  assert.doesNotMatch(text, /<script>alert/);
});

test('o conflito de edição guarda o texto', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.login(root.email);
  const id = service.createDoc(app, root, project.id, { title: 'Frete', body: 'Grátis acima de 100' });
  const page = `/projects/${project.id}/docs/${id}`;

  // Alguém publica enquanto o formulário está aberto.
  const open = await browser.open(`${page}/edit`);
  service.updateDoc(app, root, project.id, id, { title: 'Frete', body: 'Grátis acima de 150', base: 1 });
  (await browser.submit(open, 'name="body"', { body: 'Grátis acima de 200' })).has('Alguém publicou esta página', 'Grátis acima de 150');
  assert.equal(service.getDoc(app, root, project.id, id).version, 2, 'nada foi gravado por cima');

  (await browser.submit(`${page}/edit`, 'name="body"', { body: 'Grátis acima de 200', note: 'Novo valor' })).has('Grátis acima de 200', 'Versão 3');
  (await browser.open(`${page}/history?version=2`)).has('Novo valor', 'Grátis acima de 100', 'Grátis acima de 150');
  await browser.call('docs#restoreVersion', [project.id, id, 1]);
  (await browser.open(page)).has('A versão antiga voltou a valer.', 'Grátis acima de 100', 'Versão 4');
  assert.equal((await browser.open(`${page}/history?version=9`)).status, 404);
});

// A IA propõe, uma pessoa compara e aprova.
test('uma pessoa aprova a proposta da IA', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const dev = await browser.enter(root, project.id, 'Leitor');
  const [{ page }] = service.proposeDocs(app, { ...dev, via: 'Agente' }, project.id, [
    { path: 'Checkout / Cupom', tags: ['cupom'], note: 'Li o código', body: 'RN-01 Um por pedido' },
  ]);
  const path = `/projects/${project.id}/docs/${page.id}`;
  (await browser.open(`/projects/${project.id}/docs`)).has('Aguardando aprovação', 'Checkout / Cupom', 'Li o código', 'via Agente');
  await browser.call('docs#approveDoc', [project.id, page.id, 999]);
  const proposal = await browser.open(`${path}/proposal`);
  proposal.has('já foi resolvida', '<p id="rn-01">');
  (await browser.submit(proposal, 'Aprovar e publicar')).has('Proposta aprovada.', 'via Agente', 'Conferida por Pessoa Leitor');
  // Quem volta para uma proposta já resolvida cai na página.
  (await browser.open(`${path}/proposal`)).has('Versão 1');
});

// Uma regra muda no sistema: quem edita marca a mudança, a linha do tempo e o histórico
// mostram o que mudou, e o caso escrito antes ganha um aviso.
test('a mudança no sistema chega à linha do tempo e ao caso', async () => {
  const { app, root, clock, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.login(root.email);
  const docs = `/projects/${project.id}/docs`;
  const entry = service.listDocs(app, root, project.id, {}).find(({ title }) => title === 'Entrada')!;
  const page = `${docs}/${entry.id}`;
  (await browser.open(`${docs}/changes`)).has('Nenhuma mudança registrada');
  (await browser.open(`${page}/edit`)).has('name="behavior"', 'O sistema passou a funcionar de outro jeito');

  const values = {
    behavior: 1, system_version: '3.3.0',
    body: 'Como entrar.\n\n## Regras\n\n- **RN-01** Seis tentativas.\n- **RN-02** Bloqueio de 15 minutos.',
  };
  (await browser.submit(`${page}/edit`, 'name="body"', values)).has('Diga o que mudou no sistema');
  clock.now = new Date(Date.now() + 60 * 60 * 1000);
  (await browser.submit(`${page}/edit`, 'name="body"', { ...values, note: 'Agora são seis tentativas' }))
    .has('Página publicada.', 'Mudou no sistema em 3.3.0', `${page}/history?version=3`);

  // O caso do mesmo módulo foi escrito antes da mudança. Quem conferiu tira o aviso.
  const casePath = `/projects/${project.id}/cases/1`;
  (await browser.open(casePath)).has('mudou em 3.3.0', 'Confira se ele continua certo');
  (await browser.submit(casePath, 'Continua certo')).has('Caso conferido.').lacks('mudou em 3.3.0');

  (await browser.open(`${docs}/changes`)).has('>3.3.0</span>', 'Agora são seis tentativas', 'RN-01 alterada', 'RN-02 nova', `${page}/history?rule=rn-02`);
  (await browser.open(`${docs}/changes?version=9.9`)).has('Nenhuma mudança com estes filtros');
  (await browser.open(docs)).has('Mudanças no sistema', 'Agora são seis tentativas');
  (await browser.open(`${page}/history?version=3&compare=1`)).has('Da versão 1 para a 3', 'Três tentativas', 'Seis tentativas');
  (await browser.open(`${page}/history?rule=rn-01`))
    .has('Como a RN-01 mudou', 'Mudou na versão 3', 'Mudou na versão 2', 'Entrou na versão 1', 'Cinco tentativas');
  assert.equal((await browser.open(`${page}/history?rule=rn-99`)).status, 404);
});

// Da regra sem caso ao caso que a testa, passando pela página e pela visão do projeto.
test('a cobertura das regras nas telas', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const coupon = service.createDoc(app, root, project.id, {
    title: 'Cupom', tags: 'cupom', body: '- **RN-01** Um cupom por pedido.\n- **RN-02** O cupom vencido é recusado.',
  });
  const loose = service.createDoc(app, root, project.id, { title: 'Frete', body: 'RN-01 Grátis acima de 200.' });
  await browser.login(root.email);
  const home = `/projects/${project.id}`;
  const page = `${home}/docs/${coupon}`;
  const create = `${home}/cases/new?tags=cupom%3Arn-02`;

  (await browser.open(page)).has('Cobertura das regras', '0 de 2 com caso de teste', 'Sem caso', create);
  const form = await browser.open(create);
  form.has('value="cupom, cupom:rn-02"');
  const created = await browser.submit(form, 'name="title"', {
    title: 'Recusar cupom vencido', priority: 'high', tags: 'cupom:rn-02', step_action: 'Aplicar o cupom', step_expected: 'Aparece o aviso',
  });
  created.has('O cupom vencido é recusado.', `${page}#rn-02`, '>Cupom</a>');

  service.createBug(app, root, project.id, { title: 'Aceita vencido', severity: 'high', status: 'open', tags: 'cupom:rn-02' });
  (await browser.open(page)).has('1 de 2 com caso de teste', '>APP-2<', 'title="Recusar cupom vencido"', '1 bug em aberto', `${home}/bugs?tag=cupom%3Arn-02`);
  // O filtro da lista aceita a regra, mas não oferece todas.
  (await browser.open(`${home}/cases?tag=cupom%3Arn-02`)).has('Recusar cupom vencido', '<option value="cupom:rn-02" selected="">');
  (await browser.open(`${home}/cases`)).lacks('<option value="cupom:rn-02"');

  // A visão do projeto mostra o que pede atenção.
  service.createCase(app, root, project.id, service.listSuitesFlat(app, root, project.id)[0].suite.id, {
    title: 'Regra que saiu', priority: 'low', tags: 'cupom:rn-09', steps: [{ action: 'A', expected: 'B' }],
  });
  (await browser.open(`${home}/docs/rules`)).has('1 de 4 com caso de teste', 'Um cupom por pedido.', 'Cinco tentativas.', 'Esta página não tem tag',
    `${home}/docs/${loose}/edit`, 'Tags que não levam a nenhuma regra', '>cupom:rn-09<', '>APP-3<');
  (await browser.open(`${home}/docs/rules?tag=cupom`)).has('1 de 2 com caso de teste', '>cupom:rn-09<').lacks('Cinco tentativas', 'Esta página não tem tag');

  // Quem só lê vê o que falta, sem o atalho para criar.
  await browser.enter(root, project.id, 'Leitor');
  (await browser.open(page)).has('1 de 2 com caso de teste', 'Sem caso').lacks('Criar caso');
});
