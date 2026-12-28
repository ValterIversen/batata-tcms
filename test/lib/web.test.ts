import assert from 'node:assert/strict';
import { test } from 'node:test';

import { NotFoundError, ValidationError } from '../../lib/domain/index.ts';
import { csvResponse } from '../../lib/web/csv.ts';
import { textOn } from '../../lib/web/format.ts';
import { paginate } from '../../lib/web/pager.ts';
import { isActive, switchUrl } from '../../lib/web/sections.ts';
import { matchTags } from '../../lib/web/tagsearch.ts';

test('o texto dos botões continua legível na cor da organização', () => {
  for (const color of ['#2563eb', '#7c3aed', '#000000']) assert.equal(textOn(color), '#ffffff', color);
  for (const color of ['#fe7f00', '#facc15', '#ffffff']) assert.equal(textOn(color), '#0f172a', color);
});

test('as sugestões de tag ignoram acento e o que já está no campo', () => {
  const tags = [{ name: 'cartão' }, { name: 'checkout' }, { name: 'rn-01', hint: 'Um cartão por pedido' }, { name: 'cupom' }];
  const names = (value: string, caret = value.length) => matchTags(tags, value, caret).map(({ name }) => name);
  assert.deepEqual(names('cartao'), ['cartão', 'rn-01']);
  assert.deepEqual(names('checkout, c'), ['cartão', 'cupom', 'rn-01']);
  assert.deepEqual(names('ch, cupom', 2), ['checkout'], 'o cursor está na primeira tag');
});

test('a página pedida fica dentro da lista', () => {
  const pager = (page: string) => paginate('/bugs', new URLSearchParams({ q: 'cupom', page }), 120, 50);
  assert.deepEqual([pager('2').first, pager('2').last, pager('2').range], [51, 100, { limit: 50, offset: 50 }]);
  assert.deepEqual(['0', '-3', 'x', '99'].map((page) => pager(page).page), [1, 1, 1, 3]);
  assert.equal(pager('1').url(3), '/bugs?q=cupom&page=3');
  assert.equal(paginate('/bugs', new URLSearchParams(), 0, 50).page, 1);
});

test('trocar de projeto mantém a seção', () => {
  const to = { id: 2, name: 'Portal', key: 'WEB', home: '/projects/2/cases', canReports: false, canManage: false };
  assert.equal(switchUrl('/projects/1/bugs/7/edit', to), '/projects/2/bugs');
  assert.equal(switchUrl('/projects/1/reports', to), '/projects/2/cases');
  assert.equal(switchUrl('/projects/1/reports', { ...to, canReports: true }), '/projects/2/reports');
  assert.equal(switchUrl('/', to), '/projects/2');
  assert.ok(isActive('/projects/1/bugs/7', '/projects/1/bugs') && !isActive('/projects/1/bugs', '/projects/1'));
});

test('a planilha protege o separador e as quebras', async () => {
  const bytes = new Uint8Array(await csvResponse('x.csv', [['Título', 'Nota'], ['A; "B"', 'linha 1\nlinha 2']]).arrayBuffer());
  assert.deepEqual([...bytes.subarray(0, 3)], [0xef, 0xbb, 0xbf], 'o BOM que o Excel procura');
  assert.equal(new TextDecoder().decode(bytes), 'Título;Nota\n"A; ""B""";"linha 1\nlinha 2"\n');
});

// O Next carrega cada módulo mais de uma vez, e um erro de uma cópia precisa ser
// reconhecido pela outra.
test('os erros se reconhecem entre cópias do módulo', async () => {
  const copy: typeof import('../../lib/domain/index.ts') = await import(`../../lib/domain/validate.ts?${'copia'}`);
  assert.notEqual(copy.NotFoundError, NotFoundError);
  assert.ok(new copy.NotFoundError() instanceof NotFoundError);
  assert.ok(!(new copy.NotFoundError() instanceof ValidationError));
  assert.ok(!(new Error('outro') instanceof NotFoundError));
});
