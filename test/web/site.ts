import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import net from 'node:net';
import path from 'node:path';

import { decodeHTML } from 'entities';

import { loadConfig } from '../../lib/config.ts';
import type { User } from '../../lib/domain/index.ts';
import { FileStorage } from '../../lib/files.ts';
import type { Runtime } from '../../lib/runtime.ts';
import { startServer } from '../../lib/server.ts';
import * as service from '../../lib/service/index.ts';
import { flashCookie } from '../../lib/web/flash.ts';
import { join, newApp, tempDir, withRoot } from '../helpers.ts';

// Os testes daqui sobem o sistema inteiro com o build de produção, então rodam depois de
// "npm run build".

export const rootPassword = 'senha-super-secreta';
const root = path.join(import.meta.dirname, '../..');
const shared = globalThis as { batataRuntime?: Runtime };

const freePort = () => new Promise<number>((resolve) => {
  const probe = net.createServer().listen(0, () => {
    const { port } = probe.address() as net.AddressInfo;
    probe.close(() => resolve(port));
  });
});

const port = await freePort();
export const baseUrl = `http://localhost:${port}`;

shared.batataRuntime = { app: newApp().app, config: loadConfig({ BATATA_PORT: String(port) }) };
// O servidor não segura o processo: ele termina junto com o último teste.
(await startServer({ root })).unref().on('connection', (socket) => socket.unref());

// newSite prepara uma instalação limpa e aponta o servidor para ela. O servidor é um só
// por arquivo de teste: cada teste troca o banco por baixo dele.
export async function newSite(options: { mail?: boolean; database?: string } = {}) {
  const { app, root: owner, clock } = await withRoot(options.database);
  app.files = new FileStorage(path.join(tempDir(), 'attachments'));
  const inbox: { to: string; body: string }[] = [];
  if (options.mail) app.mailer = { send: async (to, _subject, body) => void inbox.push({ to, body }) };
  const config = loadConfig({ BATATA_PORT: String(port), ...(options.mail && { BATATA_SMTP_HOST: 'smtp.batata.test' }) });
  shared.batataRuntime = { app, config };
  return { app, root: owner, clock, inbox, browser: new Browser(app) };
}

// lastCode é o código do último e-mail, que tem de ter ido para o endereço certo.
export function lastCode(inbox: { to: string; body: string }[], to: string): string {
  const mail = inbox.at(-1);
  assert.equal(mail?.to, to, 'o código foi para outro endereço');
  return /^\d{6}$/m.exec(mail!.body)![0];
}

type Values = Record<string, string | number | File | (string | number | File)[]>;

function fill(form: FormData, values: Values, prefix = ''): FormData {
  for (const [name, value] of Object.entries(values)) {
    form.delete(prefix + name);
    for (const item of [value].flat()) form.append(prefix + name, item instanceof File ? item : String(item));
  }
  return form;
}

// Screen é uma resposta do servidor.
export class Screen {
  status: number;
  // path é onde a pessoa terminou, depois dos redirecionamentos.
  path: string;
  html: string;

  constructor(status: number, url: string, html: string) {
    this.status = status;
    this.path = url.replace(baseUrl, '');
    // Os scripts repetem o conteúdo da tela, e o React separa os textos com comentários.
    this.html = html.replace(/<script\b.*?<\/script>/gs, '').replace(/<!--.*?-->/gs, '');
  }

  // text é o que a pessoa lê.
  get text(): string {
    return decodeHTML(this.html.replace(/<[^>]+>/g, ' ')).replace(/\s+/g, ' ');
  }

  // has confere trechos do texto ou do HTML.
  has(...parts: string[]): this {
    for (const part of parts) assert.ok(this.includes(part), `${this.path}: faltou ${JSON.stringify(part)} em: ${this.text.slice(0, 3000)}`);
    return this;
  }

  lacks(...parts: string[]): this {
    for (const part of parts) assert.ok(!this.includes(part), `${this.path}: não deveria ter ${JSON.stringify(part)}`);
    return this;
  }

  includes(part: string): boolean {
    return this.html.includes(part) || this.text.includes(part);
  }

