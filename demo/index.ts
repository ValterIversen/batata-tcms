import { readFileSync } from 'node:fs';

import { caseKey, suitePath, type Execution, type Project, type ResultStatus, type TestCase, type User } from '../lib/domain/index.ts';
import * as service from '../lib/service/index.ts';
import { accounts, appCases, bugs, cases, pages, people, proposal, releases, type DemoCase, type Release } from './content.ts';

// password vale para todas as contas da demonstração.
export const password = 'batata-demo';

const file = (name: string) => readFileSync(new URL(`files/${name}`, import.meta.url));

// Demo guarda o que os passos da criação têm em comum.
interface Demo {
  app: service.App;
  // at leva o relógio para as 10 h de um dia no passado, mais alguns minutos.
  at(daysAgo: number, minutes?: number): void;
  users: Map<string, User>;
  // profiles guarda os perfis iniciais pelo nome.
  profiles: Map<string, number>;
  project: Project;
  cases: Map<string, TestCase>;
  random: () => number;
}

// createDemo cria a loja fictícia, com meses de casos, execuções, bugs e documentação.
// O relógio anda para trás e para a frente: cada coisa nasce no dia em que teria
// acontecido.
export async function createDemo(base: service.App, now = new Date()): Promise<void> {
  let clock = now;
  const at = (daysAgo: number, minutes = 0) => {
    clock = new Date(now.getFullYear(), now.getMonth(), now.getDate() - daysAgo, 10, minutes);
    if (clock > now) clock = new Date(now.getTime() - (60 - (minutes % 60)) * 1000);
  };
  const app = { ...base, now: () => clock };
  const demo = await createTeam(app, at);
  createLibrary(demo);
  createDocs(demo);
  createRuns(demo);
  await createBugs(demo);
  createAppProject(demo);
}

// createTeam cria a organização, as pessoas e o projeto da loja.
async function createTeam(app: service.App, at: Demo['at']): Promise<Demo> {
  at(210);
  const [owner, ...team] = people;
  const root = await service.setup(app, {
    name: 'Loja Batata', colorPrimary: '#2563eb', colorSecondary: '#f59e0b', colorAccent: '#16a34a', locale: 'pt-BR',
    logo: { data: file('logo.svg'), mime: 'image/svg+xml' }, rootName: owner.name, rootEmail: owner.email, rootPassword: password,
  });
  const profiles = new Map(service.listProfiles(app).map((profile) => [profile.name, profile.id]));
  const project = service.createProject(app, root, {
    key: 'LOJA', name: 'Loja virtual', description: 'Site da Loja Batata: catálogo, checkout e pedidos.',
  });
  const users = new Map([[owner.name, root]]);
  for (const { name, email, profile } of team) {
    const { user, password: temporary } = await service.createUser(app, root, {
      name, email, locale: 'pt-BR', projectId: project.id, profileId: profiles.get(profile),
    });
    await service.changePassword(app, user.id, temporary, password);
    users.set(name, (await service.authenticate(app, email, password, '127.0.0.1')).user);
  }
  for (const account of accounts) service.createTestAccount(app, root, project.id, account);
  return { app, at, users, profiles, project, cases: new Map(), random: seeded(7) };
}

const toDraft = ({ suite, title, tags, priority, pre, data, automated, accounts, steps }: DemoCase): service.CaseDraft => ({
  suite: suitePath(suite), title, tags, priority, preconditions: pre, testData: data, automated, accounts: accounts?.split(', '),
  steps: steps.flatMap((action, i) => (i % 2 ? [] : [{ action, expected: steps[i + 1] }])),
});

// createLibrary escreve os casos e os planos. Os rascunhos são de um agente de IA.
function createLibrary({ app, at, users, project, cases: created }: Demo): void {
  const qa = users.get('Bia Martins')!;
  const write = (author: User, items: DemoCase[]) => service.createCases(app, author, project.id, items.map(toDraft)).map((result, i) => {
    created.set(items[i].title, result.case);
    return result.case.id;
  });
  at(165);
  service.markCasesReady(app, qa, write(qa, cases.filter((item) => !item.draft)));
  at(4);
  write({ ...qa, via: 'Claude' }, cases.filter((item) => item.draft));

  at(163);
  const regression = service.createTestPlan(app, qa, project.id, 'Regressivo', 'Tudo o que roda antes de cada versão.');
  service.addCasesToPlan(app, qa, regression.id, {});
  const smoke = service.createTestPlan(app, qa, project.id, 'Fumaça', 'O mínimo para saber se a loja está de pé.');
  service.addCasesToPlan(app, qa, smoke.id, { tag: 'smoke' });
}

// createDocs publica a documentação, registra uma mudança no sistema e deixa uma proposta
// da IA esperando aprovação.
function createDocs({ app, at, users, project }: Demo): void {
  const ids = new Map<string, number>();
  for (const { title, tags, body = '', parent = '', author, daysAgo } of pages) {
    at(daysAgo);
    ids.set(title, service.createDoc(app, users.get(author)!, project.id, { title, tags, body, parentId: ids.get(parent) }));
  }

  at(39);
  for (const { title, tags, parent = '', author, change, changed = '' } of pages) {
    if (!change) continue;
    service.updateDoc(app, users.get(author)!, project.id, ids.get(title)!, {
      title, tags, body: changed, parentId: ids.get(parent), note: change, base: 1, behavior: true, systemVersion: '1.4.0',
    });
  }

  at(1);
  service.proposeDocs(app, { ...users.get('Caio Nunes')!, via: 'Claude' }, project.id, [proposal]);
}

