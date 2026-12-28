import { ForbiddenError, NotFoundError, ValidationError, type Project, type User } from '../domain/index.ts';
import { BodyTooLargeError, publicUrl, readUpload } from '../http.ts';
import { maxFileSize } from '../files.ts';
import { authenticateToken, projectByKey, RuleError, type App, type RuleCode, type Upload } from '../service/index.ts';
import { BadBodyError } from './body.ts';

// Context é o que cada endpoint recebe. O token já foi conferido.
export interface Context {
  app: App;
  user: User;
  request: Request;
  params: Record<string, string>;
  query: URLSearchParams;
}

export type Handler = (context: Context) => Response | Promise<Response>;

export interface Route {
  method: string;
  path: string;
  handler: Handler;
}

export const json = (payload: unknown, status = 200): Response =>
  Response.json(payload, { status, headers: { 'Content-Type': 'application/json; charset=utf-8' } });

export const problem = (status: number, error: string, message: string): Response => json({ error, message }, status);

export const notFound = (message = 'recurso não encontrado'): Response => problem(404, 'not_found', message);

// projectOf acha o projeto do endereço, conferindo se a pessoa participa dele.
export const projectOf = ({ app, user, params }: Context): Project => projectByKey(app, user, params.projectKey);

// link monta o endereço de uma tela, para quem usa a API mostrar às pessoas.
export const link = ({ app, request }: Context, path: string): string => publicUrl(app, request.headers) + path;

// rfc3339 escreve a data sem os milissegundos, que o banco não guarda.
export const rfc3339 = (at: Date): string => at.toISOString().replace(/\.\d+Z$/, 'Z');

// tagParam lê um filtro de tag do endereço.
export const tagParam = (query: URLSearchParams): string => (query.get('tag') ?? '').trim().toLowerCase();

// idParam lê um número do endereço. O que não é número não existe.
export function idParam(params: Record<string, string>, name: string): number {
  const id = Number(params[name]);
  if (!Number.isSafeInteger(id) || id <= 0) throw new NotFoundError();
  return id;
}

// uploadFrom lê o arquivo do campo "file", do jeito que o "curl -F" manda.
export async function uploadFrom({ request }: Context): Promise<Upload> {
  const file = await readUpload(request);
  if (!file) throw new MissingFileError();
  return { filename: file.name, mime: file.type, content: file.stream() as unknown as AsyncIterable<Uint8Array> };
}

class MissingFileError extends Error {}

// ruleResponses são as recusas do serviço que têm resposta própria.
const ruleResponses: Partial<Record<RuleCode, [number, string, string]>> = {
  unknown_project: [404, 'not_found', 'recurso não encontrado'],
  invalid_token: [401, 'invalid_token', 'token inválido ou revogado'],
  execution_closed: [409, 'execution_closed', 'execução encerrada não pode ser alterada'],
  run_empty: [422, 'run_empty', 'nenhum dos casos enviados tem versão pronta neste projeto'],
  case_not_ready: [422, 'case_not_ready', 'apenas casos com versão pronta entram em uma run'],
};

// fail traduz os erros em respostas.
function fail(app: App, path: string, error: unknown): Response {
  if (error instanceof ValidationError) return json({ error: 'validation_failed', message: 'corpo inválido', fields: error.fields }, 422);
  if (error instanceof NotFoundError) return notFound();
  if (error instanceof ForbiddenError) return problem(403, 'forbidden', 'sem permissão para esta operação');
  if (error instanceof BadBodyError) return problem(400, 'invalid_body', error.message);
  if (error instanceof MissingFileError) return problem(400, 'invalid_body', 'envie o arquivo no campo "file" de um multipart/form-data');
  if (error instanceof BodyTooLargeError) return problem(413, 'too_large', `o envio passa do limite de ${maxFileSize >> 20} MB por arquivo ou 5 MB por texto`);
  const known = error instanceof RuleError && ruleResponses[error.code];
  if (known) return problem(...known);
  app.log?.error('erro na API', { erro: error, rota: path });
  return problem(500, 'internal_error', 'erro interno');
}

// createApi monta quem responde às requisições de /api/v1. Aqui não há sessão: a
// autenticação é por token, no cabeçalho Authorization.
export function createApi(routes: Route[], spec: string): (app: App, request: Request) => Promise<Response> {
  const table = routes.map((route) => ({
    ...route,
    match: new RegExp(`^${route.path.replace(/[.]/g, '\\.').replace(/\{(\w+)\}/g, '(?<$1>[^/]+)')}$`),
  }));

  return async (app, request) => {
    const url = new URL(request.url);
    const path = url.pathname.replace(/^\/api\/v1/, '').replace(/\/$/, '');
    try {
      if (path === '/openapi.json') {
        return new Response(spec, { headers: { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'public, max-age=300' } });
      }
      const matches = table.filter((route) => route.match.test(path));
      if (matches.length === 0) return notFound('endpoint não encontrado');
      const route = matches.find((candidate) => candidate.method === request.method);
      if (!route) return problem(405, 'method_not_allowed', 'método não suportado neste endpoint');

      const token = /^Bearer (.*)$/.exec(request.headers.get('authorization') ?? '')?.[1];
      if (token === undefined) {
        const refused = problem(401, 'unauthorized', 'informe o cabeçalho Authorization: Bearer <token>');
        refused.headers.set('WWW-Authenticate', 'Bearer realm="batata"');
        return refused;
      }
      const user = authenticateToken(app, token);
      const params = Object.fromEntries(Object.entries(route.match.exec(path)!.groups ?? {}).map(([name, value]) => [name, decode(value)]));
      return await route.handler({ app, user, request, params, query: url.searchParams });
    } catch (error) {
      return fail(app, path, error);
    }
  };
}

function decode(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}
