import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  allowedPermissions, bugMoves, buildSuiteTree, can, canEditBug, canEditPlan, canView, caseKey, cleanSteps, countCovered, decodeEvents,
  decodePermissions, emptyProgress, encodeEvents, encodePermissions, executedCount, initialProfiles, isCovered, isDone, linkRules,
  memberAccess, moduleTags, nextPendingCase, noAccess, normalizePermissions, normalizeTags, noProfile, parseBugKey, parseCaseKey,
  passRate, percent, permissions, rootAccess, ruleStatement, subscribes, suiteDescendants, tagRules, unknownRules, validWebhookUrl,
  webhookEvents,
  type Bug, type BugStatus, type DocPage, type PageRules, type Permission, type Result, type Suite, type TagLinks, type Webhook,
} from '../../lib/domain/index.ts';

test('chave de caso e de bug', () => {
  assert.equal(caseKey('APP', 123), 'APP-123');
  for (const [input, want] of Object.entries({
    'APP-12': 12, 'app-12': 12, 12: 12, ' APP-7 ': 7, 'APP-': null, '': null, 'APP-0': null, 'WEB-12': null, '12a': null,
  })) assert.equal(parseCaseKey('APP', input), want, input);
  for (const [input, want] of Object.entries({ 'APP-B7': 7, 'app-b7': 7, B7: 7, 7: 7, 'APP-BB': null, '': null })) {
    assert.equal(parseBugKey('APP', input), want, input);
  }
});

test('eventos e endereço dos webhooks', () => {
  const webhook = (events: Webhook['events']) => ({ events }) as Webhook;
  assert.ok(webhookEvents.every((event) => subscribes(webhook([]), event)), 'sem eventos escolhidos, recebe todos');
  assert.ok(subscribes(webhook(['execution.closed']), 'execution.closed'));
  assert.ok(!subscribes(webhook(['execution.closed']), 'bug.created'));
  assert.equal(encodeEvents(['execution.closed', 'bug.created']), 'execution.closed,bug.created');
  assert.deepEqual(decodeEvents('execution.closed, inventado ,bug.created'), ['execution.closed', 'bug.created']);
  assert.deepEqual(decodeEvents(''), []);
  for (const url of ['https://hooks.slack.com/x', 'http://localhost:9000/hook']) assert.ok(validWebhookUrl(url), url);
  for (const url of ['', '   ', 'ftp://arquivo', 'javascript:alert(1)', 'hooks.slack.com']) assert.ok(!validWebhookUrl(url), url);
});

test('tags e passos são limpos', () => {
  assert.deepEqual(normalizeTags(' Regressão , smoke,  SMOKE , , cupom '), ['regressão', 'smoke', 'cupom']);
  assert.deepEqual(normalizeTags('   '), []);
  assert.deepEqual(
    cleanSteps([
      { action: '  Abrir a tela ', expected: ' Tela aberta ' }, { action: '   ', expected: '  ' }, { action: 'Salvar', expected: '' },
    ]),
    [{ position: 0, action: 'Abrir a tela', expected: 'Tela aberta' }, { position: 1, action: 'Salvar', expected: '' }],
  );
});

test('árvore de suítes', () => {
  const suite = (id: number, parentId: number | null = null) => ({ id, parentId, name: `S${id}` }) as Suite;
  const suites = [suite(1), suite(2, 1), suite(3, 2), suite(4)];
  const roots = buildSuiteTree(suites, new Map([[3, 5]]));
  assert.deepEqual(roots.map((node) => node.suite.id), [1, 4]);
  const third = roots[0].children[0].children[0];
  assert.deepEqual([third.suite.id, third.depth, third.caseCount], [3, 2, 5]);
  assert.equal(buildSuiteTree([suite(1, 99)], new Map()).length, 1, 'a suíte órfã aparece na raiz');
  assert.deepEqual([...suiteDescendants(suites, 1)].sort(), [1, 2, 3]);
});

test('progresso de uma execução', () => {
  const progress = { ...emptyProgress(), total: 10, passed: 6, failed: 2, blocked: 1, notRun: 1 };
  assert.deepEqual([executedCount(progress), passRate(progress), isDone(progress)], [9, 66, false]);
  assert.deepEqual([passRate(emptyProgress()), isDone(emptyProgress())], [0, false]);
  const done = { ...emptyProgress(), total: 4, passed: 3, skipped: 1 };
  assert.deepEqual([passRate(done), isDone(done)], [75, true]);
  assert.deepEqual([percent(1, 4), percent(1, 0)], [25, 0]);
});

