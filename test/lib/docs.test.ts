import assert from 'node:assert/strict';
import { test } from 'node:test';

import { unzipSync } from 'fflate';

import { skill, skillZip } from '../../lib/agentkit/index.ts';
import {
  allRules, clean, diff, docTemplates, exportDocs, findRules, render, ruleChanges, ruleHistory, templateBody,
} from '../../lib/docs/index.ts';
import type { Attachment, DocPage, DocVersion } from '../../lib/domain/index.ts';

const lines = (...parts: string[]) => parts.join('\n');

test('o HTML da página é seguro e tem âncoras', () => {
  const { html, headings } = render(lines(
    'Texto **forte** <script>alert(1)</script> [clique](javascript:alert(1))', '',
    '## Regras de negócio', '',
    '- **RN-01** Desconto máximo de 30%', '- rn 2: outra forma de escrever', '',
    'RN-03 em um parágrafo.', '',
    '### RN-04 Como título', '',
    '| Código | Regra |', '| --- | --- |', '| RN-05 | Na tabela |', '',
    '## Regras de negócio', '',
    '- [x] feito', '',
    'Linha um', 'linha dois',
  ));
  for (const unwanted of ['<script', 'href="javascript:', 'alert(1)</script>']) assert.ok(!html.includes(unwanted), html);
  for (const wanted of [
    '<strong>forte</strong>', '<h2 id="regras-de-negocio">', '<h2 id="regras-de-negocio-2">', '<li id="rn-01">', '<li id="rn-2">',
    '<p id="rn-03">', '<h3 id="rn-04">', '<td id="rn-05">', 'type="checkbox"', 'Linha um<br>',
  ]) assert.ok(html.includes(wanted), `faltou ${wanted} em:\n${html}`);
  assert.deepEqual(headings, [
    { id: 'regras-de-negocio', text: 'Regras de negócio', level: 2 },
    { id: 'rn-04', text: 'RN-04 Como título', level: 3 },
    { id: 'regras-de-negocio-2', text: 'Regras de negócio', level: 2 },
  ]);
});

test('o texto salvo não repete o que a página já mostra', () => {
  for (const body of [
    '# Cupom de Desconto\n\nTexto.',
    '---\ntitle: "Cupom"\nversion: 3\n---\n\n# Cupom de desconto\r\n\r\nTexto.\r\n',
    'Texto.',
  ]) assert.equal(clean('Cupom de desconto', body), 'Texto.');
  // Uma linha separadora no começo não é cabeçalho, e outro título fica.
  for (const body of ['---\n\nTexto\n\n---\n\nFim', '# Outro título\n\nTexto']) assert.equal(clean('Cupom', body), body);
});

test('a comparação mostra só o que mudou', () => {
  const before = 'um\ndois\ntrês\nquatro\ncinco\nseis\nsete\noito\nnove\ndez';
  const after = `${before.replace('cinco', 'cinco e meio')}\nonze`.replaceAll('\n', '\r\n');
  assert.deepEqual(diff(before, after).map((line) => `${line.kind}:${line.text}`), [
    'skipped:', 'same:dois', 'same:três', 'same:quatro', 'removed:cinco', 'added:cinco e meio',
    'same:seis', 'same:sete', 'same:oito', 'same:nove', 'same:dez', 'added:onze',
  ]);
  assert.deepEqual(diff('igual\n', 'igual'), []);
  assert.deepEqual(diff('', 'novo').map((line) => line.kind), ['added']);
  // Um texto enorme trocado por inteiro não pode travar a tela.
  const huge = diff('a\n'.repeat(3000), 'b\n'.repeat(3000));
  assert.deepEqual([huge.length, huge[0].kind, huge[5999].kind], [6000, 'removed', 'added']);
});

