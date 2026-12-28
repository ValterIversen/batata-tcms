import assert from 'node:assert/strict';
import fs from 'node:fs';
import { test } from 'node:test';

import { bugKey, caseKey, isCreation, isReopening, type User } from '../../lib/domain/index.ts';
import { FileStorage } from '../../lib/files.ts';
import * as service from '../../lib/service/index.ts';
import { bugInput, fails, join, newMember, newViewer, tempDir, upload, withRun, withSuite } from '../helpers.ts';

test('abrir bugs', async () => {
  const { app, root, project } = await withSuite();
  const bug = service.createBug(app, root, project.id, bugInput('Erro ao salvar cupom'));
  assert.deepEqual([bug.seq, bug.reporterId, bugKey(project.key, bug.seq)], [1, root.id, 'APP-B1']);
  assert.equal(service.createBug(app, root, project.id, bugInput('Outro erro')).seq, 2);
  await fails(() => service.createBug(app, root, project.id, bugInput('', { severity: 'urgentíssimo', status: 'qualquer' })), {
    title: 'err.required', severity: 'err.required', status: 'err.required',
  });
  const link = (externalLink: string) => service.createBug(app, root, project.id, bugInput('Erro', { externalLink }));
  await fails(() => link('javascript:alert(1)'), { external_link: 'err.link' });
  link('https://exemplo.test/chamados/1');
});

test('o bug aberto da execução já vem preenchido', async () => {
  const { app, root, project, run, cases } = await withRun();
  const execution = service.startExecution(app, root, run.id, '3.2.0');
  service.recordResult(app, root, execution.id, cases[0].id, { status: 'failed', comment: 'Deu erro 500 ao salvar' });
  const { input } = service.bugDraftFromResult(app, root, execution.id, cases[0].id);
  assert.partialDeepStrictEqual(input, {
    title: 'Cadastrar cupom', actual: 'Deu erro 500 ao salvar', expected: 'Formulário aberto', environment: 'Staging',
    steps: '1. Abrir a tela de cupons\n2. Clicar em novo', foundVersion: '3.2.0', tags: 'cupom, regressão',
    caseId: cases[0].id, executionId: execution.id,
  });
  const bug = service.createBug(app, root, project.id, input);
  assert.deepEqual([bug.caseId, bug.executionId], [cases[0].id, execution.id]);

  // Ao editar, o formulário não manda as ligações — elas permanecem.
  service.updateBug(app, root, bug.id, bugInput('Erro ao salvar cupom por valor', { status: 'resolved' }));
  const reloaded = service.getBug(app, root, bug.id).bug;
  assert.deepEqual([reloaded.status, reloaded.caseId, reloaded.executionId], ['resolved', cases[0].id, execution.id]);
});

test('o relatório de bugs da execução vem por gravidade', async () => {
  const { app, root, project, run, cases } = await withRun();
  const { id } = service.startExecution(app, root, run.id);
  for (const [severity, status] of [['medium', 'open'], ['critical', 'open'], ['low', 'closed']]) {
    service.createBug(app, root, project.id, bugInput(`Bug ${severity}`, { severity, status, executionId: id, caseId: cases[0].id }));
  }
  service.createBug(app, root, project.id, bugInput('Bug avulso'));
  const report = service.bugReport(app, root, id);
  assert.deepEqual(report.bugs.map((bug) => bug.severity), ['critical', 'medium', 'low']);
  assert.deepEqual([report.summary.total, report.summary.bySeverity.critical, report.summary.pendingCount], [3, 1, 2]);
});

test('filtros da lista de bugs', async () => {
  const { app, root, project } = await withSuite();
  const maria = await join(app, root, project.id, 'Maria', 'QA');
  service.createBug(app, root, project.id, bugInput('Erro crítico no checkout', { severity: 'critical', assigneeId: maria.id }));
  service.createBug(app, root, project.id, bugInput('Texto do botão errado', { severity: 'low', status: 'resolved' }));
  const found = (filter: Parameters<typeof service.listBugs>[3]) => service.listBugs(app, root, project.id, filter).map((bug) => bug.seq);
  assert.deepEqual(found({}), [1, 2], 'abertos antes de resolvidos');
  assert.deepEqual(found({ status: 'resolved' }), [2]);
  assert.deepEqual(found({ severity: 'critical' }), [1]);
  assert.deepEqual(found({ assigneeId: maria.id }), [1]);
  assert.deepEqual(found({ query: 'checkout' }), [1]);
  assert.deepEqual(found({ query: '2' }), [2]);
  assert.equal(service.countBugs(app, root, project.id, { query: '2' }), 1);
});