// createRuns executa o plano regressivo a cada versão. A última ainda está em andamento.
function createRuns(demo: Demo): void {
  const { app, at, users, project } = demo;
  const testers = [users.get('Bia Martins')!, users.get('Davi Rocha')!];
  const [qa] = testers;
  const plan = service.listTestPlans(app, qa, project.id, true).find(({ name }) => name === 'Regressivo')!;
  for (const release of releases) {
    const { build, daysAgo } = release;
    at(daysAgo);
    const run = service.createRun(app, qa, project.id, {
      name: `Regressivo ${build}`, environment: 'Homologação', build, assigneeIds: testers.map(({ id }) => id),
    });
    service.addPlanToRun(app, qa, run.id, plan.id);
    const execution = service.startExecution(app, qa, run.id, build);
    execute(demo, execution, release, testers);
    if (release === releases.at(-1)) continue;
    at(daysAgo - 1);
    service.closeExecution(app, qa, execution.id);
  }
}

const comments: Partial<Record<ResultStatus, string>> = {
  failed: 'Diferente do esperado. Veja o bug ligado a este caso.',
  blocked: 'O ambiente de homologação caiu durante o teste.',
};

function execute({ app, at, random }: Demo, execution: Execution, release: Release, testers: User[]): void {
  const { results } = service.getExecution(app, testers[0], execution.id);
  for (const [i, { title, caseId }] of results.entries()) {
    const chance = Math.floor(random() * 100);
    const failed = release.failing.includes(title);
    // O que falta executar na versão atual.
    if (!failed && release === releases.at(-1) && i >= Math.floor((results.length * 3) / 5)) continue;
    const status: ResultStatus = failed || chance < release.failures ? 'failed'
      : chance < release.failures + 4 ? 'blocked'
      : chance < release.failures + 6 ? 'skipped' : 'passed';
    at(release.daysAgo, 5 + i);
    service.recordResult(app, testers[i % 2], execution.id, caseId, { status, comment: comments[status] });
  }
}

// createBugs abre os bugs no dia em que teriam aparecido e conta a história de cada um.
async function createBugs({ app, at, users, project, cases: created }: Demo): Promise<void> {
  const root = users.get(people[0].name)!;
  const executions = new Map(service.listRuns(app, root, project.id, true).map((run) => {
    const [execution] = service.getRun(app, root, run.id).executions;
    return [execution.build, execution.id];
  }));

  for (const item of bugs) {
    at(item.daysAgo, 30);
    const reporter = users.get(item.reporter)!;
    const assignee = users.get(item.assignee)!;
    const testCase = item.testCase ? created.get(item.testCase) : undefined;
    const bug = service.createBug(app, reporter, project.id, {
      title: item.title, tags: item.tags, severity: item.severity, status: 'open', foundVersion: item.found, environment: 'Homologação',
      description: item.description, steps: item.steps, actual: item.got, expected: item.want, assigneeId: assignee.id,
      caseId: testCase?.id, executionId: testCase && executions.get(item.found),
    });
    if (item.evidence) {
      await service.attachToBug(app, reporter, bug.id, { filename: 'carrinho.png', mime: 'image/png', content: [file('carrinho.png')] });
    }
    // PO registra bugs, mas quem confere a correção é QA.
    const tester = item.reporter === 'Duda Lopes' ? users.get('Bia Martins')! : reporter;
    for (const [i, { daysAgo, status, fixed, note }] of (item.moves ?? []).entries()) {
      at(daysAgo, 40 + i);
      service.changeBugStatus(app, status === 'in_progress' || status === 'resolved' ? assignee : tester, bug.id, status, fixed, note);
    }
  }
}

// createAppProject cria um segundo projeto, menor, para a tela inicial ter o que comparar.
function createAppProject({ app, at, users, profiles }: Demo): void {
  const [owner, ...team] = people;
  const root = users.get(owner.name)!;
  const tester = users.get('Davi Rocha')!;
  at(60);
  const project = service.createProject(app, root, {
    key: 'APP', name: 'Aplicativo', description: 'Aplicativo da Loja Batata para Android e iPhone.',
  });
  for (const { name, profile } of team) service.setProjectMember(app, root, project.id, users.get(name)!.id, profiles.get(profile)!);
  const created = service.createCases(app, root, project.id, appCases.map(toDraft)).map((result) => result.case);
  service.markCasesReady(app, root, created.map(({ id }) => id));

  at(5);
  const { execution } = service.openRun(app, tester, project.key, {
    name: 'Regressivo 2.1.0', environment: 'Homologação', build: '2.1.0', cases: created.map(({ seq }) => caseKey(project.key, seq)),
  });
  for (const [i, { id }] of created.slice(0, -1).entries()) {
    at(5, 5 + i);
    service.recordResult(app, tester, execution.id, id, { status: 'passed' });
  }
}

// seeded sorteia sempre a mesma sequência, para a demonstração sair igual toda vez.
function seeded(seed: number): () => number {
  let state = seed;
  return () => {
    state = (state * 48_271) % 2_147_483_647;
    return state / 2_147_483_647;
  };
}
