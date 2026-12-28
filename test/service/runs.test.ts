import assert from 'node:assert/strict';
import { test } from 'node:test';

import { isDone, isOpen, isOutdated, passRate } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import {
  bugInput, caseInput, fails, join, newMember, newProject, newViewer, readyCase, upload, withRun, withSuite,
} from '../helpers.ts';

test('planos: nome único por projeto, ativos e inativos', async () => {
  const { app, root, project } = await withSuite();
  const plan = service.createTestPlan(app, root, project.id, 'Regressivo v3.2', 'Ciclo completo');
  assert.ok(plan.active);
  await fails(() => service.createTestPlan(app, root, project.id, 'regressivo v3.2'), { name: 'err.plan_name_taken' });
  service.createTestPlan(app, root, newProject(app, root, 'WEB').id, 'Regressivo v3.2');
  service.updateTestPlan(app, root, plan.id, 'Regressivo', 'Ciclo antigo', false);
  assert.equal(service.listTestPlans(app, root, project.id, true).length, 0);
  assert.equal(service.listTestPlans(app, root, project.id).length, 1);
});

test('o plano fixa a versão pronta e avisa quando ela envelhece', async () => {
  const { app, root, project, suite } = await withSuite();
  const plan = service.createTestPlan(app, root, project.id, 'Regressivo');
  const draft = service.createCase(app, root, project.id, suite.id, caseInput('Ainda em rascunho')).case;
  await fails(() => service.addCaseToPlan(app, root, plan.id, draft.id), 'case_not_ready');

  const { case: testCase, version: v1 } = readyCase(app, root, suite, 'Cadastrar cupom');
  service.addCaseToPlan(app, root, plan.id, testCase.id);
  const items = () => service.getTestPlan(app, root, plan.id).items;
  assert.equal(items()[0].versionId, v1.id);

  const v2 = service.newDraftFrom(app, root, testCase.id, v1.id);
  service.updateCaseVersion(app, root, testCase.id, v2.id, caseInput('Cadastrar cupom por valor'));
  service.markVersionReady(app, root, testCase.id, v2.id);
  assert.deepEqual([items()[0].version, items()[0].title, isOutdated(items()[0])], [1, 'Cadastrar cupom', true]);
  service.addCaseToPlan(app, root, plan.id, testCase.id);
  assert.deepEqual([items().length, items()[0].version, isOutdated(items()[0])], [1, 2, false]);

  // Fixar de propósito a versão antiga, que agora está obsoleta.
  service.addCaseToPlan(app, root, plan.id, testCase.id, v1.id);
  assert.equal(items()[0].version, 1);
  const other = readyCase(app, root, suite, 'Consultar cupom').case;
  await fails(() => service.addCaseToPlan(app, root, plan.id, other.id, v1.id), 'not_found');

  assert.equal(service.readyCasesForPlan(app, root, plan.id).total, 1, 'sem os que já entraram nem rascunhos');
  service.removeCaseFromPlan(app, root, plan.id, testCase.id);
  assert.equal(items().length, 0);
  assert.equal(service.readyCasesForPlan(app, root, plan.id).total, 2);
});

test('permissões dos planos', async () => {
  const { app, root, project, suite } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  const qa = await join(app, root, project.id, 'Membro', 'QA');
  const plan = service.createTestPlan(app, root, project.id, 'Regressivo');
  const { case: testCase } = readyCase(app, root, suite, 'Cadastrar cupom');
  await fails(() => service.createTestPlan(app, viewer, project.id, 'Outro'), 'forbidden');
  await fails(() => service.addCaseToPlan(app, viewer, plan.id, testCase.id), 'forbidden');
  service.getTestPlan(app, viewer, plan.id);
  service.addCaseToPlan(app, qa, plan.id, testCase.id);
  await fails(() => service.deleteTestPlan(app, qa, plan.id), 'forbidden');
  service.deleteTestPlan(app, root, plan.id);
});

