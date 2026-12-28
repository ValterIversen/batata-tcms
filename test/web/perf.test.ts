import assert from 'node:assert/strict';
import path from 'node:path';
import { test } from 'node:test';

import type { User } from '../../lib/domain/index.ts';
import type { App } from '../../lib/service/index.ts';
import { newProject, tempDir } from '../helpers.ts';
import { newSite } from './site.ts';

// O tempo que a especificação promete para as telas principais, em milissegundos.
const budget = 300;

// Semeia um projeto grande (50 mil casos) e mede as telas pelo HTTP, como o navegador
// faria. BATATA_PERF_CASES troca o tamanho.
//
// Medir é lento, por isso só acontece com "npm run perf". No "npm test" entram poucos casos,
// só para conferir se cada tela abre: assim uma mudança no banco não quebra a medição sem
// ninguém ver.
const measuring = process.env.BATATA_PERF === '1';
const total = Number(process.env.BATATA_PERF_CASES) || (measuring ? 50_000 : 100);
const rounds = measuring ? 5 : 0;

test(`as telas abrem com ${total} casos`, { timeout: 300_000 }, async () => {
  const { app, root, browser } = await newSite({ database: path.join(tempDir(), 'perf.db') });
  const project = newProject(app, root, 'LOJA', 'Loja virtual');
  const seed = seedLarge(app, project.id, root, total);
  if (measuring) console.log(seed.counts);
  await browser.login(root.email);

  const home = `/projects/${project.id}`;
  const run = `${home}/runs/${seed.run}`;
  const execution = `${run}/executions/${seed.execution}`;
  const doc = `${home}/docs/${seed.doc}`;
  const pages: [string, string][] = [
    ['Início', '/'],
    ['Projetos', '/projects'],
    ['Projeto', home],
    ['Casos', `${home}/cases`],
    ['Casos, última página', `${home}/cases?page=100000`],
    ['Casos de uma suíte', `${home}/cases?suite=${seed.leafSuite}`],
    ['Casos, busca por título', `${home}/cases?q=cupom`],
    ['Casos, busca sem resultado', `${home}/cases?q=nao-existe-nada`],
    ['Casos por tag', `${home}/cases?tag=${seed.tag}`],
    ['Casos por prioridade e status', `${home}/cases?priority=high&status=ready`],
    ['Casos com arquivados', `${home}/cases?archived=1`],
    ['Caso', `${home}/cases/${seed.caseId}`],
    ['Caso, edição', `${home}/cases/${seed.draftCase}/versions/${seed.draftVersion}/edit`],
    ['Caso novo', `${home}/cases/new`],
    ['Importar casos', `${home}/cases/import`],
    ['Planos', `${home}/plans`],
    ['Plano', `${home}/plans/${seed.plan}`],
    ['Plano novo', `${home}/plans/new`],
    ['Runs', `${home}/runs`],
    ['Run', run],
    ['Run nova', `${home}/runs/new`],
    ['Execução', execution],
    ['Execução, resumo', `${execution}/summary`],
    ['Bugs', `${home}/bugs`],
    ['Bugs, última página', `${home}/bugs?page=1000`],
    ['Bugs abertos', `${home}/bugs?status=open`],
    ['Bugs, busca', `${home}/bugs?q=cupom`],
    ['Bug', `${home}/bugs/${seed.bug}`],
    ['Bug novo', `${home}/bugs/new`],
    ['Relatórios', `${home}/reports`],
    ['Relatórios, tudo', `${home}/reports?period=all`],
    ['Documentação', `${home}/docs`],
    ['Página da documentação', doc],
    ['Histórico da página', `${doc}/history`],
    ['Mudanças no sistema', `${home}/docs/changes`],
    ['Cobertura das regras', `${home}/docs/rules`],
    ['Contas de teste', `${home}/accounts`],
    ['Tags', `${home}/tags`],
  ];

  const slow: string[] = [];
  if (measuring) console.log(`${'tela'.padEnd(32)} ${'mediana'.padStart(10)} ${'pior'.padStart(10)} ${'KB'.padStart(7)}`);
  for (const [name, url] of pages) {
    const times: number[] = [];
    let size = 0;
    // A primeira abertura só aquece.
    for (let i = 0; i <= rounds; i++) {
      const started = performance.now();
      const response = await browser.fetch(url);
      size = (await response.arrayBuffer()).byteLength;
      assert.equal(response.status, 200, `${name} (${url})`);
      if (i > 0) times.push(performance.now() - started);
    }
    if (!measuring) continue;
    times.sort((a, b) => a - b);
    const median = times[Math.floor(times.length / 2)];
    const ms = (time: number) => `${time.toFixed(1)} ms`.padStart(10);
    console.log(`${name.padEnd(32)} ${ms(median)} ${ms(times.at(-1)!)} ${String(Math.round(size / 1024)).padStart(7)}`);
    if (median > budget) slow.push(`${name}: ${median.toFixed(0)} ms`);
  }
  assert.deepEqual(slow, [], `acima de ${budget} ms`);
});

