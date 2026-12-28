import assert from 'node:assert/strict';
import { test } from 'node:test';

import { csvPrompt, skill } from '../../lib/agentkit/index.ts';
import { openApiSpec, routes } from '../../lib/api/index.ts';
import * as service from '../../lib/service/index.ts';
import { withDemo } from '../demo.ts';
import { baseUrl, newAgent, send } from './client.ts';

interface Spec {
  paths: Record<string, Record<string, { responses: Record<string, { content?: object }> }>>;
  components: Record<string, Record<string, unknown>>;
}

// A documentação e as rotas da API precisam contar a mesma história.
test('a OpenAPI bate com as rotas', async () => {
  const { app } = await withDemo();
  const text = await (await send(app, 'GET', '/openapi.json')).text();
  assert.equal(text, openApiSpec());
  const spec: Spec = JSON.parse(text);
  for (const [, group, name] of text.matchAll(/"\$ref": "#\/components\/(\w+)\/(\w+)"/g)) {
    assert.ok(spec.components[group]?.[name], `a referência ${group}/${name} não existe`);
  }

  const documented: string[] = [];
  for (const [path, methods] of Object.entries(spec.paths)) {
    for (const [method, { responses }] of Object.entries(methods)) {
      documented.push(`${method.toUpperCase()} ${path}`);
      // Sem o formato da resposta, quem lê a documentação adivinha os campos.
      for (const [code, response] of Object.entries(responses)) {
        assert.ok(!code.startsWith('2') || response.content, `${method} ${path}: a resposta ${code} não diz o que devolve`);
      }
    }
  }
  assert.deepEqual(documented.sort(), routes.map((route) => `${route.method} ${route.path}`).sort());

  for (const { method, path } of routes) {
    assert.equal((await send(app, method, path.replace(/\{\w+\}/g, '1'))).status, 401, `${method} ${path} sem token`);
  }
});

// Os exemplos da skill são o que o agente copia: rodam aqui de verdade, na ordem em que
// aparecem.
for (const locale of ['pt-BR', 'en']) {
  test(`os exemplos da skill funcionam em ${locale}`, async () => {
    const { app, root, project } = await withDemo();
    for (const name of ['Cliente novo', 'New customer']) service.createTestAccount(app, root, project.id, { name, login: 'novo' });
    service.addCasesToPlan(app, root, service.createTestPlan(app, root, project.id, 'Regression').id, {});
    const agent = newAgent(app, root);

    const text = skill(locale, { id: project.id, key: 'APP', name: 'Aplicativo "novo"' }, baseUrl);
    assert.doesNotMatch(text, /\{\{|undefined/);
    assert.match(text, /description: "/, 'a descrição precisa ir entre aspas');

    let execution = '1';
    const real = (value: string) => value.replaceAll('APP-12', 'APP-1').replaceAll('APP-B7', 'APP-B1')
      .replaceAll('executions/ID', `executions/${execution}`).replaceAll('"execution_id": 34', `"execution_id": ${execution}`);
    const calls = [...text.matchAll(/curl -sS (?:-X (\w+) )?"[^"]*\/api\/v1(\/[^"]+)"([\s\S]*?)(?:\n\n|\n```)/g)];
    assert.equal(calls.length, 13);
    for (const [, method = 'GET', example, rest] of calls) {
      const path = real(example);
      if (rest.includes('-F ')) {
        await agent.attach(path, 'evidencia.mp4', 'video');
        continue;
      }
      const raw = (/-d '([\s\S]*?)'/.exec(rest) ?? /<<'JSON'\n([\s\S]*?)\nJSON/.exec(rest))?.[1];
      const opensRun = path.endsWith('/runs');
      const out = await agent.call(method, path, method === 'POST' && !opensRun ? 201 : 200, raw && JSON.parse(real(raw)));
      if (opensRun) execution = String(out.execution.id);
    }
    for (const [, path] of text.matchAll(/`GET (\/projects\/[^`]+)`/g)) await agent.request(200, 'GET', real(path));
    await agent.call('POST', real('/projects/APP/executions/ID/close'), 200);
  });
}

// A resposta de um chat com o pedido pronto precisa entrar pela importação.
test('o pedido de planilha bate com a importação', async () => {
  const { app, root, project } = await withDemo();
  for (const [locale, row] of Object.entries({
    'pt-BR': 'Checkout / Cupom;Cupom;Confere;Carrinho;VERAO23;Alta;cupom;"1. A\n2. B";"1. C\n2. D"',
    en: 'Checkout / Coupon,Coupon,Checks,Cart,SUMMER23,High,coupon,"1. A\n2. B","1. C\n2. D"',
  })) {
    const header = csvPrompt(locale).split('\n')[2];
    const sheet = service.previewCaseSheet(app, root, project.id, Buffer.from(`${header}\n${row}`), 'Importados');
    assert.deepEqual([sheet.problems, sheet.ignored, service.newCases(sheet)], [[], [], 1], locale);
  }
});