test('permissões dos bugs', async () => {
  const { app, root, project } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  const qa = await join(app, root, project.id, 'Membro', 'QA');
  const outsider = await newMember(app, root, 'De fora', 'fora@batata.test');
  const bug = service.createBug(app, qa, project.id, bugInput('Erro encontrado pelo QA'));
  await fails(() => service.createBug(app, viewer, project.id, bugInput('Tentativa')), 'forbidden');
  await fails(() => service.updateBug(app, viewer, bug.id, bugInput('Alterado')), 'forbidden');
  service.getBug(app, viewer, bug.id);
  await fails(() => service.listBugs(app, outsider, project.id), 'forbidden');
  // Excluir de vez é de quem gerencia o projeto.
  await fails(() => service.deleteBug(app, qa, bug.id), 'forbidden');
  service.deleteBug(app, root, bug.id);
});

test('o histórico acompanha correção, reteste e reabertura', async () => {
  const { app, root, project } = await withSuite();
  const viewer = await newViewer(app, root, project.id);
  // Bug aberto não tem versão de correção, mesmo que alguém informe.
  let bug = service.createBug(app, root, project.id, bugInput('Cupom vencido é aceito', { fixedVersion: '9.9' }));
  assert.equal(bug.fixedVersion, '');
  await fails(() => service.changeBugStatus(app, viewer, bug.id, 'resolved', '3.2.1'), 'forbidden');
  bug = service.changeBugStatus(app, root, bug.id, 'resolved', '3.2.1', 'Corrigido no cálculo');
  assert.equal(bug.fixedVersion, '3.2.1');
  bug = service.changeBugStatus(app, { ...root, via: 'Agente' }, bug.id, 'open', '', 'Ainda aceita');
  assert.equal(bug.fixedVersion, '');
  // Editar sem mudar a situação não é um evento.
  service.updateBug(app, root, bug.id, { ...service.inputFromBug(bug), title: 'Cupom vencido ainda é aceito' });

  // Do mais recente para o mais antigo, como na tela.
  const events = service.bugHistory(app, viewer, bug.id);
  assert.equal(events.length, 3);
  assert.ok(isCreation(events[2]));
  assert.deepEqual([events[1].to, events[1].note], ['resolved', 'Corrigido no cálculo']);
  assert.ok(isReopening(events[0]));
  assert.deepEqual([events[0].via, events[0].userName], ['Agente', root.name]);
});

// Quem só registra bugs não escolhe a situação: o bug nasce aberto, e a correção é
// conferida por quem gerencia.
test('quem só registra não escolhe a situação', async () => {
  const { app, root, project } = await withSuite();
  const duda = await join(app, root, project.id, 'Duda', 'PO');
  await fails(() => service.createBug(app, duda, project.id, bugInput('Já fechado', { status: 'closed' })), 'forbidden');
  const bug = service.createBug(app, duda, project.id, bugInput('Frete errado'));
  const edited = { ...service.inputFromBug(bug), title: 'Frete errado no carrinho' };
  await fails(() => service.updateBug(app, duda, bug.id, { ...edited, status: 'resolved' }), 'forbidden');
  assert.equal(service.updateBug(app, duda, bug.id, edited).title, 'Frete errado no carrinho');

  // Com o bug na mão, a pessoa avisa que começou e que corrigiu. O reteste, não.
  service.updateBug(app, root, bug.id, { ...edited, assigneeId: duda.id });
  service.changeBugStatus(app, duda, bug.id, 'in_progress');
  service.changeBugStatus(app, duda, bug.id, 'resolved', '3.2.1', 'Corrigido');
  await fails(() => service.changeBugStatus(app, duda, bug.id, 'closed'), 'forbidden');
});