  // form acha o formulário pelo que ele contém: um botão ou o nome de um campo.
  form(content: string): string {
    const forms = [...this.html.matchAll(/<form\b.*?<\/form>/gs)].map(([form]) => form);
    const found = forms.find((form) => form.includes(content));
    if (!found) assert.fail(`${this.path}: nenhum formulário com ${JSON.stringify(content)} em: ${this.text.slice(0, 2000)}`);
    return found;
  }

  hasForm(content: string): boolean {
    return [...this.html.matchAll(/<form\b.*?<\/form>/gs)].some(([form]) => form.includes(content));
  }
}

const attribute = (tag: string, name: string): string | undefined => {
  const match = new RegExp(`\\s${name}="([^"]*)"`).exec(tag);
  return match ? decodeHTML(match[1]) : undefined;
};

// defaults lê os campos como o navegador os enviaria sem ninguém mexer neles.
export function defaults(form: string): FormData {
  const data = new FormData();
  for (const [tag, kind, content = ''] of form.matchAll(/<(input)\b[^>]*>|<(?:select|textarea)\b[^>]*>(.*?)<\/(?:select|textarea)>/gs)) {
    const name = attribute(tag, 'name');
    if (!name || /\sdisabled(=|\s|>)/.test(tag.slice(0, tag.indexOf('>') + 1))) continue;
    if (tag.startsWith('<textarea')) {
      data.append(name, decodeHTML(content.replace(/^\n/, '')));
    } else if (tag.startsWith('<select')) {
      const options = [...content.matchAll(/<option\b[^>]*>/g)].map(([option]) => option);
      const chosen = options.find((option) => /\sselected/.test(option)) ?? options.at(0);
      if (chosen) data.append(name, attribute(chosen, 'value') ?? '');
    } else if (kind && attribute(tag, 'type') !== 'file' && (!/type="(checkbox|radio)"/.test(tag) || /\schecked/.test(tag))) {
      data.append(name, attribute(tag, 'value') ?? (/type="checkbox"/.test(tag) ? 'on' : ''));
    }
  }
  return data;
}

const manifest = (name: string) => JSON.parse(readFileSync(path.join(root, '.next', name), 'utf8'));

// paths são os endereços das telas e dos downloads, com os parâmetros entre colchetes.
export const paths: string[] = Object.values(manifest('app-path-routes-manifest.json') as Record<string, string>)
  .filter((route) => !route.startsWith('/_') && !route.startsWith('/api/v1/'));

export interface Action {
  id: string;
  // name é a pasta e o nome, como "cases#createSuite".
  name: string;
  // args são os nomes dos argumentos que vêm do navegador, antes do formulário.
  args: string[];
  // page é uma tela que usa a ação: é para o endereço dela que o navegador a envia.
  page: string;
}

interface ActionEntry {
  filename: string;
  exportedName: string;
  workers: Record<string, unknown>;
}

// actions são as Server Actions do build. Os argumentos saem do código, para uma ação nova
// entrar nos testes sozinha.
export const actions: Action[] = Object.entries(manifest('server/server-reference-manifest.json').node as Record<string, ActionEntry>)
  .map(([id, { filename, exportedName, workers }]) => {
    const source = readFileSync(path.join(root, filename), 'utf8');
    const [, helper, list] = new RegExp(`export const ${exportedName} = (\\w+)\\((?:'[^']+', )?(?:async )?\\((?:\\{[^}]*\\}|\\w+)?([^)]*)\\)`).exec(source)
      ?? assert.fail(`${filename}: não entendi a ação ${exportedName}`);
    const args = [...list.matchAll(/, _?(\w+)/g)].map(([, name]) => name);
    // Os atalhos, como runAction, recebem o projeto e não o repassam.
    if (!['action', 'reply'].includes(helper) && args[0] !== 'projectId') args.unshift('projectId');
    const page = Object.keys(workers).find((worker) => !worker.includes('_not-found') && worker.endsWith('/page')) ?? '';
    return {
      id, args, name: `${path.basename(path.dirname(filename))}#${exportedName}`,
      page: page.replace(/^app|\/page$/g, '').replace(/\[\w+\]/g, '1') || '/',
    };
  });

