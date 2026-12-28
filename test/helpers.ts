import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { after } from 'node:test';

import { lowerCostForTests } from '../lib/auth.ts';
import {
  ForbiddenError, NotFoundError, ValidationError,
  type CaseVersion, type Permission, type Project, type Run, type Suite, type TestCase, type User,
} from '../lib/domain/index.ts';
import * as service from '../lib/service/index.ts';
import { createProfile, openDatabase } from '../lib/store/index.ts';

lowerCostForTests();

// tempDir cria uma pasta que some no fim dos testes do arquivo.
export function tempDir(): string {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'batata-test-'));
  after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

// newApp cria uma instalação limpa, com o banco na memória. O relógio anda quando o
// teste muda clock.now.
export function newApp(database = ':memory:'): { app: service.App; clock: { now: Date | null } } {
  const clock: { now: Date | null } = { now: null };
  const app: service.App = {
    db: openDatabase(database), now: () => clock.now ?? new Date(), files: null, mailer: null, fetch: null, baseUrl: '', log: null,
  };
  return { app, clock };
}

export const validSetup = (): service.SetupInput => ({
  name: 'Batata QA', colorPrimary: '#2563eb', colorSecondary: '#0f172a', colorAccent: '#16a34a',
  locale: 'pt-BR', logo: null, rootName: 'Raiz', rootEmail: 'root@batata.test', rootPassword: 'senha-super-secreta',
});

// withRoot devolve uma instalação já configurada e o usuário Root.
export async function withRoot(database?: string): Promise<{ app: service.App; root: User; clock: { now: Date | null } }> {
  const { app, clock } = newApp(database);
  return { app, clock, root: await service.setup(app, validSetup()) };
}

type Failure = 'forbidden' | 'not_found' | service.RuleCode | Record<string, string>;

// fails confere que a ação é recusada, e pelo motivo certo: um código, ou os campos
// com a mensagem de cada um.
export async function fails(action: () => unknown, want: Failure, message = ''): Promise<void> {
  let error: unknown;
  try {
    await action();
  } catch (thrown) {
    error = thrown;
  }
  const hint = `${message || 'ação'}: esperado ${JSON.stringify(want)}, veio ${error}`;
  if (want === 'forbidden') return assert.ok(error instanceof ForbiddenError, hint);
  if (want === 'not_found') return assert.ok(error instanceof NotFoundError, hint);
  if (typeof want === 'string') return assert.ok(service.isRule(error, want), hint);
  assert.ok(error instanceof ValidationError, hint);
  assert.partialDeepStrictEqual({ ...error.fields }, want, hint);
}

// newMember cria um usuário comum já cadastrado.
export const newMember = async (app: service.App, root: User, name: string, email: string): Promise<User> =>
  (await service.createUser(app, root, { name, email, locale: 'pt-BR' })).user;

// profileId acha um perfil pelo nome. "Leitor" não vem na instalação: é o de quem só
// acompanha o projeto, escreve na documentação e vê os relatórios.
export function profileId(app: service.App, name: string): number {
  const found = service.listProfiles(app).find((profile) => profile.name === name);
  if (found) return found.id;
  assert.equal(name, 'Leitor', `o perfil ${name} não existe`);
  const allowed: Permission[] = ['docs.write', 'reports.view'];
  return createProfile(app.db, name, allowed, new Date()).id;
}

// join cadastra alguém e o põe no projeto com o perfil.
export async function join(app: service.App, root: User, projectId: number, name: string, profile: string): Promise<User> {
  const user = await newMember(app, root, name, `${name.toLowerCase().replace(/\W/g, '')}@batata.test`);
  service.setProjectMember(app, root, projectId, user.id, profileId(app, profile));
  return user;
}

export const newViewer = (app: service.App, root: User, projectId: number): Promise<User> => join(app, root, projectId, 'Dev Leitor', 'Leitor');

export const newProject = (app: service.App, root: User, key = 'APP', name = 'App Mobile'): Project =>
  service.createProject(app, root, { key, name, description: '' });

// withSuite prepara também um projeto com uma suíte raiz.
export async function withSuite(): Promise<{
  app: service.App; root: User; clock: { now: Date | null }; project: Project; suite: Suite;
}> {
  const base = await withRoot();
  const project = newProject(base.app, base.root);
  return { ...base, project, suite: service.createSuite(base.app, base.root, project.id, null, 'Produto') };
}

export const caseInput = (title: string, extra: Partial<service.CaseInput> = {}): service.CaseInput => ({
  title,
  preconditions: 'Usuário logado',
  priority: 'high',
  tags: 'regressão, cupom',
  steps: [
    { action: 'Abrir a tela de cupons', expected: 'Lista carregada' },
    { action: 'Clicar em novo', expected: 'Formulário aberto' },
  ],
  ...extra,
});

// readyCase cria um caso já com a primeira versão marcada como pronta.
export function readyCase(
  app: service.App, actor: User, suite: Suite, title: string, extra: Partial<service.CaseInput> = {},
): { case: TestCase; version: CaseVersion } {
  const created = service.createCase(app, actor, suite.projectId, suite.id, caseInput(title, extra));
  service.markVersionReady(app, actor, created.case.id, created.version.id);
  return created;
}

// withRun monta um projeto com dois casos prontos e uma run com os dois.
export async function withRun(): Promise<{
  app: service.App; root: User; clock: { now: Date | null }; project: Project; suite: Suite; run: Run; cases: TestCase[];
}> {
  const base = await withSuite();
  const { app, root, project, suite } = base;
  const cases = ['Cadastrar cupom', 'Consultar cupom'].map((title) => readyCase(app, root, suite, title).case);
  const run = service.createRun(app, root, project.id, { name: 'Regressivo v3.2', environment: 'Staging', build: '3.2.0' });
  for (const item of cases) service.addCaseToRun(app, root, run.id, item.id);
  return { ...base, run, cases };
}

export const bugInput = (title: string, extra: Partial<service.BugInput> = {}): service.BugInput => ({
  title,
  description: 'O cupom não é salvo',
  steps: '1. Abrir a tela\n2. Salvar',
  actual: 'Erro 500',
  expected: 'Cupom salvo',
  severity: 'high',
  status: 'open',
  environment: 'Staging',
  ...extra,
});

export const upload = (filename: string, content = 'x', mime = ''): service.Upload =>
  ({ filename, mime, content: [Buffer.from(content)] });
