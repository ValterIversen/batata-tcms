import assert from 'node:assert/strict';
import { after, test } from 'node:test';

import {
  buildReport, coverage, emptyProgress, failures, fixedAt, parseReportPeriod, passRate, periodStart, reopenedSince, reportHistory,
  type BugEvent, type BugRecord, type BugStatus, type CaseRecord, type ExecutionPoint, type Progress, type ProjectReport, type ReportData,
  type ReportFilter, type Result,
} from '../../lib/domain/index.ts';

// Os meses seguem o fuso do servidor; aqui ele é fixo.
const zone = process.env.TZ;
process.env.TZ = 'UTC';
after(() => { if (zone === undefined) delete process.env.TZ; else process.env.TZ = zone; });

const now = new Date('2026-12-20T12:00:00Z');
const day = (month: number, date: number) => new Date(Date.UTC(2026, month - 1, date, 10));
const dayMs = 24 * 60 * 60 * 1000;

type Move = [BugStatus, Date];

// story monta um bug a partir das mudanças de situação, na ordem.
function story(bug: Partial<BugRecord>, ...moves: Move[]): BugRecord {
  const events = moves.map(([to, createdAt], i) => ({ from: moves[i - 1]?.[0] ?? '', to, createdAt }) as BugEvent);
  return {
    severity: 'medium', tags: [], foundVersion: '', fixedVersion: '', assigneeId: null, assigneeName: '',
    status: moves.at(-1)![0], createdAt: moves[0][1], ...bug, events,
  };
}

const progress = (values: Partial<Progress>): Progress => ({ ...emptyProgress(), ...values });
const report = (data: Partial<ReportData>, filter: Partial<ReportFilter> = {}, at = now) =>
  buildReport({ cases: [], executions: [], bugs: [], versions: [], ...data }, { period: '12m', version: '', tag: '', ...filter }, at);

test('o período começa no dia primeiro', () => {
  assert.deepEqual(periodStart('1m', now), new Date('2026-12-01'));
  assert.deepEqual(periodStart('3m', now), new Date('2026-10-01'));
  assert.deepEqual(periodStart('12m', now), new Date('2026-01-01'));
  assert.equal(periodStart('all', now), null);
  assert.deepEqual([parseReportPeriod('3m'), parseReportPeriod('qualquer')], ['3m', '12m']);
});

test('a data da correção ignora o reteste', () => {
  const bug = story({}, ['open', day(10, 1)], ['resolved', day(10, 3)], ['open', day(10, 5)], ['resolved', day(10, 10)], ['closed', day(10, 20)]);
  assert.deepEqual(fixedAt(bug), day(10, 10));
  assert.ok(reopenedSince(bug, day(10, 1)) && !reopenedSince(bug, day(10, 6)));
  for (const status of ['open', 'in_progress', 'not_a_bug'] as const) {
    assert.equal(fixedAt(story({}, ['open', day(10, 1)], ['resolved', day(10, 2)], [status, day(10, 3)])), null, status);
  }
});

test('bugs por mês', () => {
  const bugs = [
    // Antes do período, mas corrigido dentro dele.
    story({}, ['open', day(8, 1)], ['resolved', day(10, 11)]),
    story({}, ['open', day(10, 1)], ['resolved', day(10, 3)]),
    story({}, ['open', day(12, 1)]),
    // Analisado e descartado: conta como registrado, não como corrigido.
    story({}, ['open', day(12, 2)], ['not_a_bug', day(12, 3)]),
  ];
  const quarter = report({ bugs }, { period: '3m' });
  assert.deepEqual(quarter.bugsPerMonth, [
    { start: new Date('2026-10-01'), created: 1, fixed: 2 },
    { start: new Date('2026-11-01'), created: 0, fixed: 0 },
    { start: new Date('2026-12-01'), created: 2, fixed: 0 },
  ]);
  assert.deepEqual([quarter.bugs.total, quarter.fixedBugs, quarter.openBugs], [3, 2, 1]);
  // Em todo o período o gráfico começa no primeiro bug, e não mostra meses vazios de
  // antes de o projeto existir.
  const all = report({ bugs }, { period: 'all' }).bugsPerMonth;
  assert.deepEqual([all.length, all[0].start], [5, new Date('2026-08-01')]);
  assert.equal(report({ bugs: bugs.slice(2) }).bugsPerMonth.length, 1);
  assert.deepEqual(report({}).bugsPerMonth, []);
});

test('os meses seguem o fuso do servidor', () => {
  process.env.TZ = 'America/Sao_Paulo';
  try {
    // 1h da manhã de 1º de dezembro em UTC ainda é 30 de novembro em São Paulo.
    const months = report({ bugs: [story({}, ['open', new Date('2026-12-01T01:00:00Z')])] }).bugsPerMonth;
    assert.deepEqual(months.map((month) => [month.start.getMonth(), month.created]), [[10, 1], [11, 0]]);
  } finally {
    process.env.TZ = 'UTC';
  }
});