// Browser é o navegador de alguém: guarda os cookies e segue os redirecionamentos.
export class Browser {
  app: service.App;
  cookies = new Map<string, string>();

  constructor(app: service.App) {
    this.app = app;
  }

  async fetch(url: string, init: RequestInit = {}): Promise<Response> {
    const headers = new Headers(init.headers);
    headers.set('cookie', [...this.cookies].map(([name, value]) => `${name}=${value}`).join('; '));
    if (!headers.has('origin')) headers.set('origin', baseUrl);
    const response = await fetch(baseUrl + url, { ...init, headers, redirect: 'manual', signal: AbortSignal.timeout(15_000) });
    for (const cookie of response.headers.getSetCookie()) {
      const [, name, value] = /^([^=]+)=([^;]*)/.exec(cookie)!;
      if (!value || /max-age=0\b|expires=thu, 01 jan 1970/i.test(cookie)) this.cookies.delete(name);
      else this.cookies.set(name, value);
    }
    return response;
  }

  async open(url: string, init?: RequestInit): Promise<Screen> {
    const response = await this.fetch(url, init);
    const location = response.headers.get('location');
    if (response.status >= 300 && response.status < 400 && location) {
      await response.body?.cancel();
      return this.open(new URL(location, baseUrl + url).href.replace(baseUrl, ''));
    }
    const screen = new Screen(response.status, baseUrl + url, await response.text());
    // A mensagem já foi lida: a tela apaga o cookie ao mostrá-la.
    if (response.headers.get('content-type')?.startsWith('text/html')) this.cookies.delete(flashCookie);
    return screen;
  }

  // submit abre a tela, preenche o formulário que tem o conteúdo pedido e o envia.
  async submit(from: string | Screen, content: string, values: Values = {}): Promise<Screen> {
    const screen = typeof from === 'string' ? await this.open(from) : from;
    return this.open(screen.path, { method: 'POST', body: fill(defaults(screen.form(content)), values) });
  }

  // call chama uma ação direto, como quem monta a requisição à mão. Devolve o código da
  // resposta.
  async call(name: string, args: (string | number)[], values: Values = {}, headers: Record<string, string> = {}): Promise<number> {
    const action = actions.find((item) => item.name === name) ?? assert.fail(`a ação ${name} não existe`);
    return (await this.send(action, [...args, {}, '$K1'], values, headers)).status;
  }

  // send envia os argumentos no formato do React: o formulário vai à parte, e "$K1" diz
  // onde ele entra.
  async send(action: Action, args: unknown[], values: Values, headers: Record<string, string> = {}): Promise<{ status: number; text: string }> {
    const body = fill(new FormData(), values, '_1_');
    body.append('0', JSON.stringify(args));
    const response = await this.fetch(action.page, {
      method: 'POST', body, headers: { 'next-action': action.id, accept: 'text/x-component', ...headers },
    });
    return { status: response.status, text: await response.text() };
  }

  async login(email: string, password = rootPassword): Promise<Screen> {
    this.cookies.clear();
    const screen = await this.submit('/login', 'name="password"', { email, password });
    screen.lacks('name="password"');
    return screen;
  }

  async logout(): Promise<Screen> {
    return this.submit('/account', '>Sair<');
  }

  // enter cria uma pessoa com o perfil no projeto e entra com ela.
  async enter(owner: User, projectId: number, profile: string): Promise<User> {
    const user = await join(this.app, owner, projectId, `Pessoa ${profile}`, profile);
    return this.enterAs(owner, user);
  }

  // enterAs troca a senha temporária da pessoa e entra com ela.
  async enterAs(owner: User, user: User): Promise<User> {
    const temporary = await service.resetPassword(this.app, owner, user.id);
    await service.changePassword(this.app, user.id, temporary, rootPassword);
    await this.login(user.email);
    return user;
  }
}

export const file = (name: string, content: string | Uint8Array<ArrayBuffer>): File => new File([content], name);
