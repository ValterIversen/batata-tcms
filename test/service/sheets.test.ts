import assert from 'node:assert/strict';
import fs from 'node:fs';
import { test } from 'node:test';

import * as service from '../../lib/service/index.ts';
import { fails, newViewer, withSuite } from '../helpers.ts';

const text = (value: string) => Buffer.from(value);

test('importar a planilha que o Excel em português salva', async () => {
  const { app, root, project } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  service.createTestAccount(app, root, project.id, { name: 'Assinante', login: 'a', password: '', environment: '', notes: '' });
  // Ponto e vírgula, acentos do Windows e quebras de linha dentro da célula.
  const content = Buffer.from([
    'Suíte;Título *;Passos;Resultado esperado;Prioridade;Módulo;Contas de teste;Automatizado;Responsável',
    'Produto / Cupom;Cupom vencido;"1. Abrir o carrinho\r\n2. Aplicar o cupom\r\ndo ano passado";"2. Mostra o aviso";Crítica;"cupom, checkout";assinante;sim;Ana',
    'Produto / Cupom;Cupom válido;"Abrir\r\nAplicar";Desconto;;;;;',
    'Produto / Cupom;Um passo por linha;Abrir;Abriu;;;;;',
    ';;Fechar;Fechou;;;;;',
    ';;;;;;;;',
    ';Sem suíte;Abrir;Abriu;baixa;;;;',
  ].join('\r\n'), 'latin1');

  await fails(() => service.previewCaseSheet(app, viewer, project.id, content, 'Importados'), 'forbidden');
  const sheet = service.previewCaseSheet(app, root, project.id, content, 'Importados');
  assert.deepEqual(sheet.problems, []);
  assert.equal(service.newCases(sheet), 4);
  assert.deepEqual(sheet.newSuites, ['Produto / Cupom', 'Importados']);
  assert.deepEqual(sheet.ignored, ['Responsável']);
  assert.equal(service.countCases(app, root, project.id), 0, 'a prévia não grava');

  assert.equal(service.importCaseSheet(app, root, project.id, content, 'Importados'), 4);
  const read = (key: string) => service.caseByKey(app, root, 'APP', key).version;
  const first = read('APP-1');
  assert.deepEqual(first.steps, [
    { position: 0, action: 'Abrir o carrinho', expected: '' },
    { position: 1, action: 'Aplicar o cupom\ndo ano passado', expected: 'Mostra o aviso' },
  ]);
  assert.deepEqual([first.status, first.priority, first.automated, first.accounts.length], ['draft', 'critical', true, 1]);
  assert.deepEqual(first.tags, ['checkout', 'cupom']);
  assert.deepEqual(read('APP-2').steps.map((step) => step.expected), ['', 'Desconto'], 'um resultado só vale para o último passo');
  assert.deepEqual(read('APP-3').steps[1], { position: 1, action: 'Fechar', expected: 'Fechou' });
  assert.equal(service.importCaseSheet(app, root, project.id, content, 'Importados'), 0, 'importar de novo não duplica');
});

test('os problemas apontam a linha da planilha', async () => {
  const { app, root, project } = await withSuite();
  const content = text('title,suite,steps,expected,priority,type\n'
    + 'Certo,Login,Abrir,Abriu,high,\n'
    + 'Duas linhas,Login,"1. Abrir\n2. Fechar",Abriu,,\n'
    + 'Sem passos,Login,,,urgente,\n'
    + '"Com quebra",Login,"1. Um\n2. Dois","1. A\n2. B\n3. C",low,Inexistente\n');
  assert.deepEqual(service.previewCaseSheet(app, root, project.id, content, 'Importados').problems, [
    { line: 4, field: 'priority', key: 'err.sheet_option' },
    { line: 4, field: 'steps', key: 'err.steps_required' },
    { line: 5, field: 'expected', key: 'err.sheet_steps' },
    { line: 5, field: 'type', key: 'err.not_found' },
  ]);
  await fails(() => service.importCaseSheet(app, root, project.id, content, 'Importados'), { file: 'err.sheet_problems' });
  assert.equal(service.countCases(app, root, project.id), 0);
});

test('aspas no meio do texto e células vazias no fim não atrapalham', async () => {
  const { app, root, project } = await withSuite();
  const sheet = service.previewCaseSheet(app, root, project.id, text('titulo,passos,tags\nTela de 5" aberta,"Clicar em ""Salvar""",\n"Fim, sem quebra",Abrir,'), 'X');
  assert.deepEqual(sheet.cases.map((row) => [row.title, row.steps[0].action]), [['Tela de 5" aberta', 'Clicar em "Salvar"'], ['Fim, sem quebra', 'Abrir']]);
});