test('quem é responsável move só o próprio bug', async () => {
  const { app, root, project } = await withSuite();
  const dev = await newViewer(app, root, project.id);
  const outsider = await newMember(app, root, 'De fora', 'fora@batata.test');
  const input = bugInput('Cupom vencido é aceito', { tags: 'cupom, checkout' });
  const other = service.createBug(app, root, project.id, input);
  const bug = service.createBug(app, root, project.id, { ...input, assigneeId: dev.id });
  const move = (actor: User, id: number, status: string) => service.changeBugStatus(app, actor, id, status, '3.2.1', 'Corrigido');

  await fails(() => move(dev, other.id, 'resolved'), 'forbidden', 'o bug de outro');
  await fails(() => move(outsider, bug.id, 'resolved'), 'forbidden', 'sem participar do projeto');
  await fails(() => move(dev, bug.id, 'closed'), 'forbidden', 'fechar');
  await fails(() => move(dev, bug.id, 'not_a_bug'), 'forbidden', 'descartar');
  // Nem levando outra mudança junto com a situação.
  await fails(() => service.updateBug(app, dev, bug.id, { ...service.inputFromBug(bug), status: 'resolved', severity: 'low' }), 'forbidden');

  move(dev, bug.id, 'in_progress');
  const resolved = move(dev, bug.id, 'resolved');
  assert.deepEqual([resolved.status, resolved.fixedVersion], ['resolved', '3.2.1']);
  const [last] = service.bugHistory(app, dev, bug.id);
  assert.deepEqual([last.userName, last.note], [dev.name, 'Corrigido']);
  // Daqui em diante é reteste, que é do QA.
  for (const status of ['closed', 'open', 'resolved']) await fails(() => move(dev, bug.id, status), 'forbidden', status);
});

test('bugs da API em lote', async () => {
  const { app, root, project, run, cases } = await withRun();
  const created = service.createBugs(app, root, 'APP', [{ title: 'Falha no login' }, { title: 'Timeout', severity: 'critical' }]);
  assert.deepEqual(created.map((bug) => [bug.seq, bug.severity, bug.status]), [[1, 'medium', 'open'], [2, 'critical', 'open']]);

  // Versão, ambiente e tags vêm do caso e da execução.
  const execution = service.startExecution(app, root, run.id, '3.2.0');
  const [bug] = service.createBugs(app, root, 'APP', [{ title: 'Erro 500', executionId: execution.id, case: caseKey('APP', cases[0].seq) }]);
  assert.deepEqual([bug.foundVersion, bug.environment, bug.tags], ['3.2.0', 'Staging', ['cupom', 'regressão']]);
  const count = (filter: Parameters<typeof service.listBugs>[3]) => service.listBugs(app, root, project.id, filter).length;
  assert.deepEqual([count({ tag: 'cupom' }), count({ version: '3.2.0' }), count({ caseId: cases[0].id }), count({ tag: 'checkout' })], [1, 1, 1, 0]);

  // Uma lista com um bug inválido não entra pela metade.
  await fails(() => service.createBugs(app, root, 'APP', [
    { title: 'Certo' }, { title: 'Caso errado', case: 'APP-99' }, { title: 'Pessoa errada', assignee: 'Ninguém' },
  ]), { 'bugs[1].case': 'err.not_found', 'bugs[2].assignee': 'err.not_found' });
  assert.equal(count({}), 3);
});

test('excluir o projeto apaga os arquivos', async () => {
  const { app, root, project, run, cases } = await withRun();
  const dir = tempDir();
  app.files = new FileStorage(dir);
  const execution = service.startExecution(app, root, run.id);
  await service.attachToResult(app, root, execution.id, cases[0].id, upload('a.txt'));
  service.createBug(app, root, project.id, bugInput('Com anexo'));
  await service.attachToBugByKey(app, root, 'APP', 'APP-B1', upload('b.txt'));
  const files = () => fs.readdirSync(dir, { recursive: true, withFileTypes: true }).filter((entry) => entry.isFile()).length;
  assert.equal(files(), 2);

  const extra = await service.attachToBugByKey(app, root, 'APP', 'APP-B1', upload('../c.txt'));
  assert.equal(extra.filename, 'c.txt');
  const viewer = await newViewer(app, root, project.id);
  service.openAttachment(app, viewer, extra.id);
  await fails(() => service.deleteAttachment(app, viewer, extra.id), 'forbidden');
  service.deleteAttachment(app, root, extra.id);
  assert.equal(files(), 2);

  service.setProjectArchived(app, root, project.id, true);
  service.deleteProject(app, root, project.id);
  assert.equal(files(), 0);
});
