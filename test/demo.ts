import path from 'node:path';

import type { Project, User } from '../lib/domain/index.ts';
import { FileStorage } from '../lib/files.ts';
import * as service from '../lib/service/index.ts';
import { tempDir, withRoot } from './helpers.ts';

// accountPassword é a senha de uma conta de teste, que só deve aparecer onde alguém lê
// ou executa o caso.
export const accountPassword = 's3nha-da-conta';

// demo cria um projeto com um pouco de tudo e devolve os endereços das telas.
export function demo(app: service.App, root: User): { project: Project; pages: string[] } {
  const project = service.createProject(app, root, { key: 'APP', name: 'Aplicativo', description: '' });
  const suite = service.createSuite(app, root, project.id, null, 'Login');
  const account = service.createTestAccount(app, root, project.id, {
    name: 'Cliente', login: 'cliente@exemplo.test', password: accountPassword, environment: 'Staging', notes: 'Assinatura ativa',
  });
  const { case: testCase, version } = service.createCase(app, root, project.id, suite.id, {
    title: 'Entrar com senha válida', priority: 'high', tags: 'fumaça', description: 'Confere a entrada', testData: 'Pedido 1001',
    accountIds: [account.id], steps: [{ action: 'Informar e-mail e senha', expected: 'Abre o início' }],
  });
  service.markVersionReady(app, root, testCase.id, version.id);
  const plan = service.createTestPlan(app, root, project.id, 'Regressivo');
  service.addCasesToPlan(app, root, plan.id, {});
  const run = service.createRun(app, root, project.id, { name: 'Sprint 1' });
  service.addPlanToRun(app, root, run.id, plan.id);
  const execution = service.startExecution(app, root, run.id, '3.2.0');
  service.recordResult(app, root, execution.id, testCase.id, { status: 'failed' });
  const bug = service.createBug(app, root, project.id, {
    title: 'Erro 500 ao entrar', severity: 'high', status: 'open', caseId: testCase.id, executionId: execution.id,
    foundVersion: '3.2.0', tags: 'login',
  });
  service.changeBugStatus(app, root, bug.id, 'resolved', '3.2.1', 'Corrigido');

  const docId = service.createDoc(app, root, project.id, {
    title: 'Entrada', tags: 'fumaça, login',
    body: 'Como entrar.\n\n## Regras de negócio\n\n- **RN-01** Três tentativas.\n\n## Dúvidas em aberto\n\n| a | b |\n| --- | --- |\n| 1 | 2 |',
  });
  service.updateDoc(app, root, project.id, docId, {
    title: 'Entrada', tags: 'fumaça', body: 'Como entrar.\n\n## Regras\n\n- **RN-01** Cinco tentativas.', base: 1,
  });
  const proposals = service.proposeDocs(app, { ...root, via: 'Agente' }, project.id, [
    { path: 'Entrada', body: 'Outro texto' }, { path: 'Entrada / Senha', body: 'Página nova' },
  ]);
  const oldId = service.createDoc(app, root, project.id, { title: 'Antiga', body: 'x' });
  service.setDocArchived(app, root, project.id, oldId, true);

  const p = `/projects/${project.id}`;
  const d = `${p}/docs/${docId}`;
  const draft = `${p}/docs/${proposals[1].page.id}`;
  const e = `${p}/runs/${run.id}/executions/${execution.id}`;
  return {
    project,
    pages: [
      '/', '/projects', '/projects/new', '/account', '/account/password', '/account/tokens', '/api/docs',
      '/organization', '/users', '/users/new', '/profiles', '/profiles/new', '/profiles/1/edit', '/case-types',
      p, `${p}/edit`, `${p}/webhooks`, `${p}/reports`, `${p}/reports?period=1m&version=3.2.0&tag=login`, `${p}/reports/export.csv`,
      `${p}/cases`, `${p}/cases?archived=1&q=APP-1`, `${p}/cases/new`, `${p}/cases?suite=${suite.id}`, `${p}/cases/${testCase.id}`,
      `${p}/plans`, `${p}/plans/new`, `${p}/plans/${plan.id}`, `${p}/plans/${plan.id}/edit`,
      `${p}/runs`, `${p}/runs/new`, `${p}/runs/${run.id}`, `${p}/runs/${run.id}/edit`,
      e, `${e}/report`, `${e}/summary`, `${e}/summary/export.csv`,
      `${p}/accounts`, `${p}/tags`, `${p}/agent`, `${p}/cases/import`, `${p}/bugs?tag=login&version=3.2.0`,
      `${e}?case=${testCase.id}`, `${p}/bugs/new?execution=${execution.id}&case=${testCase.id}`,
      `${p}/docs`, `${p}/docs?q=tentativas`, `${p}/docs?tag=nada`, `${p}/docs?archived=1`, `${p}/docs/new?template=module`,
      `${p}/docs/export.zip`, `${p}/docs/rules`, `${p}/docs/rules?tag=fumaça`, `${p}/cases/new?tags=login:rn-01`,
      d, `${d}/edit`, `${d}/edit?proposal=1`, `${d}/history`, `${d}/history?version=1`, `${d}/proposal`,
      draft, `${draft}/proposal`, `${draft}/history`, `${p}/docs/${oldId}`,
      `${p}/bugs`, `${p}/bugs/new`, `${p}/bugs/${bug.id}`, `${p}/bugs/${bug.id}/edit`,
    ],
  };
}

// withDemo prepara uma instalação com o projeto de exemplo e os anexos em disco.
export async function withDemo() {
  const base = await withRoot();
  base.app.files = new FileStorage(path.join(tempDir(), 'attachments'));
  return { ...base, ...demo(base.app, base.root) };
}