test('arquivos que não são uma planilha de casos', async () => {
  const { app, root, project } = await withSuite();
  for (const [content, key] of [
    [text(''), 'err.sheet_unreadable'],
    [text('titulo;passos\n'), 'err.sheet_empty'],
    [text('nome do cliente;idade\nAna;30\n'), 'err.sheet_no_title'],
    [Buffer.from('\x89PNG\r\n\x1a\n\x00\x00', 'latin1'), 'err.sheet_no_title'],
    [text('x'.repeat(service.maxSheetBytes + 1)), 'err.sheet_too_large'],
    [text(`titulo;passos\n${'a;b\nc;d\n'.repeat(2501)}`), 'err.sheet_too_many'],
  ] as const) await fails(() => service.previewCaseSheet(app, root, project.id, content, 'Importados'), { file: key }, key);
});

// Importar milhares de casos precisa caber em uma requisição.
test('planilha grande', async () => {
  const { app, root, project } = await withSuite();
  const rows = Array.from({ length: 1500 }, (_, i) => `Caso ${i}\tMódulo ${i % 20}\tAbrir\n`);
  assert.equal(service.importCaseSheet(app, root, project.id, text(`titulo\tsuite\tpassos\n${rows.join('')}`), 'Importados'), 1500);
});

test('o limite de níveis vale para a planilha e para a API', async () => {
  const { app, root, project } = await withSuite();
  const sheet = service.previewCaseSheet(app, root, project.id, text(`titulo;suite;passos\nFundo;${'a/'.repeat(31)};Abrir\n`), 'Importados');
  assert.deepEqual(sheet.problems, [{ line: 2, field: 'suite', key: 'err.suite_depth' }]);
  const draft = { title: 'Fundo', priority: '', steps: [{ action: 'Abrir', expected: '' }], suite: Array(31).fill('a') };
  await fails(() => service.createCases(app, root, project.id, [draft]), { suite: 'err.suite_depth' });
});

test('importar do TestLink', async () => {
  const { app, root, project } = await withSuite();
  const content = fs.readFileSync(new URL('../testdata/testlink.xml', import.meta.url));
  const sheet = service.previewCaseSheet(app, root, project.id, content, 'Importados');
  assert.deepEqual(sheet.problems, []);
  assert.equal(service.newCases(sheet), 4);
  assert.deepEqual(sheet.testLink, {
    noSteps: 1, obsolete: 1, noKeywords: false, leftOut: ['suites', 'images', 'attachments', 'duration', 'relations'],
  });
  // A barra faz parte do nome da suíte, e não separa dois níveis.
  assert.deepEqual(sheet.newSuites, ['Checkout / Cupom/Vale-presente', 'Frete']);
  assert.equal(sheet.cases[0].line, 13);

  assert.equal(service.importCaseSheet(app, root, project.id, content, 'Importados'), 4);
  assert.deepEqual(
    service.listSuitesFlat(app, root, project.id).map((node) => '-'.repeat(node.depth) + node.suite.name),
    ['Produto', 'Checkout', '-Cupom/Vale-presente', 'Frete'],
  );
  const read = (key: string) => {
    const { title, status, priority, automated, description, preconditions, tags, steps } = service.caseByKey(app, root, 'APP', key).version;
    return { title, status, priority, automated, description, preconditions, tags, steps: steps.map((step) => [step.action, step.expected]) };
  };
  assert.deepEqual(read('APP-1'), {
    title: 'Recusar cupom vencido & avisar', status: 'draft', priority: 'high', automated: true,
    description: 'O cupom não vale depois da data.\n\nNavegador: Chrome\nREQ-2: Validade do cupom\nTestLink: LOJA-7',
    preconditions: '- Carrinho com um produto\n- Cupom VERAO23, vencido',
    tags: ['cupom', 'regressão completa'],
    steps: [['Aplicar o cupom VERAO23', 'Aparece o aviso:\n"Cupom vencido"\n[img]'], ['Concluir a compra', '']],
  });
  const rest = { status: 'draft', preconditions: '', tags: [] };
  assert.partialDeepStrictEqual(read('APP-2'), {
    ...rest, title: 'Cupom em dobro', description: 'TestLink: 8', priority: 'low', automated: false, steps: [['Cupom em dobro', '']],
  });
  // O TestLink deixa dois casos da mesma suíte com o mesmo título.
  assert.partialDeepStrictEqual(read('APP-3'), {
    title: 'Cupom em dobro (2)', description: 'Texto do editor simples\nem duas linhas\n\nTestLink: 9', priority: 'medium',
    automated: false, steps: [['Aplicar dois cupons', 'Só vale o primeiro']],
  });
  // Antes da versão 1.9 os passos eram um texto só.
  assert.partialDeepStrictEqual(read('APP-4'), {
    title: 'Calcular o frete', description: 'TestLink: 11', priority: 'medium', automated: true,
    steps: [['1. Informar o CEP\n2. Escolher a entrega', 'O total muda']],
  });
  assert.equal(service.importCaseSheet(app, root, project.id, content, 'Importados'), 0);
});