const areas = ['Checkout', 'Carrinho', 'Catálogo', 'Conta', 'Pagamentos', 'Frete', 'Cupons', 'Busca', 'Pedidos', 'Devoluções', 'Estoque',
  'Avaliações', 'Favoritos', 'Notificações', 'Login', 'Cadastro', 'Administração', 'Relatórios', 'Integrações', 'Aplicativo'];
const words = ['checkout', 'pix', 'boleto', 'cartao', 'cupom', 'frete', 'estoque', 'login', 'cadastro', 'carrinho', 'busca', 'pedido',
  'devolucao', 'mobile', 'api', 'regressao', 'smoke', 'admin', 'email', 'nota'];

// seedLarge enche o projeto direto pelo SQL, porque passar pelo serviço levaria minutos. Os
// números imitam uma equipe que usa a ferramenta há um ano.
function seedLarge(app: App, projectId: number, root: User, total: number) {
  const { db } = app;
  let state = 42;
  // int sorteia sempre a mesma sequência, para uma medição se comparar com a outra.
  const int = (below: number): number => {
    state = (state * 48_271) % 2_147_483_647;
    return state % below;
  };
  const pick = <T>(...values: T[]): T => values[int(values.length)];
  const now = Math.floor(Date.now() / 1000);
  const day = 24 * 3600;
  const ago = () => now - int(365 * day);
  const insert = (table: string, columns: string) => {
    const sql = `INSERT OR IGNORE INTO ${table} (${columns}) VALUES (${columns.split(',').map(() => '?')})`;
    return (...values: (string | number | null)[]): number => {
      db.run(sql, ...values);
      return db.value('SELECT last_insert_rowid()');
    };
  };
  const seed = { counts: '', leafSuite: 0, caseId: 0, draftCase: 0, draftVersion: 0, plan: 0, run: 0, execution: 0, bug: 0, doc: 0, tag: '' };

  db.tx(() => {
    const users = [root.id];
    const user = insert('users', 'email, name, password_hash, created_at, updated_at');
    const member = insert('project_members', 'project_id, user_id, profile_id, created_at');
    const qa = db.value("SELECT id FROM profiles WHERE name = 'QA'");
    for (let i = 0; i < 10; i++) {
      const id = user(`pessoa${i}@loja.test`, `Pessoa ${i}`, 'x', now, now);
      member(projectId, id, qa, now);
      users.push(id);
    }
    const someone = () => pick(...users);
    const type = insert('case_types', 'name, created_at, updated_at');
    const types = ['Desempenho', 'Acessibilidade', 'Contrato', 'Exploratório'].map((name) => type(name, now, now));

    // Suítes: 20 áreas, 10 módulos em cada e 5 fluxos em cada módulo.
    const [modules, flows] = total < 1000 ? [1, 1] : [10, 5];
    const suite = insert('suites', 'project_id, parent_id, name, position, created_at, updated_at');
    const leaves: number[] = [];
    for (const [a, area] of areas.entries()) {
      const top = suite(projectId, null, area, a, now, now);
      for (let m = 0; m < modules; m++) {
        const module = suite(projectId, top, `${area} · módulo ${m + 1}`, m, now, now);
        for (let f = 0; f < flows; f++) leaves.push(suite(projectId, module, `Fluxo ${f + 1}`, f, now, now));
      }
    }
    seed.leafSuite = leaves[0];
    const tags = Array.from({ length: 120 }, (_, i) => `${words[i % words.length]}-${Math.floor(i / words.length)}`);
    seed.tag = tags[3];

    const testCase = insert('test_cases', 'project_id, suite_id, seq, position, archived_at, created_at, updated_at');
    const caseVersion = insert('case_versions', 'case_id, version, status, title, description, preconditions, test_data, priority, type_id, '
      + 'automated, created_by, created_at, updated_at');
    const step = insert('case_steps', 'version_id, position, action, expected');
    const caseTag = insert('case_tags', 'version_id, tag');
    const ready: { caseId: number; versionId: number }[] = [];
    let versions = 0;
    const newVersion = (caseId: number, number: number, status: string, created: number): number => {
      const title = `${pick(...areas)}: ${pick('Comprar', 'Pagar', 'Cancelar', 'Editar', 'Consultar')} `
        + `${pick('pedido', 'produto', 'assinatura', 'endereço')} com ${pick('cupom', 'Pix', 'boleto', 'cartão', 'frete grátis')}`;
      const id = caseVersion(caseId, number, status, title, 'Confere o comportamento descrito na documentação da área.',
        'Pessoa logada com um endereço cadastrado.', 'Produto em estoque, CEP 01001-000.', pick('low', 'medium', 'medium', 'high', 'critical'),
        pick(...types), int(10) < 3 ? 1 : 0, someone(), created, created);
      for (let i = 0; i < 4; i++) step(id, i, `Passo ${i + 1}: abrir a tela e preencher os campos.`, 'A tela mostra a mensagem de sucesso.');
      caseTag(id, pick(...tags));
      caseTag(id, pick(...tags));
      // Um caso em cada cinco testa uma das regras da documentação.
      if (int(5) === 0) {
        const module = `area-${int(20 * 9)}`;
        caseTag(id, module);
        caseTag(id, `${module}:rn-0${int(6) + 1}`);
      }
      versions++;
      return id;
    };
    for (let i = 0; i < total; i++) {
      const created = ago();
      const caseId = testCase(projectId, leaves[i % leaves.length], i + 1, Math.floor(i / leaves.length), int(50) === 0 ? now : null, created, created);
      const status = int(20) === 0 ? 'draft' : 'ready';
      const versionId = newVersion(caseId, 1, status, created);
      if (status === 'draft') continue;
      ready.push({ caseId, versionId });
      if (int(10) !== 0) continue;
      const draft = newVersion(caseId, 2, 'draft', created + 3600);
      if (!seed.draftCase) Object.assign(seed, { draftCase: caseId, draftVersion: draft });
    }
    seed.caseId = ready[Math.floor(ready.length / 2)].caseId;

    // Contas de teste usadas por alguns casos.
    const account = insert('test_accounts', 'project_id, name, login, password, created_at, updated_at');
    const accounts = Array.from({ length: 10 }, (_, i) => account(projectId, `Cliente ${i + 1}`, `cliente${i + 1}@loja.test`, 'senha', now, now));
    const caseAccount = insert('case_accounts', 'version_id, account_id');
    for (let i = 0; i < ready.length; i += 20) caseAccount(ready[i].versionId, pick(...accounts));

    // Planos de 500 casos cada.
    const plan = insert('test_plans', 'project_id, name, description, created_at, updated_at');
    const planItem = insert('test_plan_items', 'plan_id, case_id, version_id, position');
    for (let i = 0; i < 20; i++) {
      seed.plan = plan(projectId, `Plano ${i + 1}: ${areas[i]}`, '', now, now);
      for (let position = 0; position < Math.min(500, ready.length); position++) {
        const item = ready[int(ready.length)];
        planItem(seed.plan, item.caseId, item.versionId, position);
      }
    }

    // Runs de até mil casos, cada uma com duas execuções fechadas e uma aberta.
    const run = insert('runs', 'project_id, name, environment, build, created_by, created_at, updated_at');
    const runCase = insert('run_cases', 'run_id, case_id, version_id, position');
    const execution = insert('executions', 'run_id, number, status, build, created_by, closed_at, created_at, updated_at');
    const result = insert('execution_results', 'execution_id, case_id, version_id, position, status, comment, assignee_id, executed_by, '
      + 'executed_at, created_at, updated_at');
    const closed: { id: number; cases: typeof ready }[] = [];
    const runs = Math.min(30, total / 20);
    const size = Math.min(1000, ready.length);
    let results = 0;
    for (let r = 0; r < runs; r++) {
      const created = now - (runs - r) * 7 * day;
      seed.run = run(projectId, `Regressão semana ${r + 1}`, 'homologação', `1.${r}.0`, root.id, created, created);
      const cases = Array.from({ length: size }, (_, i) => ready[(r * size + i) % ready.length]);
      cases.forEach((item, position) => runCase(seed.run, item.caseId, item.versionId, position));
      for (let number = 1; number <= 3; number++) {
        const open = number === 3;
        seed.execution = execution(seed.run, number, open ? 'open' : 'closed', `1.${r}.${number}`, root.id,
          open ? null : created + number * day, created, created);
        for (const [position, item] of cases.entries()) {
          const done = pick('passed', 'passed', 'passed', 'passed', 'passed', 'passed', 'passed', 'failed', 'blocked', 'skipped', 'not_run');
          const status = open && int(10) < 4 ? 'not_run' : done;
          const executed = status !== 'not_run';
          result(seed.execution, item.caseId, item.versionId, position, status, '', someone(), executed ? someone() : null,
            executed ? created + 3600 : null, created, created);
          results++;
        }
        if (!open) closed.push({ id: seed.execution, cases });
      }
    }

    // Bugs: parte nasce de uma execução, parte é aberta à mão.
    const bug = insert('bugs', 'project_id, seq, title, description, steps, actual, expected, severity, status, environment, case_id, '
      + 'execution_id, reporter_id, assignee_id, found_version, fixed_version, created_at, updated_at');
    const bugTag = insert('bug_tags', 'bug_id, tag');
    const bugEvent = insert('bug_events', 'bug_id, user_id, from_status, to_status, created_at');
    const bugs = Math.min(3000, total);
    for (let i = 0; i < bugs; i++) {
      const created = ago();
      const status = pick('open', 'open', 'in_progress', 'resolved', 'closed', 'closed', 'not_a_bug');
      const from = int(10) < 4 && closed.length > 0 ? pick(...closed) : null;
      seed.bug = bug(projectId, i + 1, `Erro ao pagar com ${pick('cupom', 'Pix', 'boleto', 'cartão')} no ${pick(...areas)}`,
        'Aconteceu durante a regressão.', '1. Abrir o carrinho', 'Erro 500', 'Pedido criado', pick('low', 'medium', 'high', 'critical'), status,
        'homologação', from && from.cases[int(from.cases.length)].caseId, from && from.id, someone(), someone(), from ? '1.0.1' : '',
        status === 'resolved' || status === 'closed' ? '1.0.2' : '', created, created);
      bugTag(seed.bug, pick(...tags));
      bugEvent(seed.bug, someone(), '', 'open', created);
      if (status !== 'open') bugEvent(seed.bug, someone(), 'open', status, created + 3600);
    }

    // Documentação: 20 áreas com 9 páginas cada, três versões por página.
    const page = insert('doc_pages', 'project_id, parent_id, title, body, position, version, created_at, updated_at');
    const docVersion = insert('doc_versions', 'page_id, number, base, title, body, tags, note, author_id, behavior, system_version, created_at');
    const docTag = insert('doc_tags', 'page_id, tag');
    for (const [a, area] of areas.entries()) {
      const parent = page(projectId, null, area, docBody(area, 0), a, 3, now, now);
      for (let c = 0; c < 9; c++) {
        const title = `${area} · regra ${c + 1}`;
        const tag = pick(...tags);
        seed.doc = page(projectId, parent, title, docBody(title, 2), c, 3, now, now);
        docTag(seed.doc, tag);
        docTag(seed.doc, `area-${a * 9 + c}`);
        for (let number = 1; number <= 3; number++) {
          docVersion(seed.doc, number, number - 1, title, docBody(title, number - 1), tag, 'Ajuste do texto', someone(), number === 3 ? 1 : 0,
            number === 3 ? `1.${a}.0` : '', ago());
        }
      }
    }
    seed.counts = `${total} casos, ${versions} versões, ${areas.length * (1 + modules) + leaves.length} suítes, ${results} resultados, `
      + `${bugs} bugs, ${areas.length * 10} páginas`;
  });
  return seed;
}

// docBody escreve uma página parecida com as de verdade: texto, regras e uma tabela.
const docBody = (title: string, revision: number): string => [
  `# ${title}\n\nComo esta parte da loja funciona hoje.\n\n## Regras\n`,
  ...[1, 2, 3, 4, 5, 6].map((rule) => `- **RN-0${rule}** O cliente só segue quando a condição ${rule} é atendida (revisão ${revision}).`),
  '\n## Valores\n\n| Faixa | Desconto |\n| --- | --- |\n| até R$ 100 | 5% |\n| acima de R$ 100 | 10% |',
  ...[1, 2, 3, 4, 5, 6, 7, 8].map((paragraph) => `\nParágrafo ${paragraph} com detalhes do fluxo, mensagens de erro e casos de borda.`),
].join('\n');