test('números por responsável', () => {
  const bia = { assigneeId: 2, assigneeName: 'Bia' };
  const ana = { assigneeId: 1, assigneeName: 'ana' };
  const { byAssignee, fixTime } = report({
    bugs: [
      story(bia, ['open', day(11, 1)], ['resolved', day(11, 2)]),
      story(bia, ['open', day(11, 1)], ['resolved', day(11, 4)]),
      // Esquecido por meses: a mediana não deixa este caso dominar.
      story(bia, ['open', day(1, 1)], ['resolved', day(11, 30)]),
      story(ana, ['open', day(11, 1)], ['resolved', day(11, 2)], ['open', day(11, 3)]),
      // Já entrou fechado: conta como corrigido, sem tempo de correção.
      story(ana, ['closed', day(11, 5)]),
      story({}, ['open', day(11, 1)]),
    ],
  });
  assert.deepEqual(byAssignee, [
    { userId: 1, name: 'ana', open: 1, fixed: 1, reopened: 1, fixTime: 0 },
    { userId: 2, name: 'Bia', open: 0, fixed: 3, reopened: 0, fixTime: 3 * dayMs },
    { userId: 0, name: '', open: 1, fixed: 0, reopened: 0, fixTime: 0 },
  ]);
  assert.equal(fixTime, 3 * dayMs);
});

test('números por módulo', () => {
  const testCase = (id: number, status: CaseRecord['status'], tags: string[], results: Partial<Progress> = {}, archived = false): CaseRecord =>
    ({ id, status, archived, tags, results: progress(results) });
  const data = {
    cases: [
      testCase(1, 'ready', ['carrinho', 'pagamento'], { total: 4, passed: 3, failed: 1 }),
      testCase(2, 'draft', ['carrinho'], { total: 1, notRun: 1 }),
      testCase(3, 'ready', []),
      // Arquivado com resultado: pesa na aprovação, não na contagem.
      testCase(4, 'ready', ['pagamento'], { total: 1, passed: 1 }, true),
      testCase(5, 'ready', ['esquecido'], {}, true),
    ],
    bugs: [
      story({ severity: 'critical', tags: ['pagamento'] }, ['open', day(12, 1)]),
      story({ severity: 'low', tags: ['pagamento'] }, ['open', day(12, 1)], ['resolved', day(12, 2)]),
      // De outro ano do projeto, mas ainda em aberto.
      story({ severity: 'high', tags: ['carrinho'] }, ['open', new Date('2024-01-01')]),
    ],
  };
  const all = report(data);
  const cart = { tag: 'carrinho', cases: 2, covered: 1, results: progress({ total: 5, passed: 3, failed: 1, notRun: 1 }), bugs: 0, severe: 0, open: 1 };
  assert.deepEqual(all.byModule, [
    { tag: 'pagamento', cases: 1, covered: 1, results: progress({ total: 5, passed: 4, failed: 1 }), bugs: 2, severe: 1, open: 1 },
    cart,
    { tag: '', cases: 1, covered: 0, results: progress({}), bugs: 0, severe: 0, open: 0 },
  ]);
  assert.partialDeepStrictEqual(all, { totalCases: 3, readyCases: 2, draftCases: 1, coveredCases: 1 });
  // Com a tag escolhida, só a linha dela: as outras sairiam pela metade.
  const filtered = report(data, { tag: 'carrinho' });
  assert.deepEqual(filtered.byModule, [cart]);
  assert.deepEqual([filtered.totalCases, filtered.openBugs, filtered.bugs.total], [2, 1, 0]);
});

test('números por versão', () => {
  const execution = (executionId: number, build: string, results: Partial<Progress>, open = false) =>
    ({ executionId, build, open, progress: progress(results) }) as ExecutionPoint;
  const executions = [
    execution(1, '1.0', { total: 2, passed: 1, failed: 1 }), execution(2, '2.0', { total: 2, passed: 2 }, true), execution(3, '', { total: 1, passed: 1 }),
  ];
  const data = {
    versions: ['2.0', '1.0', '0.9'],
    executions,
    bugs: [
      story({ foundVersion: '1.0', fixedVersion: '2.0' }, ['open', day(11, 1)], ['resolved', day(11, 2)]),
      story({ foundVersion: '1.0' }, ['open', day(11, 1)]),
    ],
  };
  const all = report(data);
  const second = { version: '2.0', executions: 1, results: progress({ total: 2, passed: 2 }), found: 0, fixed: 1 };
  assert.deepEqual(all.byVersion, [
    second,
    { version: '1.0', executions: 1, results: progress({ total: 2, passed: 1, failed: 1 }), found: 2, fixed: 0 },
    { version: '', executions: 1, results: progress({ total: 1, passed: 1 }), found: 0, fixed: 0 },
  ]);
  assert.deepEqual([passRate(all.results), all.openExecutions], [80, 1]);
  // Na 2.0 nenhum bug apareceu, mas um saiu corrigido.
  const filtered = report({ ...data, executions: executions.slice(1, 2) }, { version: '2.0' });
  assert.deepEqual(filtered.byVersion, [second]);
  assert.deepEqual([filtered.bugs.total, filtered.openBugs, filtered.fixedBugs], [0, 0, 0]);
});

test('histórico, falhas e cobertura', () => {
  const executions = Array.from({ length: 25 }, (_, i) => ({ executionId: i + 1 }) as ExecutionPoint);
  const history = reportHistory({ executions } as ProjectReport);
  assert.deepEqual([history.length, history[0].executionId, history[19].executionId], [20, 6, 25]);
  const results = (['passed', 'failed', 'blocked', 'skipped', 'not_run'] as const).map((status) => ({ status }) as Result);
  assert.deepEqual(failures(results).map((result) => result.status), ['failed', 'blocked']);
  assert.equal(coverage({ totalCases: 40, coveredCases: 10 } as ProjectReport), 25);
  assert.equal(coverage({ totalCases: 0, coveredCases: 0 } as ProjectReport), 0);
});