const one = (name: string, body: string) => `<testcases><testcase internalid="1" name="${name}">${body}</testcase></testcases>`;

test('variações do XML do TestLink', async () => {
  const { app, root, project } = await withSuite();
  const preview = (content: string, encoding: BufferEncoding = 'utf8') =>
    service.previewCaseSheet(app, root, project.id, Buffer.from(content, encoding), 'Importados');
  for (const [content, encoding, title, description] of [
    // Só os casos de uma suíte: ela não vem no arquivo.
    [`\n${one('Sem suíte', '<summary/>')}`, 'utf8', 'Sem suíte', ''],
    [`<?xml version="1.0" encoding="ISO-8859-1"?>${one('Ação', '<summary>Preço em \x80</summary>')}`, 'latin1', 'Ação', 'Preço em €'],
    [one('Ação', '<summary><![CDATA[<p>Um\x0bdois\x02</p>]]></summary>'), 'utf8', 'Ação', 'Umdois'],
    [one('Ação', '<summary>Um&nbsp;dois &eacute;</summary>'), 'utf8', 'Ação', 'Um dois é'],
    [one('Ação', '<summary><![CDATA[Veja [tlInlineImage]12[/tlInlineImage]]]></summary>'), 'utf8', 'Ação', 'Veja [img]'],
  ] as const) {
    const sheet = preview(content, encoding);
    assert.deepEqual(sheet.cases.map((row) => [row.title, row.description, row.suite]), [[title, description, ['Importados']]]);
    assert.ok(sheet.testLink!.noKeywords);
  }
  const broken = Buffer.concat([
    text(`<?xml version="1.0" encoding="UTF-8"?><testcases><testcase name="Ação válida"><summary>até aqui `),
    Buffer.from([0xc3]), text('</summary></testcase></testcases>'),
  ]);
  assert.equal(service.previewCaseSheet(app, root, project.id, broken, 'X').cases[0].description, 'até aqui \ufffd');

  // Tudo obsoleto não é um arquivo errado: a prévia explica.
  const old = preview(one('Velho', '<status>5</status>'));
  assert.deepEqual([old.cases.length, old.testLink!.obsolete], [0, 1]);
  // Um título repetido não se perde, nem quando o número dele já tem dono.
  const repeated = preview('<testcases><testcase name="A"/><testcase name="A"/><testcase name="A (2)"/><testcase name="a"/></testcases>');
  assert.deepEqual(repeated.cases.map((row) => row.title), ['A', 'A (2)', 'A (2) (2)', 'a (3)']);
  assert.equal(service.newCases(repeated), 4);

  for (const [content, key] of [
    ['<testsuite name="Checkout"><testcase name="A">', 'err.testlink_unreadable'],
    ['<!DOCTYPE html><html><body><br></body></html>', 'err.testlink_unreadable'],
    [`<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd">]>${one('A', '<summary>&x;</summary>')}`, 'err.testlink_unreadable'],
    ['<testsuite name="Checkout"><details/></testsuite>', 'err.testlink_empty'],
    ['<requirement-specification><requirement/></requirement-specification>', 'err.testlink_empty'],
    ['<testsuites><testsuite name="cart"><testcase classname="cart" name="total" time="0.1"/></testsuite></testsuites>', 'err.testlink_empty'],
    [`${'<testsuite name="a">'.repeat(31)}<testcase name="b"/>${'</testsuite>'.repeat(31)}`, 'err.suite_depth'],
    [`<testcases>${'<testcase name="a"/>'.repeat(5001)}</testcases>`, 'err.sheet_too_many'],
  ]) await fails(() => preview(content), { file: key }, content.slice(0, 60));
});
