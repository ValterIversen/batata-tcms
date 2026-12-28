import {
  buildReport, compare, failures, moduleTags, periodStart,
  type ExecutionReport, type ProjectReport, type ReportFilter, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requirePermission, type App } from './app.ts';
import { getExecution } from './runs.ts';

// projectReport monta os números do projeto no recorte pedido: cobertura, aprovação,
// bugs e as tabelas por módulo, versão e responsável. Versão ou tag que não existe
// no projeto é ignorada, e o relatório devolve o filtro que valeu. Os meses são os do
// fuso do servidor, como as datas na tela.
export function projectReport(app: App, actor: User, projectId: number, asked: ReportFilter): ProjectReport {
  requirePermission(app, actor, projectId, 'reports.view');
  const project = store.getProject(app.db, projectId);
  const versions = store.listVersions(app.db, projectId);
  const tags = reportTags(app, projectId);
  const filter = {
    period: asked.period,
    version: versions.includes(asked.version) ? asked.version : '',
    tag: tags.includes(asked.tag) ? asked.tag : '',
  };
  const now = app.now();
  const since = periodStart(filter.period, now);
  const report = buildReport({
    versions,
    cases: store.reportCases(app.db, projectId, filter.version, since),
    executions: store.reportExecutions(app.db, projectId, filter, since),
    bugs: store.reportBugs(app.db, projectId),
  }, filter, now);
  return { ...report, project, tags };
}

// reportTags junta as tags de módulo dos casos e dos bugs do projeto.
const reportTags = (app: App, projectId: number): string[] =>
  [...new Set(moduleTags([...store.listCaseTags(app.db, projectId), ...store.listBugTags(app.db, projectId)]))].sort(compare);

// executionReport monta o relatório de uma execução: resultados, falhas e os bugs
// ligados a cada falha.
export function executionReport(app: App, actor: User, executionId: number): ExecutionReport {
  const { execution, run, results } = getExecution(app, actor, executionId);
  const bugsByCase = store.bugsByCaseInExecution(app.db, executionId);
  return {
    project: store.getProject(app.db, run.projectId),
    run,
    execution,
    results,
    failures: failures(results).map((result) => ({ result, bugs: bugsByCase.get(result.caseId) ?? [] })),
    bugs: store.listBugsByExecution(app.db, executionId),
  };
}
