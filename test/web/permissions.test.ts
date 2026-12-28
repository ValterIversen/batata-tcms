import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { test } from 'node:test';

import { routes } from '../../lib/api/index.ts';
import { webhookEvents } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import { createProfile, type Db } from '../../lib/store/index.ts';
import { demo } from '../demo.ts';
import { join, newMember } from '../helpers.ts';
import { actions, baseUrl, file, newSite, paths } from './site.ts';

// ownScreens não pedem permissão: entrar no sistema e cuidar da própria conta.
const ownScreens = /^\/(setup|login|forgot-password|reset-password|account)(\/|$)/;
const ownActions = /^(setup|login|reset-password|account)#/;
// openReads são as leituras que não mostram nada de um projeto alheio.
const openReads = /^(\/|\/logo|\/healthz|\/projects|\/api\/docs|\/api\/v1\/(me|projects))$/;
// gatedReads são as que pedem permissão até de quem participa do projeto: os formulários,
// os relatórios e o que só o Root ou quem gerencia o projeto vê.
const gatedReads = /\/(new|edit|import|webhooks|reports|reports\/export\.csv)$|^\/(users|profiles|organization|case-types)(\/|$)/;

// Toda tela, ação e rota da API confere a permissão, inclusive as que ainda vão nascer.
// Quem está no projeto sem permissão nenhuma é recusado em tudo que muda alguma coisa, e
// quem não participa dele, também no que só mostra. O banco fica como estava.
test('tudo confere a permissão', async () => {
  const { app, root, browser } = await newSite();
  const { project } = demo(app, root);
  const image = () => ({ filename: 'tela.png', mime: 'image/png', content: [Buffer.from('imagem')] });
  await service.attachToBug(app, root, 1, image());
  await service.attachToResult(app, root, 1, 1, image());
  await service.attachToDocs(app, root, project.id, image());
  service.createWebhook(app, root, project.id, { url: 'https://exemplo.test/aviso', secret: '', events: [...webhookEvents] });
  service.createCaseType(app, root, 'Carga');
  createProfile(app.db, 'Visita', [], new Date());

  const first = (table: string) => app.db.value(`SELECT min(id) FROM ${table}`) as number;
  const ids: Record<string, string | number> = {
    projectId: project.id, suiteId: first('suites'), parentId: 0, caseId: first('test_cases'), versionId: first('case_versions'),
    planId: first('test_plans'), runId: first('runs'), executionId: first('executions'), bugId: first('bugs'),
    docId: first('doc_pages'), pageId: first('doc_pages'), proposalId: 1, number: 1, accountId: first('test_accounts'),
    webhookId: first('webhooks'), attachmentId: first('attachments'), userId: root.id, profileId: first('profiles'),
    typeId: first('case_types'), tokenId: 1, archived: 1, name: 'login', body: 'Texto',
    projectKey: 'APP', caseKey: 'APP-1', bugKey: 'APP-B1',
  };
  const value = (name: string) => ids[name.replace(/ID$/, 'Id')] ?? assert.fail(`falta um valor para ${name}`);
  const real = (path: string) => path.replace(/[{[](\w+)[}\]]/g, (_, name) => String(value(name)));

  const visitor = await join(app, root, project.id, 'Visita', 'Visita');
  const outsider = await newMember(app, root, 'De fora', 'fora@batata.test');
  for (const person of [visitor, outsider]) {
    await browser.enterAs(root, person);
    const token = service.createApiToken(app, person, 'Agente').value;
    const insider = person === visitor;
    const before = snapshot(app.db);
    const allowed: string[] = [];
    const refused = (name: string, status: number) => {
      // Para quem está no projeto, um 404 seria o teste que errou o endereço.
      if (status !== 403 && (insider || status !== 404)) allowed.push(`${name}: ${status}`);
    };
    const free = (path: string) => openReads.test(path) || (insider && !gatedReads.test(path));

    for (const path of paths.map(real)) {
      if (!ownScreens.test(path) && !free(path)) refused(path, (await browser.open(path)).status);
    }
    for (const action of actions.filter(({ name }) => !ownActions.test(name))) {
      const attachments = action.name === 'attachments#deleteAttachment' ? [1, 2, 3] : [1];
      for (const attachmentId of attachments) {
        const args = action.args.map((name) => (name === 'form' ? '$K1' : name === 'attachmentId' ? attachmentId : value(name)));
        const form = action.args.includes('form') || action.args.includes('body') ? [] : [{}, '$K1'];
        refused(action.name, (await browser.send(action, [...args, ...form], anyForm(project.id, root.id))).status);
      }
    }
    for (const { method, path } of routes) {
      if (method === 'GET' && free(`/api/v1${path}`)) continue;
      const upload = new FormData();
      upload.set('file', file('tela.png', 'imagem'));
      const body = method === 'GET' ? undefined : path.endsWith('/attachments') ? upload : '{}';
      const response = await fetch(`${baseUrl}/api/v1${real(path)}`, { method, body, headers: { authorization: `Bearer ${token}` } });
      await response.arrayBuffer();
      refused(`${method} ${path}`, response.status);
    }
    assert.deepEqual(allowed, [], `${person.name}: esperada uma recusa`);
    assert.deepEqual(snapshot(app.db), before, `${person.name} mudou o banco`);
  }
});

// anyForm tem todos os campos que as telas enviam, com valores aceitos: sem eles, a ação
// reclamaria do formulário antes de chegar à permissão.
const anyForm = (projectId: number, userId: number) => ({
  name: 'login', title: 'Título', description: 'Texto', body: 'Texto', note: 'Motivo', comment: 'Texto', key: 'NOVA',
  email: 'nova@batata.test', login: 'nova', url: 'https://exemplo.test/outro', tag: 'login', tags: 'login',
  suite_id: 1, case_id: 1, case_ids: 1, plan_id: 1, type_id: 1, version_id: 1, profile_id: 1,
  user_id: userId, assignee_id: userId, project_id: projectId, action: 'archive', direction: 'up', status: 'closed',
  severity: 'high', priority: 'high', active: 1, require: 1, step_action: 'Abrir', step_expected: 'Abre',
  permissions: 'cases.manage', events: 'bug.created', base: 2, proposal: 1, content: 'titulo,passos\nCaso,Abrir',
  file: file('casos.csv', 'titulo,passos\nCaso,Abrir'),
});

// snapshot resume o conteúdo de cada tabela, menos as que mudam só de alguém entrar ou usar
// um token.
function snapshot(db: Db): Record<string, string> {
  const tables = db.all("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'").map((row) => String(row.name));
  return Object.fromEntries(tables.filter((name) => !['sessions', 'login_attempts', 'api_tokens'].includes(name)).map((name) =>
    [name, createHash('sha256').update(JSON.stringify(db.all(`SELECT * FROM ${name}`))).digest('hex')]));
}
