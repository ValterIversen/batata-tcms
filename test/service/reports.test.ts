import assert from 'node:assert/strict';
import { test } from 'node:test';

import { coverage, passRate, pointPassRate, reportHistory, type ReportFilter } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import { bugInput, caseInput, fails, newMember, newViewer, readyCase, withRun, withSuite } from '../helpers.ts';

const all: ReportFilter = { period: 'all', version: '', tag: '' };

test('o relatório conta casos e cobertura', async () => {
  const { app, root, project, suite } = await withSuite();
  const { case: ready } = readyCase(app, root, suite, 'Pronto 1');
  readyCase(app, root, suite, 'Pronto 2');
  service.createCase(app, root, project.id, suite.id, caseInput('Rascunho'));
  const report = () => service.projectReport(app, root, project.id, all);
  assert.partialDeepStrictEqual(report(), { totalCases: 3, readyCases: 2, draftCases: 1, coveredCases: 0 });

  const run = service.createRun(app, root, project.id, { name: 'Ciclo' });
  service.addCaseToRun(app, root, run.id, ready.id);
  const { id } = service.startExecution(app, root, run.id);
  service.recordResult(app, root, id, ready.id, { status: 'passed' });
  assert.partialDeepStrictEqual(report(), { coveredCases: 1, openExecutions: 1 });
  assert.equal(coverage(report()), 33);
});

test('o histórico vai da execução mais antiga para a mais nova', async () => {
  const { app, root, project, run, cases } = await withRun();
  const first = service.startExecution(app, root, run.id);
  service.recordResult(app, root, first.id, cases[0].id, { status: 'passed' });
  service.recordResult(app, root, first.id, cases[1].id, { status: 'failed' });
  service.closeExecution(app, root, first.id);
  const second = service.startExecution(app, root, run.id);
  for (const item of cases) service.recordResult(app, root, second.id, item.id, { status: 'passed' });
  const history = reportHistory(service.projectReport(app, root, project.id, all));
  assert.deepEqual(history.map((point) => [point.number, pointPassRate(point), point.runName]), [[1, 50, run.name], [2, 100, run.name]]);
});

test('resumo dos bugs', async () => {
  const { app, root, project } = await withSuite();
  for (const [severity, status] of [['critical', 'open'], ['high', 'in_progress'], ['low', 'closed']]) {
    service.createBug(app, root, project.id, bugInput(`Bug ${severity}`, { severity, status }));
  }
  const { bugs, bugsPerMonth } = service.projectReport(app, root, project.id, all);
  assert.partialDeepStrictEqual(bugs, { total: 3, pendingCount: 2, bySeverity: { critical: 1 }, byStatus: { in_progress: 1 } });
  assert.deepEqual(bugsPerMonth.map((month) => month.created), [3]);
});

// Percorre o banco de verdade com os três filtros: o cálculo já é coberto no domínio,
// aqui interessa o que cada consulta traz.
test('filtros do relatório', async () => {
  const { app, root, project, suite, clock } = await withSuite();
  const dev = await newViewer(app, root, project.id);
  clock.now = new Date(2026, 8, 10, 12);
  const cart = readyCase(app, root, suite, 'Aplicar cupom', { tags: 'carrinho' }).case.id;
  const login = readyCase(app, root, suite, 'Entrar', { tags: 'login' }).case.id;
  const execute = (name: string, build: string, results: [number, string][]) => {
    const run = service.createRun(app, root, project.id, { name, build });
    for (const [id] of results) service.addCaseToRun(app, root, run.id, id);
    const execution = service.startExecution(app, root, run.id, build);
    for (const [id, status] of results) service.recordResult(app, root, execution.id, id, { status });
  };
  // Setembro, versão 1.0: o cupom falha e vira bug do dev.
  execute('Setembro', '1.0', [[cart, 'failed'], [login, 'passed']]);
  const bug = service.createBug(app, root, project.id, bugInput('Cupom vencido é aceito', { tags: 'carrinho', foundVersion: '1.0', assigneeId: dev.id }));
  // Dezembro, versão 2.0: corrigido três meses depois, e o cupom passa.
  clock.now = new Date(2026, 11, 10, 12);
  service.changeBugStatus(app, root, bug.id, 'resolved', '2.0');
  execute('Dezembro', '2.0', [[cart, 'passed']]);
  // Voltar à versão antiga não a põe na frente da nova.
  clock.now = new Date(2026, 11, 10, 13);
  execute('Conferência', '1.0', [[login, 'passed']]);

  const report = (filter: Partial<ReportFilter>) => service.projectReport(app, dev, project.id, { ...all, ...filter });
  for (const [filter, want] of [
    [{}, [2, 2, 3, 75, 1, 1]],
    [{ period: '1m' }, [2, 2, 2, 100, 0, 1]],
    [{ version: '1.0' }, [2, 2, 2, 66, 1, 1]],
    [{ version: '2.0' }, [2, 1, 1, 100, 0, 0]],
    [{ tag: 'carrinho' }, [1, 1, 2, 50, 1, 1]],
    [{ tag: 'login' }, [1, 1, 2, 100, 0, 0]],
    [{ tag: 'nada', version: '9.9' }, [2, 2, 3, 75, 1, 1]],
  ] as [Partial<ReportFilter>, number[]][]) {
    const { totalCases, coveredCases, executions, results, bugs, fixedBugs } = report(filter);
    assert.deepEqual([totalCases, coveredCases, executions.length, passRate(results), bugs.total, fixedBugs], want, JSON.stringify(filter));
  }
  const { filter, tags, versions, byAssignee } = report({ tag: 'nada', version: '9.9' });
  assert.deepEqual(filter, all, 'filtro que não existe é desfeito');
  assert.deepEqual([tags, versions], [['carrinho', 'login'], ['2.0', '1.0']]);
  assert.deepEqual(byAssignee.map((row) => [row.name, row.fixed]), [[dev.name, 1]]);
});

test('o relatório da execução liga as falhas aos bugs', async () => {
  const { app, root, project, run, cases } = await withRun();
  const { id } = service.startExecution(app, root, run.id);
  service.recordResult(app, root, id, cases[0].id, { status: 'failed', comment: 'Erro 500' });
  service.recordResult(app, root, id, cases[1].id, { status: 'passed' });
  for (const title of ['Erro 500 ao salvar', 'Mensagem de erro sem tradução']) {
    service.createBug(app, root, project.id, bugInput(title, { caseId: cases[0].id, executionId: id }));
  }
  const report = service.executionReport(app, root, id);
  assert.deepEqual([report.results.length, report.bugs.length, passRate(report.execution.progress)], [2, 2, 50]);
  assert.deepEqual(report.failures.map((failure) => [failure.result.caseId, failure.bugs.length]), [[cases[0].id, 2]]);

  await fails(() => service.projectReport(app, root, 999, all), 'not_found');
  const outsider = await newMember(app, root, 'De fora', 'fora@batata.test');
  await fails(() => service.projectReport(app, outsider, project.id, all), 'forbidden');
  await fails(() => service.executionReport(app, outsider, id), 'forbidden');
  service.executionReport(app, await newViewer(app, root, project.id), id);
});
