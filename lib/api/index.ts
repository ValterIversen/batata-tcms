import fs from 'node:fs';

import type { App } from '../service/index.ts';
import { resourcePath } from '../root.ts';
import * as bugs from './bugs.ts';
import * as cases from './cases.ts';
import * as docs from './docs.ts';
import * as projects from './projects.ts';
import { createApi, type Handler, type Route } from './router.ts';
import * as runs from './runs.ts';

const route = (method: string, path: string, handler: Handler): Route => ({ method, path, handler });

// Dentro de /docs, os nomes fixos vêm antes de {docID}: vale o primeiro que servir.
export const routes: Route[] = [
  route('GET', '/me', projects.me),
  route('GET', '/projects', projects.list),
  route('GET', '/attachments/{attachmentID}', bugs.download),
  route('GET', '/projects/{projectKey}', projects.overview),
  route('GET', '/projects/{projectKey}/accounts', projects.accounts),

  route('GET', '/projects/{projectKey}/docs', docs.list),
  route('POST', '/projects/{projectKey}/docs', docs.propose),
  route('GET', '/projects/{projectKey}/docs/export.zip', docs.exportZip),
  route('POST', '/projects/{projectKey}/docs/attachments', docs.attach),
  route('GET', '/projects/{projectKey}/docs/changes', docs.changes),
  route('GET', '/projects/{projectKey}/docs/rules', docs.rules),
  route('GET', '/projects/{projectKey}/docs/{docID}', docs.read),
  route('GET', '/projects/{projectKey}/docs/{docID}/versions', docs.versions),
  route('GET', '/projects/{projectKey}/docs/{docID}/versions/{number}', docs.version),

  route('GET', '/projects/{projectKey}/cases', cases.list),
  route('POST', '/projects/{projectKey}/cases', cases.create),
  route('GET', '/projects/{projectKey}/cases/{caseKey}', cases.read),
  route('PUT', '/projects/{projectKey}/cases/{caseKey}', cases.update),

  // O pipeline manda tudo de uma vez em /results. Quem executa caso a caso abre a run
  // e usa os endpoints da execução.
  route('POST', '/projects/{projectKey}/results', runs.submit),
  route('GET', '/projects/{projectKey}/runs', runs.list),
  route('POST', '/projects/{projectKey}/runs', runs.open),
  route('GET', '/projects/{projectKey}/executions/{executionID}', runs.read),
  route('POST', '/projects/{projectKey}/executions/{executionID}/close', runs.close),
  route('GET', '/projects/{projectKey}/executions/{executionID}/cases/{caseKey}', runs.readCase),
  route('PUT', '/projects/{projectKey}/executions/{executionID}/cases/{caseKey}', runs.record),
  route('POST', '/projects/{projectKey}/executions/{executionID}/cases/{caseKey}/attachments', runs.attach),

  route('GET', '/projects/{projectKey}/bugs', bugs.list),
  route('POST', '/projects/{projectKey}/bugs', bugs.create),
  route('GET', '/projects/{projectKey}/bugs/{bugKey}', bugs.read),
  route('PATCH', '/projects/{projectKey}/bugs/{bugKey}', bugs.update),
  route('POST', '/projects/{projectKey}/bugs/{bugKey}/attachments', bugs.attach),
];

// openApiSpec é o documento publicado, usado também pela tela de documentação.
export const openApiSpec = (): string => fs.readFileSync(resourcePath('lib', 'api', 'openapi.json'), 'utf8');

let api: ReturnType<typeof createApi> | undefined;

// handleApi responde a uma requisição de /api/v1.
export const handleApi = (app: App, request: Request): Promise<Response> => (api ??= createApi(routes, openApiSpec()))(app, request);
