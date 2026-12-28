import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { strFromU8, unzipSync } from 'fflate';

import * as service from '../../lib/service/index.ts';
import { demo } from '../demo.ts';
import { actions, baseUrl, file, newSite, type Browser } from './site.ts';

const previewSheet = actions.find(({ name }) => name === 'cases#previewSheet')!;

// preview envia o arquivo como a tela faz e devolve o que ela mostra acima do formulário.
async function preview(browser: Browser, projectId: number, name: string, content: string): Promise<string> {
  const { status, text } = await browser.send(previewSheet, [projectId, {}, '$K1'], { file: file(name, content) });
  assert.equal(status, 200);
  return text;
}

const includes = (text: string, ...parts: string[]) => {
  for (const part of parts) assert.ok(text.includes(part), `faltou ${JSON.stringify(part)} em ${text.slice(0, 3000)}`);
};

test('importar uma planilha', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.enter(root, project.id, 'QA');
  const path = `/projects/${project.id}/cases/import`;
  const count = () => service.countCases(app, root, project.id, {});
  const before = count();

  // O modelo que o sistema entrega precisa entrar sem nenhum ajuste.
  const template = await (await browser.fetch(`${path}/template.csv`)).text();
  includes(template, 'Suíte;Título;');
  const shown = await preview(browser, project.id, 'casos.csv', template);
  includes(shown, 'Recusar cupom vencido', 'Casos novos: 1', 'Importar 1 caso(s)', 'Suítes que serão criadas: Checkout / Cupom');
  assert.ok(!shown.includes('Colunas ignoradas'));
  assert.equal(count(), before, 'a prévia não pode gravar nada');

  await browser.call('cases#importSheet', [project.id], { content: template });
  (await browser.open(`/projects/${project.id}/cases?status=draft`)).has('1 caso(s) importado(s) como rascunho', 'Recusar cupom vencido');
  assert.equal(count(), before + 1);
  const { version } = service.caseByKey(app, root, 'APP', 'APP-2');
  assert.deepEqual([version.steps.length, version.steps[1].expected], [2, 'O valor cobrado é o cheio']);

  const problem = await preview(browser, project.id, 'casos.csv', 'titulo;passos;prioridade\nSem passos;;urgente\n');
  includes(problem, 'Linha 2, Passos: Informe ao menos um passo.');
  assert.ok(!problem.includes('Importar 1 caso(s)'), 'com problema, não deixa importar');
  includes(await preview(browser, project.id, 'foto.csv', '\x89PNG\x00'), 'Não encontrei a coluna Título');
});

test('importar do TestLink', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.enter(root, project.id, 'QA');
  const content = readFileSync(new URL('../testdata/testlink.xml', import.meta.url), 'utf8');
  const shown = await preview(browser, project.id, 'loja.testsuite-deep.xml', content);
  includes(shown, 'Casos novos: 4', 'Suítes que serão criadas: Checkout / Cupom/Vale-presente, Frete', 'Sem passos no TestLink: 1.',
    'Obsoletos no TestLink, que ficam de fora: 1', 'Recusar cupom vencido & avisar', 'Cupom em dobro (2)', 'Importar 4 caso(s)');
  assert.ok(!shown.includes('O arquivo não traz palavras-chave'));

  await browser.call('cases#importSheet', [project.id], { content });
  (await browser.open(`/projects/${project.id}/cases?status=draft`)).has('4 caso(s) importado(s) como rascunho');
  const { version } = service.caseByKey(app, root, 'APP', 'APP-2');
  assert.equal(version.title, 'Recusar cupom vencido & avisar');
  assert.ok(version.description.endsWith('TestLink: LOJA-7'));

  const junit = '<testsuite name="cart" tests="1"><testcase classname="cart" name="total"/></testsuite>';
  includes(await preview(browser, project.id, 'junit.xml', junit), 'Não encontrei casos de teste do TestLink neste XML');
});

test('a skill do agente vem com o endereço e o projeto', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  await browser.login(root.email);
  const response = await browser.fetch(`/projects/${project.id}/agent/skill.zip`);
  const files = unzipSync(new Uint8Array(await response.arrayBuffer()));
  assert.deepEqual(Object.keys(files), ['batata-app/SKILL.md']);
  const skill = strFromU8(files['batata-app/SKILL.md']);
  assert.ok(skill.includes(`${baseUrl}/api/v1`) && skill.includes('name: batata-app\n'));
});