test('o próximo caso pendente', () => {
  const result = (caseId: number, status: string, assigneeId: number | null = null) => ({ caseId, status, assigneeId }) as Result;
  const results = [result(10, 'passed'), result(20, 'not_run'), result(30, 'not_run')];
  // Do último, dá a volta e encontra o 20.
  for (const current of [10, 30, 0]) assert.equal(nextPendingCase(results, current, 1), 20);
  assert.equal(nextPendingCase([result(1, 'passed'), result(2, 'failed')], 1, 1), 0);
  // Primeiro os próprios, depois os sem responsável, e só então os dos outros.
  const shared = [result(10, 'not_run', 2), result(20, 'not_run'), result(30, 'not_run', 1)];
  for (const want of [30, 20, 10]) {
    assert.equal(nextPendingCase(shared, 0, 1), want);
    shared.find((item) => item.caseId === want)!.status = 'passed';
  }
});

test('permissões são normalizadas', () => {
  const list = normalizePermissions(['bugs.manage', ' cases.manage ', 'cases.manage', 'inventada', '']);
  assert.deepEqual(list, ['cases.manage', 'bugs.create', 'bugs.manage'], 'na ordem da tela, e gerenciar traz criar');
  assert.deepEqual(decodePermissions(encodePermissions(list)), list);
  assert.deepEqual(decodePermissions(''), []);
  for (const profile of initialProfiles('Gestor')) {
    assert.deepEqual(decodePermissions(encodePermissions(profile.permissions)), profile.permissions, profile.name);
  }
});

const access = (...list: Permission[]) => memberAccess({ ...noProfile(), permissions: list });

test('o que cada acesso permite', () => {
  const creator = access('plans.create', 'bugs.create');
  const manager = access(...permissions);
  const reader = access();
  assert.deepEqual(allowedPermissions(rootAccess()), permissions);
  assert.ok(canView(reader) && !can(reader, 'cases.manage') && !canView(noAccess()));
  // Um perfil solto não vale nada para quem não participa.
  assert.ok(!can({ ...noAccess(), profile: manager.profile }, 'cases.manage'));
  const [me, other] = [1, 2];
  assert.deepEqual([me, other, null].map((createdBy) => canEditPlan(creator, { createdBy }, me)), [true, false, false]);
  assert.ok(canEditPlan(manager, { createdBy: null }, me) && !canEditPlan(reader, { createdBy: me }, me));
  assert.deepEqual([me, other].map((reporterId) => canEditBug(creator, { reporterId }, me)), [true, false]);
  assert.ok(canEditBug(manager, { reporterId: other }, me) && !canEditBug(reader, { reporterId: me }, me));
});

test('para onde cada um leva o bug', () => {
  const [me, other] = [1, 2];
  const manager = access('bugs.manage');
  const member = access('bugs.create');
  const moves = (who: typeof member, status: BugStatus, assigneeId: number | null) => bugMoves(who, { status, assigneeId } as Bug, me);
  assert.deepEqual(moves(manager, 'resolved', null), ['closed', 'open']);
  assert.deepEqual(moves(member, 'open', me), ['in_progress', 'resolved']);
  assert.deepEqual(moves(member, 'in_progress', me), ['resolved']);
  assert.deepEqual(moves(member, 'resolved', me), [], 'responsável não retesta');
  assert.deepEqual(moves(member, 'closed', me), [], 'nem reabre');
  assert.deepEqual(moves(member, 'open', other), []);
  assert.deepEqual(moves(noAccess(), 'open', me), [], 'quem saiu do projeto');
});