test('incluir casos na run pelo plano, pela suíte e pela tag', async () => {
  const { app, root, project, suite } = await withSuite();
  const child = service.createSuite(app, root, project.id, suite.id, 'Desconto');
  const other = service.createSuite(app, root, project.id, null, 'Outra');
  readyCase(app, root, suite, 'Na raiz');
  readyCase(app, root, child, 'Na subsuíte');
  readyCase(app, root, other, 'Fora');
  const draft = service.createCase(app, root, project.id, suite.id, caseInput('Rascunho')).case;

  await fails(() => service.createRun(app, root, project.id, { name: '  ' }), { name: 'err.required' });
  const run = service.createRun(app, root, project.id, { name: 'Ciclo' });
  await fails(() => service.addCaseToRun(app, root, run.id, draft.id), 'case_not_ready');
  await fails(() => service.startExecution(app, root, run.id), 'run_empty');
  assert.equal(service.addCasesToRun(app, root, run.id, { suiteId: suite.id }), 2, 'com as subsuítes');
  assert.equal(service.addCasesToRun(app, root, run.id, { tag: 'cupom' }), 1, 'só faltava um');

  const plan = service.createTestPlan(app, root, project.id, 'Plano');
  assert.equal(service.addCasesToPlan(app, root, plan.id, { query: 'APP-2' }), 1);
  const planned = service.createRun(app, root, project.id, { name: 'Ciclo do plano' });
  assert.equal(service.addPlanToRun(app, root, planned.id, plan.id), 1);
  assert.equal(service.addPlanToRun(app, root, planned.id, plan.id), 0, 'não duplica');
  assert.equal(service.getRun(app, root, planned.id).cases.length, 1);
});

// Uma versão pronta continua valendo para runs enquanto a próxima é rascunho.
test('caso pronto com rascunho novo continua disponível', async () => {
  const { app, root, suite, run } = await withRun();
  const { case: testCase, version } = readyCase(app, root, suite, 'Com rascunho novo');
  service.newDraftFrom(app, root, testCase.id, version.id);
  const { cases } = service.readyCasesForRun(app, root, run.id);
  assert.deepEqual(cases.map((item) => [item.case.id, item.version.id]), [[testCase.id, version.id]]);
});

test('a run pode ser executada várias vezes', async () => {
  const { app, root, run, cases } = await withRun();
  const first = service.startExecution(app, root, run.id);
  assert.deepEqual([first.number, isOpen(first), first.build], [1, true, '3.2.0']);
  const results = (id: number) => service.getExecution(app, root, id).results;
  assert.deepEqual(results(first.id).map((result) => result.status), ['not_run', 'not_run']);

  service.recordResult(app, root, first.id, cases[0].id, { status: 'failed', comment: 'Erro ao salvar' });
  service.closeExecution(app, root, first.id);
  const second = service.startExecution(app, root, run.id);
  assert.equal(second.number, 2);
  assert.ok(results(second.id).every((result) => result.status === 'not_run'));
  const old = results(first.id).find((result) => result.caseId === cases[0].id)!;
  assert.deepEqual([old.status, old.comment], ['failed', 'Erro ao salvar']);
  assert.equal(service.getRun(app, root, run.id).executions.length, 2);
});

test('execução encerrada não muda', async () => {
  const { app, root, run, cases } = await withRun();
  const { id } = service.startExecution(app, root, run.id);
  service.closeExecution(app, root, id);
  await fails(() => service.recordResult(app, root, id, cases[0].id, { status: 'passed' }), 'execution_closed');
  await fails(() => service.assignResult(app, root, id, cases[0].id, root.id), 'execution_closed');
  await fails(() => service.closeExecution(app, root, id), 'execution_closed');
  await fails(() => service.attachToResult(app, root, id, cases[0].id, upload('print.png')), 'execution_closed');
});

test('resultado com passos, progresso e quem executou', async () => {
  const { app, root, run, cases } = await withRun();
  const { id } = service.startExecution(app, root, run.id);
  const progress = () => service.getExecution(app, root, id).execution.progress;
  const read = () => service.getResultForCase(app, root, id, cases[0].id);
  const { seq, title, priority, version } = read().result;
  assert.deepEqual([seq, title, priority, version], [cases[0].seq, 'Cadastrar cupom', 'high', 1]);

  service.recordResult(app, root, id, cases[0].id, {
    status: 'failed', comment: 'O segundo passo falhou', steps: [{ position: 0, status: 'passed' }, { position: 1, status: 'failed' }],
  });
  assert.deepEqual(read().result.steps.map((step) => step.status), ['passed', 'failed']);
  assert.equal(read().version.steps.length, 2);
  // Remarcar substitui os passos, em vez de acumular.
  service.recordResult(app, root, id, cases[0].id, { status: 'passed', steps: [{ position: 0, status: 'passed' }] });
  assert.equal(read().result.steps.length, 1);
  assert.equal(read().result.executedByName, root.name);
  await fails(() => service.recordResult(app, root, id, cases[0].id, { status: 'inventado' }), { status: 'err.required' });

  assert.partialDeepStrictEqual(progress(), { passed: 1, notRun: 1, total: 2 });
  assert.equal(passRate(progress()), 100);
  service.recordResult(app, root, id, cases[1].id, { status: 'failed' });
  assert.ok(isDone(progress()));
  assert.equal(passRate(progress()), 50);
});

