import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { test } from 'node:test';
import { setImmediate } from 'node:timers/promises';

import { isOpen } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import { bugInput, caseInput, fails, join, newMember, newViewer, readyCase, withRun, withSuite } from '../helpers.ts';

test('enviar resultados cria e reaproveita a run', async () => {
  const { app, root, project, suite } = await withSuite();
  const plan = service.createTestPlan(app, root, project.id, 'Regressivo');
  for (const title of ['Cadastrar cupom', 'Consultar cupom']) {
    service.addCaseToPlan(app, root, plan.id, readyCase(app, root, suite, title).case.id);
  }
  const first = service.submitResults(app, root, 'APP', {
    run: 'CI main', plan: 'Regressivo', environment: 'CI', build: '1.2.3',
    results: [{ case: 'APP-1', status: 'passed' }, { case: '2', status: 'failed', comment: 'Erro 500' }],
  });
  assert.deepEqual([first.applied, first.ignored], [2, []]);
  assert.deepEqual([first.run.name, first.run.environment, first.run.build], ['CI main', 'CI', '1.2.3']);
  assert.partialDeepStrictEqual(first.execution, { number: 1, progress: { passed: 1, failed: 1 } });

  // O nome da run não diferencia maiúsculas.
  const second = service.submitResults(app, root, 'APP', { run: 'ci main', close: true, results: [{ case: 'APP-2', status: 'passed' }] });
  assert.deepEqual([second.run.id, second.execution.id], [first.run.id, first.execution.id]);
  assert.ok(!isOpen(second.execution));
  assert.equal(second.execution.progress.passed, 2);

  await fails(() => service.submitResults(app, root, 'APP', { run: 'Nova', plan: 'Outro', results: [] }), { plan: 'err.not_found' });
  assert.equal(service.listRuns(app, root, project.id).length, 1, 'o plano errado não deixa uma run para trás');
});

test('casos desconhecidos voltam como ignorados', async () => {
  const { app, root, run } = await withRun();
  const sent = service.submitResults(app, root, 'APP', {
    run: run.name,
    results: [
      { case: 'APP-1', status: 'passed' }, { case: 'APP-999', status: 'passed' },
      { case: 'lixo', status: 'passed' }, { case: 'APP-2', status: 'inventado' },
    ],
  });
  assert.deepEqual([sent.applied, sent.ignored], [1, ['APP-999', 'lixo', 'APP-2']]);
  const forced = service.submitResults(app, root, 'APP', { run: run.name, newExecution: true, results: [{ case: 'APP-1', status: 'failed' }] });
  assert.equal(forced.execution.number, 2);
});

test('sem plano, entram os casos enviados', async () => {
  const { app, root, project, suite } = await withSuite();
  readyCase(app, root, suite, 'Um');
  readyCase(app, root, suite, 'Dois');
  service.createCase(app, root, project.id, suite.id, caseInput('Rascunho'));
  const send = (...keys: string[]) => service.submitResults(app, root, 'APP', { run: 'CI', results: keys.map((key) => ({ case: key, status: 'passed' })) });
  assert.partialDeepStrictEqual(send('APP-1'), { applied: 1, execution: { progress: { total: 1 } } });
  // Um caso novo entra na execução que já estava aberta; o rascunho, não.
  assert.partialDeepStrictEqual(send('APP-1', 'APP-2', 'APP-3'), {
    applied: 2, ignored: ['APP-3'], execution: { number: 1, progress: { total: 2 } },
  });
});

test('a API confere o acesso ao projeto', async () => {
  const { app, root, project, run } = await withRun();
  const outsider = await newMember(app, root, 'De fora', 'fora@batata.test');
  const viewer = await newViewer(app, root, project.id);
  const input = { run: run.name, results: [{ case: 'APP-1', status: 'passed' }] };
  // Quem não participa não descobre nem que o projeto existe.
  await fails(() => service.submitResults(app, outsider, 'APP', input), 'unknown_project');
  await fails(() => service.submitResults(app, viewer, 'APP', input), 'forbidden');
  await fails(() => service.submitResults(app, root, 'ZZZ', input), 'unknown_project');
});

