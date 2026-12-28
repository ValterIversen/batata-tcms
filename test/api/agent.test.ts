import assert from 'node:assert/strict';
import { test } from 'node:test';

import { maxFileSize } from '../../lib/files.ts';
import * as service from '../../lib/service/index.ts';
import { accountPassword, withDemo } from '../demo.ts';
import { join } from '../helpers.ts';
import { baseUrl, fileForm, newAgent, send } from './client.ts';

// O caminho inteiro de um agente de IA: ler o projeto, propor um caso, executar depois
// que alguém aprova, registrar o bug com evidência e retestar.
test('um agente testa pela API', async () => {
  const { app, root, project } = await withDemo();
  const editor = await join(app, root, project.id, 'Pessoa QA', 'QA');
  const agent = newAgent(app, editor, 'Agente de IA');

  const overview = await agent.call('GET', '/projects/APP', 200);
  assert.equal(overview.profile, 'QA');
  assert.equal(overview.permissions[0], 'cases.manage');
  assert.equal(overview.suites[0].path, 'Login');
  assert.equal(overview.plans[0].name, 'Regressivo');
  assert.equal(overview.url, `${baseUrl}/projects/${project.id}`);
  assert.equal((await agent.call('GET', '/projects/APP/accounts', 200)).accounts[0].password, accountPassword);

  const created = await agent.call('POST', '/projects/APP/cases', 201, {
    suite: 'Produto / Cupom', title: 'Cupom vencido', description: 'O cupom não vale depois da data', tags: ['cupom'], accounts: ['Cliente'],
    steps: [{ action: 'Aplicar o cupom', expected: 'Recusa com aviso' }, { action: 'Pagar', expected: 'Cobra o valor cheio' }],
  });
  const { key } = created.cases[0];
  assert.equal(key, 'APP-2');
  assert.equal(created.cases[0].status, 'draft');
  assert.equal((await agent.call('GET', '/projects/APP/cases?tag=cupom&suite=produto', 200)).cases[0].key, key);

  // Enquanto ninguém aprova, o caso não entra em run nenhuma.
  const open = { name: 'Cupom', build: '3.3.0', environment: 'Staging', tag: 'cupom' };
  await agent.call('POST', '/projects/APP/runs', 422, open);
  const found = service.caseByKey(app, root, 'APP', key);
  service.markVersionReady(app, root, found.case.id, found.version.id);
  const run = await agent.call('POST', '/projects/APP/runs', 200, open);
  const execution = `/projects/APP/executions/${run.execution.id}`;

  const detail = await agent.call('GET', `${execution}/cases/${key}`, 200);
  assert.equal(detail.steps[1].action, 'Pagar');
  assert.equal(detail.accounts[0].login, 'cliente@exemplo.test');
  assert.equal(detail.result.status, 'not_run');
  await agent.call('PUT', `${execution}/cases/${key}`, 200, { status: 'failed', comment: 'Aceitou', steps: ['failed', 'blocked'] });
  await agent.attach(`${execution}/cases/${key}/attachments`, 'gravacao.webm', 'video');

  const report = await agent.call('POST', '/projects/APP/bugs', 201, {
    title: 'Cupom vencido é aceito', severity: 'high', case: key, execution_id: run.execution.id, assignee: editor.name,
  });
  const bug = `/projects/APP/bugs/${report.bugs[0].key}`;
  assert.equal(report.bugs[0].found_version, '3.3.0', 'o bug herda a versão');
  assert.deepEqual(report.bugs[0].tags, ['cupom'], 'e as tags do caso');
  const evidence = await agent.attach(`${bug}/attachments`, 'tela.png', 'imagem');
  assert.equal(evidence.mime, 'image/png');
  const download = await agent.request(200, 'GET', evidence.download.replace('/api/v1', ''));
  assert.equal(await download.text(), 'imagem');
  const again = await agent.call('GET', `${execution}/cases/${key}`, 200);
  assert.equal(again.bugs[0].title, 'Cupom vencido é aceito');
  assert.equal(again.result.steps[1], 'blocked');

  await agent.call('PATCH', bug, 200, { status: 'resolved', fixed_version: '3.3.1', assignee: '' });
  assert.ok((await agent.call('GET', '/projects/APP/bugs?status=resolved&tag=cupom', 200)).bugs[0].title);
  const closed = await agent.call('PATCH', bug, 200, { status: 'closed', note: 'Recusou o cupom' });
  assert.equal(closed.fixed_version, '3.3.1');
  assert.equal(closed.assignee, '');
  assert.equal(closed.history[0].via, 'Agente de IA');
  assert.equal(closed.history[0].note, 'Recusou o cupom');
  assert.match(closed.created_at, /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/);
  await agent.call('POST', `${execution}/close`, 200);
  await agent.call('PUT', `${execution}/cases/${key}`, 409, { status: 'passed' });

  // Erros que o agente precisa entender sozinho.
  assert.ok((await agent.call('POST', '/projects/APP/bugs', 422, { title: 'Solto', case: 'APP-999' })).fields.case);
  await agent.call('PATCH', bug, 422, { assignee: 'Ninguém' });
  assert.match((await agent.call('POST', '/projects/APP/cases', 400, { titulo: 'Campo errado' })).message, /titulo/);
  assert.match((await agent.call('POST', '/projects/APP/cases', 400, { title: 7 })).message, /title precisa ser um texto/);
  await agent.call('GET', '/projects/ZZZ', 404);
});