test('a execução guarda a versão que pegou', async () => {
  const { app, root, run, cases } = await withRun();
  const { id } = service.startExecution(app, root, run.id);
  const { version: v1 } = service.getCase(app, root, cases[0].id);
  const v2 = service.newDraftFrom(app, root, cases[0].id, v1.id);
  service.updateCaseVersion(app, root, cases[0].id, v2.id, caseInput('Título novo'));
  service.markVersionReady(app, root, cases[0].id, v2.id);
  const { version } = service.getResultForCase(app, root, id, cases[0].id);
  assert.deepEqual([version.id, version.title], [v1.id, 'Cadastrar cupom']);
});

test('só quem executa recebe casos', async () => {
  const { app, root, project, run, cases } = await withRun();
  const { id } = service.startExecution(app, root, run.id);
  const outsider = await newMember(app, root, 'De fora', 'fora@batata.test');
  const viewer = await newViewer(app, root, project.id);
  const cannot = { assignee_id: 'err.assignee_cannot_run' };
  await fails(() => service.assignResult(app, root, id, cases[0].id, outsider.id), cannot);
  await fails(() => service.assignResult(app, root, id, cases[0].id, viewer.id), cannot);
  await fails(() => service.recordResult(app, viewer, id, cases[0].id, { status: 'passed' }), 'forbidden');
  service.getExecution(app, viewer, id);

  const ana = await join(app, root, project.id, 'Ana', 'QA');
  service.assignResult(app, root, id, cases[0].id, ana.id);
  assert.equal(service.getResultForCase(app, root, id, cases[0].id).result.assigneeId, ana.id);
  service.assignResult(app, root, id, cases[0].id, null);
  assert.equal(service.getResultForCase(app, root, id, cases[0].id).result.assigneeId, null);
});

test('os responsáveis dividem os casos, e o início mostra os de cada um', async () => {
  const { app, root, project, run } = await withRun();
  const ana = await join(app, root, project.id, 'Ana', 'QA');
  const bia = await join(app, root, project.id, 'Bia', 'QA');
  const viewer = await newViewer(app, root, project.id);
  await fails(() => service.updateRun(app, root, run.id, { name: run.name, assigneeIds: [viewer.id] }), { assignee_id: 'err.assignee_cannot_run' });
  service.updateRun(app, root, run.id, { name: run.name, assigneeIds: [ana.id, bia.id] });
  const { id } = service.startExecution(app, root, run.id);
  assert.deepEqual(service.getExecution(app, root, id).results.map((result) => result.assigneeName), ['Ana', 'Bia']);
  const { executions } = service.dashboard(app, bia);
  assert.deepEqual(executions.map((item) => [item.mine, item.execution.progress.total]), [[1, 2]]);
});

test('o início mostra só o que a pessoa enxerga', async () => {
  const { app, root, project, run } = await withRun();
  service.startExecution(app, root, run.id);
  service.createBug(app, root, project.id, bugInput('Erro 500'));
  const count = (data: service.Dashboard) => [data.projects.length, data.executions.length, data.bugs.length];
  assert.deepEqual(count(service.dashboard(app, await newMember(app, root, 'De fora', 'fora@batata.test'))), [0, 0, 0]);
  assert.deepEqual(count(service.dashboard(app, root)), [1, 1, 1]);
});

test('excluir a run exige arquivar e gerenciar o projeto', async () => {
  const { app, root, project, run } = await withRun();
  const qa = await join(app, root, project.id, 'Membro', 'QA');
  await fails(() => service.deleteRun(app, root, run.id), { run: 'err.archive_first' });
  service.setRunArchived(app, root, run.id, true);
  await fails(() => service.deleteRun(app, qa, run.id), 'forbidden');
  service.deleteRun(app, root, run.id);
  assert.equal(service.listRuns(app, root, project.id, true).length, 0);
});

// Quem instala costuma usar o sistema sozinho: o Root precisa aparecer entre os
// responsáveis mesmo sem ser membro do projeto.
test('o Root aparece entre os responsáveis', async () => {
  const { app, root, project } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  await newMember(app, root, 'De fora', 'fora@batata.test');
  assert.deepEqual(service.caseAssignees(app, root, project.id).map((person) => person.id), [root.id]);
  assert.equal(service.bugAssignees(app, viewer, project.id).length, 2);
});