test('os modelos existem nos dois idiomas', () => {
  for (const name of docTemplates) {
    const [pt, en] = [templateBody(name, 'pt-BR'), templateBody(name, 'en')];
    assert.notEqual(pt, en);
    assert.match(render(pt).html, /id="rn-01"/);
    assert.match(render(en).html, /id="br-01"/);
  }
  assert.equal(templateBody('../secret', 'en'), '');
});

test('as regras são achadas onde quer que estejam', () => {
  const rules = findRules(lines(
    'O cupom dá desconto. RN-09 no meio do texto não é regra.', '',
    '- **RN-01** Um cupom por pedido.', '- **RN-02** Desconto máximo de', '  30% do total.', '  - Vale também no aplicativo.',
    '- Item comum', '  - **RN-03** Regra dentro de um item comum.', '',
    '| Código | Regra |', '| --- | --- |', '| RN-04 | Frete grátis acima de R$ 200 |', '',
    'RN-05 Um parágrafo solto também vale.', '',
    '### RN-10 Cupom vencido', '', 'É recusado com o aviso "Cupom vencido".', '',
    '### Outro assunto', '',
    '- **RN-01** Repetida, fica a primeira.', '- **rn 6** Escrita de outro jeito.',
  ));
  assert.deepEqual(rules, [
    { id: 'rn-01', code: 'RN-01', number: 1, text: 'RN-01 Um cupom por pedido.' },
    { id: 'rn-02', code: 'RN-02', number: 2, text: 'RN-02 Desconto máximo de 30% do total. Vale também no aplicativo.' },
    { id: 'rn-03', code: 'RN-03', number: 3, text: 'RN-03 Regra dentro de um item comum.' },
    { id: 'rn-04', code: 'RN-04', number: 4, text: 'RN-04 | Frete grátis acima de R$ 200' },
    { id: 'rn-05', code: 'RN-05', number: 5, text: 'RN-05 Um parágrafo solto também vale.' },
    { id: 'rn-10', code: 'RN-10', number: 10, text: 'RN-10 Cupom vencido É recusado com o aviso "Cupom vencido".' },
    { id: 'rn-6', code: 'RN-6', number: 6, text: 'rn 6 Escrita de outro jeito.' },
  ]);
  assert.deepEqual(findRules('Sem regras aqui.\n\n- item'), []);
});

test('mudanças e história das regras', () => {
  const v1 = '- **RN-01** Um cupom por pedido.\n- **RN-02** Desconto de até 30%.';
  // Só a formatação mudou na RN-01: o texto da regra é o mesmo.
  const v2 = '- RN-01 Um cupom por pedido.\n- **RN-02** Desconto de até 40%.\n- **RN-03** Não vale no frete.';
  const v3 = '- **RN-02** Desconto de até 40%.\n- **RN-03** Não vale no frete.';
  assert.deepEqual(ruleChanges(v1, v2), [
    { id: 'rn-02', code: 'RN-02', kind: 'changed', before: 'RN-02 Desconto de até 30%.', after: 'RN-02 Desconto de até 40%.' },
    { id: 'rn-03', code: 'RN-03', kind: 'added', before: '', after: 'RN-03 Não vale no frete.' },
  ]);
  assert.deepEqual(ruleChanges(v2, v3).map((change) => [change.kind, change.before]), [['removed', 'RN-01 Um cupom por pedido.']]);
  // Da versão mais nova para a mais antiga, como na tela.
  const versions = [v3, v2, v1].map((body, i) => ({ number: 3 - i, body }) as DocVersion);
  const history = (id: string) => ruleHistory(versions, id).map((step) => [step.version.number, step.change.kind]);
  assert.deepEqual(history('rn-02'), [[2, 'changed'], [1, 'added']]);
  assert.deepEqual(history('rn-01'), [[3, 'removed'], [1, 'added']]);
  // A RN-01 saiu, mas continua na lista para contar a história dela.
  assert.deepEqual(allRules([{ body: `- **RN-10** Nova.\n${v3}` }, ...versions]).map((rule) => rule.code), ['RN-01', 'RN-02', 'RN-03', 'RN-10']);
});