test('a tag de uma regra traz a do módulo', () => {
  for (const [raw, want] of Object.entries({
    'cupom:rn-02': 'cupom|cupom:rn-02',
    ' Cupom : RN 02 , smoke': 'cupom|cupom:rn-02|smoke',
    'cupom:rn_02, cupom:rn-02': 'cupom|cupom:rn-02',
    'cupom:rn02': 'cupom|cupom:rn02',
    'frete grátis:br-7, cupom': 'frete grátis|frete grátis:br-7|cupom',
    'cupom, frete, frete:rn-1': 'cupom|frete|frete:rn-1',
    'http://loja, a:b, rn-02, :': 'http://loja|a:b|rn-02|:',
    'cupom:rn-02a, :rn-1, x:rn-': 'cupom:rn-02a|:rn-1|x:rn-',
    'loja:checkout:rn-3, turno:1': 'loja:checkout|loja:checkout:rn-3|turno:1',
  })) assert.equal(normalizeTags(raw).join('|'), want, raw);
  assert.deepEqual(moduleTags(['cupom', 'cupom:rn-02', 'a:b']), ['cupom', 'a:b']);
});

test('o texto da regra vem sem o código', () => {
  for (const [text, want] of Object.entries({
    'RN-02 O cupom vencido é recusado.': 'O cupom vencido é recusado.',
    'RN-02: Até 30%': 'Até 30%',
    'rn 2 — Só um por pedido': 'Só um por pedido',
    'RN-04 | Frete grátis | Acima de 20': 'Frete grátis | Acima de 20',
    'BR-7. One coupon': 'One coupon',
    'RN-09': '',
    'RN-10 -5% no Pix': '-5% no Pix',
  })) assert.equal(ruleStatement({ text }), want);
});

const rulesOf = (id: number, tags: string, ...codes: string[]): PageRules => ({
  page: { id, tags: normalizeTags(tags) } as DocPage,
  rules: codes.map((code) => ({ id: code, code: code.toUpperCase(), number: 0, text: '' })),
});

// As regras de cada página recomeçam do 1, e as páginas de um módulo costumam ter uma
// tag em comum. Cada regra precisa de uma tag que leve só a ela.
test('cada regra tem a sua tag', () => {
  const rules = tagRules([
    rulesOf(1, 'checkout', 'rn-01'),
    rulesOf(2, 'checkout, cupom', 'rn-01', 'rn-02'),
    rulesOf(3, 'checkout, frete', 'rn-01'),
    rulesOf(4, 'pedido', 'rn-01', 'rn-02'),
    rulesOf(5, 'pedido', 'rn-01'),
    rulesOf(6, '', 'rn-01'),
    rulesOf(7, 'checkout'),
  ]);
  assert.deepEqual(rules.map((rule) => rule.tags.join('+') + (rule.shared ? ' repetida' : '')), [
    'checkout:rn-01',
    'cupom:rn-01',
    // Nenhuma outra página do checkout tem a RN-02, então a tag dele também vale.
    'cupom:rn-02+checkout:rn-02',
    'frete:rn-01',
    'pedido:rn-01 repetida',
    'pedido:rn-02',
    'pedido:rn-01 repetida',
    '',
  ]);
});

test('cobertura das regras', () => {
  const rules = tagRules([
    rulesOf(1, 'checkout, cupom', 'rn-01', 'rn-02', 'rn-03'),
    rulesOf(2, 'checkout', 'rn-01'),
    rulesOf(3, 'pedido', 'rn-01'),
    rulesOf(4, 'pedido', 'rn-01'),
  ]);
  const link = (cases: number[], bugs: number[] = []): TagLinks => ({ cases: cases.map((id) => ({ id, seq: id, title: '' })), bugs });
  const links = new Map([
    ['cupom:rn-01', link([9, 2], [1, 2])],
    ['cupom:rn-02', link([2], [3])],
    ['checkout:rn-02', link([1, 2], [3])],
    ['pedido:rn-01', link([5])],
    ['cupom:rn-09', link([7])],
    ['antiga:rn-01', link([8])],
    ['antiga:rn-02', link([], [4])],
  ]);
  linkRules(rules, links);
  // O caso e o bug que têm as duas tags contam uma vez. E, sem saber de qual página é
  // o caso do pedido, nenhuma das duas conta como coberta.
  assert.deepEqual(rules.map((rule) => [rule.cases.map((ref) => ref.seq), rule.openBugs, isCovered(rule)]), [
    [[2, 9], 2, true], [[1, 2], 1, true], [[], 0, false], [[], 0, false], [[5], 0, false], [[5], 0, false],
  ]);
  assert.equal(countCovered(rules), 2);
  assert.deepEqual(unknownRules(rules, links).map((rule) => rule.tag), ['antiga:rn-01', 'cupom:rn-09']);
});