test('o pipeline envia os resultados de uma vez', async () => {
  const { app, root } = await withDemo();
  const agent = newAgent(app, root);
  const sent = await agent.call('POST', '/projects/APP/results', 200, {
    run: 'Noturna', build: '3.3.0', close: true, results: [{ case: 'APP-1', status: 'passed' }, { case: 'APP-99', status: 'passed' }],
  });
  assert.equal(sent.applied, 1);
  assert.equal(sent.ignored.length, 1);
  assert.equal(sent.execution.status, 'closed');
  assert.equal(sent.execution.progress.pass_rate, 100);
  const { runs } = await agent.call('GET', '/projects/APP/runs', 200);
  assert.equal(runs.find((run: { name: string }) => run.name === 'Noturna').execution.id, sent.execution.id);
  await agent.call('POST', '/projects/APP/results', 422, { run: 'Vazia', results: [{ case: 'APP-99', status: 'passed' }] });
});

test('sem token válido, nada responde', async () => {
  const { app } = await withDemo();
  const refused = await send(app, 'GET', '/me');
  assert.equal(refused.status, 401);
  assert.equal(refused.headers.get('www-authenticate'), 'Bearer realm="batata"');
  const invalid = await send(app, 'GET', '/me', { headers: { authorization: 'Bearer batata_errado' } });
  assert.deepEqual([invalid.status, (await invalid.json() as any).error], [401, 'invalid_token']);
  assert.equal((await send(app, 'DELETE', '/me')).status, 405);
  assert.equal((await send(app, 'GET', '/nada')).status, 404);
});

// O pipeline cria o bug e anexa o print em seguida, como faria o curl.
test('anexar arquivo a um bug', async () => {
  const { app, root } = await withDemo();
  const agent = newAgent(app, root, 'CI');
  const attach = (want: number, bug: string, form: FormData) => agent.request(want, 'POST', `/projects/APP/bugs/${bug}/attachments`, form);
  await attach(201, 'APP-B1', fileForm('tela.png', 'imagem'));
  await attach(404, 'APP-B99', fileForm('tela.png', 'imagem'));
  await attach(400, 'APP-B1', fileForm('tela.png', 'imagem', 'outro'));
  await attach(413, 'APP-B1', fileForm('tela.png', new Uint8Array(maxFileSize + (2 << 20))));
});

test('o anexo sai em trechos e só para quem é do projeto', async () => {
  const { app, root, project } = await withDemo();
  const agent = newAgent(app, root);
  const { download } = await agent.attach('/projects/APP/bugs/APP-B1/attachments', "it's vídeo.mp4", '0123456789');
  const path = download.replace('/api/v1', '');
  const get = async (range: string, user = root) =>
    send(app, 'GET', path, { headers: { range, authorization: `Bearer ${service.createApiToken(app, user, 'x').value}` } });

  const part = await get('bytes=2-4');
  assert.deepEqual([part.status, await part.text(), part.headers.get('content-range')], [206, '234', 'bytes 2-4/10']);
  assert.equal(part.headers.get('content-disposition'), "attachment; filename*=UTF-8''it%27s%20v%C3%ADdeo.mp4");
  assert.equal(await (await get('bytes=-3')).text(), '789');
  assert.equal(await (await get('bytes=8-')).text(), '89');
  assert.equal(await (await get('bytes=8-99')).text(), '89');
  assert.equal((await get('bytes=10-')).status, 416);
  assert.equal(await (await get('linhas=1')).text(), '0123456789');

  const viewer = await join(app, root, project.id, 'Colega', 'Leitor');
  assert.equal((await get('', viewer)).status, 200);
  service.removeProjectMember(app, root, project.id, viewer.id);
  assert.equal((await get('', viewer)).status, 404);
});