const unzip = async (stream: ReadableStream): Promise<Record<string, string>> =>
  Object.fromEntries(Object.entries(unzipSync(await new Response(stream).bytes())).map(([name, data]) => [name, Buffer.from(data).toString()]));

test('a exportação tem pastas e links entre os arquivos', async () => {
  const at = new Date('2026-12-21T12:00:00Z');
  const page = (id: number, parentId: number | null, title: string, body = '', extra: Partial<DocPage> = {}) =>
    ({ id, parentId, title, body, version: 1, tags: [], updatedAt: at, reviewedAt: null, lastChange: null, ...extra }) as DocPage;
  const files = await unzip(exportDocs({
    indexTitle: 'Documentação da Loja',
    baseUrl: 'https://tcms.empresa.com',
    pages: [
      page(1, null, 'Checkout', 'Veja [cupom](/projects/1/docs/2#rn-01) e [frete](https://tcms.empresa.com/projects/1/docs/3).\n\n![Tela](/attachments/9)', {
        version: 2, reviewedAt: at, tags: ['checkout'],
      }),
      page(2, 1, 'Cupom de desconto', 'Volta para [checkout](/projects/1/docs/1), [fora](https://outro.com/projects/1/docs/1), [some](/projects/1/docs/99).\n![Tela](/attachments/9)\n![Sumiu](/attachments/10)'),
      page(3, null, 'README', 'Frete'),
      page(4, 1, 'Cupom de desconto!'),
      page(5, null, '結帳'),
    ],
    open: (id) => id === 9
      ? { attachment: { id, filename: 'Tela Inicial.PNG', createdAt: at } as Attachment, content: async function* () { yield Buffer.from('imagem'); } }
      : null,
  }));
  const want: Record<string, string[]> = {
    'README.md': ['# Documentação da Loja', '- [Checkout](checkout/README.md)\n  - [Cupom de desconto](checkout/cupom-de-desconto.md)', '(readme-2.md)'],
    'checkout/README.md': [
      'title: "Checkout"', 'tags: ["checkout"]', 'version: 2', 'reviewed: 2026-12-21', '# Checkout\n',
      '[cupom](cupom-de-desconto.md#rn-01)', '[frete](../readme-2.md)', '![Tela](../anexos/9-tela-inicial.png)',
    ],
    'checkout/cupom-de-desconto.md': [
      '[checkout](README.md)', '(https://outro.com/projects/1/docs/1)', '(/projects/1/docs/99)', '(../anexos/9-tela-inicial.png)', '(/attachments/10)',
    ],
    'checkout/cupom-de-desconto-2.md': ['# Cupom de desconto!'],
    'readme-2.md': ['Frete'],
    'pagina-5.md': ['# 結帳'],
    'anexos/9-tela-inicial.png': ['imagem'],
  };
  assert.deepEqual(Object.keys(files).sort(), Object.keys(want).sort());
  for (const [name, parts] of Object.entries(want)) for (const part of parts) assert.ok(files[name].includes(part), `${name} sem ${part}:\n${files[name]}`);
});

test('a skill do agente leva os dados do projeto', async () => {
  const project = { id: 7, key: 'LOJA', name: 'Loja "Nova"\n{{Key}}' };
  for (const locale of ['pt-BR', 'en']) {
    const text = skill(locale, project, 'https://tcms.empresa.com');
    assert.match(text, /^---\nname: batata-loja\n/);
    const description = /^description: (".*")$/m.exec(text);
    assert.ok(description && JSON.parse(description[1]).includes('Loja "Nova" {{Key}}'), text.slice(0, 600));
    assert.ok(text.includes('https://tcms.empresa.com') && !/\{\{(BaseURL|ID|Slug|quote)/.test(text));
  }
  assert.deepEqual(Object.keys(await unzip(skillZip('en', project, 'https://x.test', new Date()))), ['batata-loja/SKILL.md']);
});