test('abrir a run continua a execução até a versão mudar', async () => {
  const { app, root, project, suite } = await withSuite();
  readyCase(app, root, suite, 'Pronto');
  service.createCase(app, root, project.id, suite.id, caseInput('Rascunho'));
  await fails(() => service.openRun(app, root, 'APP', { name: 'Vazia', cases: ['APP-2'] }), 'run_empty');
  await fails(() => service.openRun(app, root, 'APP', { name: '', suite: 'Nada', plan: 'Nada' }), {
    name: 'err.required', suite: 'err.not_found', plan: 'err.not_found',
  });
  const open = (build: string) => service.openRun(app, root, 'APP', { name: 'Cupom', build, cases: ['APP-1', 'APP-2'] });
  const first = open('3.2.0');
  assert.deepEqual([first.ignored, first.execution.build], [['APP-2'], '3.2.0']);
  assert.equal(open('3.2.0').execution.id, first.execution.id);
  const next = open('3.2.1');
  assert.notEqual(next.execution.id, first.execution.id);
  assert.deepEqual([next.run.id, next.execution.build], [first.run.id, '3.2.1']);
  assert.ok(service.listVersions(app, root, project.id).includes('3.2.1'));
  assert.equal(service.openRun(app, root, 'APP', { name: 'Por suíte', suite: 'produto' }).execution.progress.total, 1);
});

// deliveries troca a rede por uma lista do que sairia.
function deliveries(app: service.App) {
  const sent: { url: string; headers: Record<string, string>; body: any; raw: string }[] = [];
  app.fetch = async (url, init) => {
    const raw = String(init!.body);
    sent.push({ url: String(url), headers: init!.headers as Record<string, string>, body: JSON.parse(raw), raw });
    return new Response(null, { status: 204 });
  };
  return sent;
}

test('o webhook sai assinado, e a entrega fica registrada', async () => {
  const { app, root, project, run, cases } = await withRun();
  const secret = 'segredo-do-webhook';
  service.createWebhook(app, root, project.id, { url: 'https://ci.exemplo.test/hook', secret, events: ['execution.closed'] });
  const sent = deliveries(app);
  service.createBug(app, root, project.id, bugInput('Não assinou este evento'));
  const { id } = service.startExecution(app, root, run.id);
  service.recordResult(app, root, id, cases[0].id, { status: 'passed' });
  service.closeExecution(app, root, id);
  await setImmediate();
  assert.equal(sent.length, 1);
  const [{ headers, body, raw }] = sent;
  assert.equal(headers['X-Batata-Event'], 'execution.closed');
  assert.equal(headers['X-Batata-Signature'], `sha256=${createHmac('sha256', secret).update(raw).digest('hex')}`);
  assert.partialDeepStrictEqual(body, { event: 'execution.closed', data: { run: run.name, passed: 1, pass_rate: 100 } });
  assert.equal(service.listWebhooks(app, root, project.id)[0].lastStatus, 204);

  app.fetch = async () => { throw new TypeError('fetch failed', { cause: new Error('connect ECONNREFUSED') }); };
  service.closeExecution(app, root, service.startExecution(app, root, run.id).id);
  await setImmediate();
  assert.partialDeepStrictEqual(service.listWebhooks(app, root, project.id)[0], { lastStatus: 0, lastError: 'connect ECONNREFUSED' });
});

test('webhooks são de quem gerencia o projeto', async () => {
  const { app, root, project } = await withSuite();
  const qa = await join(app, root, project.id, 'Membro', 'QA');
  const input: service.WebhookInput = { url: 'https://ci.exemplo.test', secret: '', events: [] };
  await fails(() => service.createWebhook(app, root, project.id, { ...input, url: 'javascript:alert(1)' }), { url: 'err.link' });
  await fails(() => service.listWebhooks(app, qa, project.id), 'forbidden');
  await fails(() => service.createWebhook(app, qa, project.id, input), 'forbidden');
});

test('cada aplicativo de conversa recebe o seu formato', async () => {
  const { app, root, project } = await withSuite();
  app.baseUrl = 'https://tcms.exemplo.com';
  for (const url of ['https://hooks.slack.com/services/x', 'https://discord.com/api/webhooks/1/abc']) {
    service.createWebhook(app, root, project.id, { url, secret: '', events: [] });
  }
  const sent = deliveries(app);
  service.createBug(app, root, project.id, bugInput('<!channel> caiu'));
  await setImmediate();
  const slack = sent.find((item) => item.url.includes('slack'))!.body;
  const discord = sent.find((item) => item.url.includes('discord'))!.body;
  for (const text of [slack.text, discord.content]) {
    assert.match(text, /APP-B1/);
    assert.match(text, /https:\/\/tcms\.exemplo\.com\/projects\//);
  }
  assert.ok(!slack.text.includes('<!channel>'), 'o título não pode notificar o canal inteiro');
  assert.deepEqual(discord.allowed_mentions, { parse: [] });
  assert.ok(!slack.data && !discord.data);
});
