import assert from 'node:assert/strict';

import type { User } from '../../lib/domain/index.ts';
import { handleApi } from '../../lib/api/index.ts';
import { createApiToken, type App } from '../../lib/service/index.ts';

export const baseUrl = 'http://batata.test';

// send faz uma requisição à API como ela chegaria pela rede, com o corpo já escrito.
export async function send(
  app: App, method: string, path: string, init: { body?: BodyInit; headers?: Record<string, string> } = {},
): Promise<Response> {
  const written = new Response(init.body);
  const { headers } = written;
  const body = init.body && await written.arrayBuffer();
  for (const [name, value] of Object.entries({ host: 'batata.test', ...init.headers })) headers.set(name, value);
  return handleApi(app, new Request(`${baseUrl}/api/v1${path}`, { method, body, headers }));
}

export function fileForm(name: string, content: string | Uint8Array<ArrayBuffer>, field = 'file'): FormData {
  const form = new FormData();
  form.set(field, new File([content], name));
  return form;
}

// Agent fala com a API como um agente de IA, com um token da pessoa.
export function newAgent(app: App, user: User, name = 'Agente') {
  const headers = { authorization: `Bearer ${createApiToken(app, user, name).value}` };
  const request = async (want: number, method: string, path: string, body?: BodyInit): Promise<Response> => {
    const response = await send(app, method, path, { body, headers });
    if (response.status !== want) assert.fail(`${method} ${path}: esperado ${want}, veio ${response.status}: ${await response.text()}`);
    return response;
  };
  return {
    request,
    // O JSON volta sem tipo: o teste confere campo a campo o que quem usa a API recebe.
    call: async (method: string, path: string, want: number, body?: unknown): Promise<any> =>
      (await request(want, method, path, body === undefined ? undefined : JSON.stringify(body))).json(),
    attach: async (path: string, name: string, content: string, want = 201): Promise<any> =>
      (await request(want, 'POST', path, fileForm(name, content))).json(),
  };
}
