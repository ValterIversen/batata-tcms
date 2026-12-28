import {
  caseKey, ForbiddenError, NotFoundError, parseCaseKey, passRate,
  type Execution, type Project, type Result, type Run,
} from '../domain/index.ts';
import {
  attachToResult, closeExecution, getExecution, getResultForCase, listBugs, listRuns, openRun, recordResult, stepResults, submitResults,
} from '../service/index.ts';
import * as store from '../store/index.ts';
import { flag, list as listOf, object, readBody, text } from './body.ts';
import { attachmentJson, bugSummary } from './bugs.ts';
import { versionJson } from './cases.ts';
import { idParam, json, link, notFound, projectOf, uploadFrom, type Context, type Handler } from './router.ts';

// recentRuns limita a listagem: interessa o que está em andamento.
const recentRuns = 50;

const resultFields = { status: text, comment: text, steps: listOf(text) };

const resultsBody = object({
  run: text, plan: text, environment: text, build: text, new_execution: flag, close: flag,
  results: listOf(object({ case: text, ...resultFields })),
});

// submit recebe os resultados de uma rodada automatizada.
export const submit: Handler = async ({ app, user, request, params }) => {
  const { new_execution, results = [], run = '', ...body } = await readBody(request, resultsBody);
  const sent = submitResults(app, user, params.projectKey, {
    ...body, run, newExecution: new_execution,
    results: results.map((result) => ({ ...result, case: result.case ?? '', status: result.status ?? '' })),
  });
  return json({
    project: sent.project.key,
    run: { id: sent.run.id, name: sent.run.name },
    execution: executionJson(sent.execution),
    applied: sent.applied,
    ignored: sent.ignored,
  });
};

// list traz as runs ativas, com a última execução de cada uma.
export const list: Handler = (context) => {
  const { app, user } = context;
  const project = projectOf(context);
  return json({
    runs: listRuns(app, user, project.id).slice(0, recentRuns).map((run) => {
      const [latest] = store.listExecutions(app.db, run.id);
      return {
        name: run.name, description: run.description, environment: run.environment, build: run.build, cases: run.caseCount,
        url: link(context, `/projects/${project.id}/runs/${run.id}`),
        execution: latest && executionJson(latest),
      };
    }),
  });
};

const runBody = object({
  name: text, description: text, environment: text, build: text, plan: text, cases: listOf(text), suite: text, tag: text, new_execution: flag,
});

// open monta a run e abre a execução, para executar caso a caso.
export const open: Handler = async (context) => {
  const { new_execution, name = '', ...body } = await readBody(context.request, runBody);
  const opened = openRun(context.app, context.user, context.params.projectKey, { ...body, name, newExecution: new_execution });
  const results = store.listResults(context.app.db, opened.execution.id);
  return json({ ...runJson(context, { ...opened, results }), ignored: opened.ignored });
};

interface Opened {
  project: Project;
  run: Run;
  execution: Execution;
  results: Result[];
}

// executionOf carrega a execução do endereço, conferindo se ela é do projeto.
function executionOf(context: Context): Opened {
  const project = projectOf(context);
  try {
    const opened = getExecution(context.app, context.user, idParam(context.params, 'executionID'));
    // Uma execução de outro projeto não deve nem parecer que existe.
    if (opened.run.projectId !== project.id) throw new NotFoundError();
    return { ...opened, project };
  } catch (error) {
    throw error instanceof ForbiddenError ? new NotFoundError() : error;
  }
}

// read devolve o andamento de uma execução.
export const read: Handler = (context) => json(runJson(context, executionOf(context)));

export const close: Handler = (context) => {
  const opened = executionOf(context);
  closeExecution(context.app, context.user, opened.execution.id);
  return json(runJson(context, { ...opened, execution: { ...opened.execution, status: 'closed' } }));
};

// withCase carrega o caso do endereço dentro da execução.
const withCase = (respond: (context: Context, opened: Opened, result: Result) => Response | Promise<Response>): Handler => (context) => {
  const opened = executionOf(context);
  const seq = parseCaseKey(opened.project.key, context.params.caseKey);
  const result = opened.results.find((item) => item.seq === seq);
  return result ? respond(context, opened, result) : notFound('o caso não faz parte desta execução');
};

// readCase devolve o caso na versão fixada na run, que pode não ser a mais recente, com
// o resultado já registrado.
export const readCase: Handler = withCase((context, { project, execution }, { caseId }) => {
  const { app, user } = context;
  const { result, version } = getResultForCase(app, user, execution.id, caseId);
  const statuses = new Map(result.steps.map((step) => [step.position, step.status]));
  return json({
    ...versionJson(version),
    key: caseKey(project.key, result.seq),
    result: {
      status: result.status,
      comment: result.comment,
      steps: version.steps.map((_, position) => statuses.get(position) ?? 'not_run'),
      attachments: result.attachments.map(attachmentJson),
    },
    // Bugs já registrados para o caso, para não abrir o mesmo de novo.
    bugs: listBugs(app, user, project.id, { caseId }).map((bug) => bugSummary(context, project, bug)),
  });
});

export const record: Handler = async (context) => {
  const { status = '', comment, steps } = await readBody(context.request, object(resultFields));
  return withCase(({ app, user }, { project, execution }, { caseId, seq }) => {
    recordResult(app, user, execution.id, caseId, { status, comment, steps: stepResults(steps) });
    return json({ case: caseKey(project.key, seq), status, execution: executionJson(store.getExecution(app.db, execution.id)) });
  })(context);
};

// attach guarda a evidência do resultado de um caso.
export const attach: Handler = withCase(async (context, { execution }, { caseId }) =>
  json(attachmentJson(await attachToResult(context.app, context.user, execution.id, caseId, await uploadFrom(context))), 201));

const runJson = (context: Context, { project, run, execution, results }: Opened) => ({
  project: project.key,
  run: {
    id: run.id, name: run.name, environment: run.environment,
    url: link(context, `/projects/${project.id}/runs/${run.id}/executions/${execution.id}`),
  },
  execution: executionJson(execution),
  results: results.map((result) => ({
    case: caseKey(project.key, result.seq), title: result.title, priority: result.priority, status: result.status, comment: result.comment,
  })),
});

const executionJson = ({ id, number, status, build, progress }: Execution) => ({
  id, number, status, build,
  progress: {
    total: progress.total, passed: progress.passed, failed: progress.failed, blocked: progress.blocked, skipped: progress.skipped,
    not_run: progress.notRun, pass_rate: passRate(progress),
  },
});
