import {
  caseKey, suitePath, suitePaths, validCaseStatus, ValidationError, validPriority,
  type CaseFilter, type CaseVersion, type Project, type TestCase,
} from '../domain/index.ts';
import { caseByKey, countCases, createCases, listCases, saveCaseDraft, type CaseDraft } from '../service/index.ts';
import * as store from '../store/index.ts';
import { flag, list as listOf, object, oneOrMany, readBody, text, type Body } from './body.ts';
import { accountJson } from './projects.ts';
import { json, link, projectOf, tagParam, type Context, type Handler } from './router.ts';

// perPage é o tamanho da página na listagem.
const perPage = 200;

const caseFields = {
  suite: text, title: text, description: text, preconditions: text, test_data: text, priority: text, type: text, automated: flag,
  tags: listOf(text), accounts: listOf(text), steps: listOf(object({ action: text, expected: text })),
};

const draftFrom = (body: Body<typeof caseFields>): CaseDraft => ({
  title: body.title ?? '',
  description: body.description,
  preconditions: body.preconditions,
  testData: body.test_data,
  priority: body.priority ?? '',
  automated: body.automated,
  tags: body.tags?.join(','),
  steps: (body.steps ?? []).map(({ action = '', expected = '' }) => ({ action, expected })),
  suite: suitePath(body.suite ?? ''),
  type: body.type,
  accounts: body.accounts,
});

// list traz os casos sem os passos: serve para achar o que já existe antes de criar
// outro.
export const list: Handler = (context) => {
  const { app, user, query } = context;
  const project = projectOf(context);
  const paths = suitePaths(store.listSuites(app.db, project.id));

  const problems = new ValidationError();
  const filter: CaseFilter = { tag: tagParam(query), query: query.get('q') ?? '' };
  const status = query.get('status') ?? '';
  const priority = query.get('priority') ?? '';
  if (validCaseStatus(status)) filter.status = status;
  else if (status) problems.add('status', 'err.not_found');
  if (validPriority(priority)) filter.priority = priority;
  else if (priority) problems.add('priority', 'err.not_found');
  const wanted = suitePath(query.get('suite') ?? '').join(' / ').toLowerCase();
  if (wanted) {
    filter.suiteId = [...paths].find(([, path]) => path.toLowerCase() === wanted)?.[0];
    filter.includeSubSuites = true;
    if (!filter.suiteId) problems.add('suite', 'err.not_found');
  }
  problems.throwIfAny();

  const total = countCases(app, user, project.id, filter);
  const page = Math.max(Math.trunc(Number(query.get('page'))) || 1, 1);
  const cases = listCases(app, user, project.id, { ...filter, limit: perPage, offset: (page - 1) * perPage });
  return json({
    cases: cases.map(({ case: testCase, version }) => ({
      key: caseKey(project.key, testCase.seq),
      title: version.title,
      suite: paths.get(testCase.suiteId),
      status: version.status,
      priority: version.priority,
      type: version.typeName,
      automated: version.automated,
      tags: store.caseTags(app.db, version.id),
    })),
    total,
    page,
    pages: Math.max(Math.ceil(total / perPage), 1),
  });
};

export const read: Handler = (context) => caseResponse(context, caseByKey(context.app, context.user, context.params.projectKey, context.params.caseKey));

// create cria casos em rascunho. Aprovar é decisão de uma pessoa, na tela.
export const create: Handler = async (context) => {
  const drafts = (await oneOrMany(context.request, 'cases', caseFields)).map(draftFrom);
  const project = projectOf(context);
  const results = createCases(context.app, context.user, project.id, drafts);
  const created = results.filter((result) => !result.existing).length;
  return json({
    cases: results.map((result) => ({
      key: caseKey(project.key, result.case.seq),
      title: result.version.title,
      status: result.version.status,
      url: link(context, `/projects/${project.id}/cases/${result.case.id}`),
      existing: result.existing,
    })),
    created,
    existing: results.length - created,
  }, 201);
};

export const update: Handler = async (context) => {
  const draft = draftFrom(await readBody(context.request, object(caseFields)));
  const project = projectOf(context);
  return caseResponse(context, { project, ...saveCaseDraft(context.app, context.user, project.key, context.params.caseKey, draft) });
};

function caseResponse(context: Context, { project, case: testCase, version }: { project: Project; case: TestCase; version: CaseVersion }): Response {
  return json({
    ...versionJson(version),
    key: caseKey(project.key, testCase.seq),
    suite: suitePaths(store.listSuites(context.app.db, project.id)).get(testCase.suiteId),
    status: version.status,
    archived: testCase.archived,
    url: link(context, `/projects/${project.id}/cases/${testCase.id}`),
  });
}

// versionJson é o conteúdo que se lê para executar um caso.
export const versionJson = (version: CaseVersion) => ({
  version: version.version,
  title: version.title,
  description: version.description,
  preconditions: version.preconditions,
  test_data: version.testData,
  priority: version.priority,
  type: version.typeName,
  automated: version.automated,
  tags: version.tags,
  accounts: version.accounts.map(accountJson),
  // Sem resultado esperado, o campo não vem.
  steps: version.steps.map(({ action, expected }) => ({ action, expected: expected || undefined })),
});
