import fs from 'node:fs';
import http, { type IncomingMessage, type ServerResponse } from 'node:http';
import path from 'node:path';

import { hashToken } from './auth.ts';
import { version } from './cli.ts';
import { loadConfig } from './config.ts';
import { maxUploadBody, partialHeader } from './http.ts';
import { consoleLogger as log } from './log.ts';
import { getApp, getRuntime } from './runtime.ts';
import * as store from './store/index.ts';

const minute = 60_000;
const hour = 60 * minute;

// Sem sessão, o maior envio é a logo da configuração inicial.
const maxAnonymousBody = 2 << 20;

export interface ServerOptions {
  // root é a pasta do sistema.
  root: string;
  dev?: boolean;
}

// startServer sobe o sistema: abre o banco, entrega as telas ao Next e cuida do que não é
// de tela nenhuma, como os limites de envio e a limpeza das tabelas.
export async function startServer({ root, dev = false }: ServerOptions): Promise<http.Server> {
  prepareEnvironment(root);
  // Abrir o banco aqui aplica as migrations antes do primeiro acesso, e um erro impede a
  // subida em vez de aparecer na primeira tela.
  const { app: { db }, config } = getRuntime();
  if (config.smtp && !config.baseUrl) {
    log.warn('SMTP configurado sem BATATA_URL: a recuperação de senha por e-mail fica desligada');
  } else if (!config.smtp && store.twoFactorInUse(db)) {
    log.warn('sem BATATA_SMTP_HOST, a confirmação em duas etapas fica suspensa: só a senha é pedida');
  }

  const { default: createNext } = await import('next');
  const server = http.createServer({ headersTimeout: 10_000, requestTimeout: 5 * minute, keepAliveTimeout: 2 * minute });
  const next = createNext({ dev, dir: root, port: config.port, hostname: 'localhost', httpServer: server });
  await next.prepare();
  const handle = next.getRequestHandler();
  server.on('request', (request, response) => {
    const refusal = refuseBody(request);
    if (refusal) return refuse(request, response, refusal);
    // O Next esconde das telas os cabeçalhos que ele mesmo usa.
    delete request.headers[partialHeader];
    if (request.headers.rsc || request.headers['next-action']) request.headers[partialHeader] = '1';
    void handle(request, response);
  });

  await new Promise<void>((resolve, reject) => {
    server.once('error', reject);
    server.listen(config.port, () => resolve());
  });
  // É por aqui que o Next busca a tela seguinte depois de uma ação.
  process.env.__NEXT_PRIVATE_ORIGIN = `http://localhost:${config.port}`;
  log.info('batata tcms no ar', { versao: version(), porta: config.port, banco: config.databasePath });

  cleanup(db);
  const timer = setInterval(cleanup, hour, db).unref();

  const stop = () => {
    log.info('encerrando o servidor');
    clearInterval(timer);
    // Quem está no meio de um envio tem um tempo para terminar.
    setTimeout(() => process.exit(0), 15_000).unref();
    server.close(() => process.exit(0));
    server.closeIdleConnections();
  };
  process.once('SIGINT', stop);
  process.once('SIGTERM', stop);
  return server;
}

// prepareEnvironment acerta o ambiente antes de carregar o Next, que troca a pasta atual
// e lê o .env por conta própria. O sistema só usa o que recebeu do ambiente: definir como
// vazio o que não veio impede o Next de trazer o resto do arquivo.
function prepareEnvironment(root: string): void {
  const { env } = process;
  env.BATATA_ROOT = root;
  env.BATATA_DATA_DIR = path.resolve(loadConfig().dataDir);
  env.NEXT_TELEMETRY_DISABLED = '1';
  for (const name of ['URL', 'SESSION_TTL', 'SECURE_COOKIE', 'SMTP_HOST', 'SMTP_USER', 'SMTP_PASSWORD', 'SMTP_FROM']) {
    env[`BATATA_${name}`] ??= '';
  }
  // No pacote pronto, a configuração do build vem num arquivo.
  const standalone = path.join(root, '.next', 'required-server-files.json');
  if (!fs.existsSync(path.join(root, 'next.config.ts')) && fs.existsSync(standalone)) {
    env.__NEXT_PRIVATE_STANDALONE_CONFIG = JSON.stringify(JSON.parse(fs.readFileSync(standalone, 'utf8')).config);
  }
}

// refuseBody barra os envios grandes demais antes de lê-los. A API mede os dela.
function refuseBody(request: IncomingMessage): number {
  if (request.method === 'GET' || request.method === 'HEAD' || request.url?.startsWith('/api/v1/')) return 0;
  const declared = request.headers['content-length'];
  const size = Number(declared ?? 0);
  if (size > maxUploadBody) return 413;
  if (hasSession(request)) return 0;
  // Sem o tamanho declarado, não há como saber antes de ler.
  if (declared === undefined && request.headers['transfer-encoding']) return 411;
  return size > maxAnonymousBody ? 413 : 0;
}

function hasSession(request: IncomingMessage): boolean {
  const id = /(?:^|;\s*)batata_session=([^;]+)/.exec(request.headers.cookie ?? '')?.[1];
  return id !== undefined && store.sessionUser(getApp().db, hashToken(id), new Date()) !== null;
}

// refuse responde depois de receber e descartar o envio: fechar a conexão no meio dele
// deixaria o navegador sem ler a resposta.
function refuse(request: IncomingMessage, response: ServerResponse, status: number): void {
  request.resume().once('end', () => {
    response.writeHead(status, { Connection: 'close', 'Content-Type': 'text/plain; charset=utf-8' });
    response.end(status === 413 ? 'Envio grande demais' : 'Faltou o tamanho do envio');
  });
}

// cleanup remove sessões expiradas e tentativas de login antigas, para que as tabelas não
// cresçam sem limite.
function cleanup(db: store.Db): void {
  const now = new Date();
  try {
    store.deleteExpiredSessions(db, now);
    store.deleteOldLoginAttempts(db, new Date(now.getTime() - 24 * hour));
    store.deleteExpiredPasswordResets(db, now);
    // Uma hora cobre a validade do código e a contagem dos envios recentes.
    store.deleteOldLoginCodes(db, new Date(now.getTime() - hour));
  } catch (error) {
    log.warn('falha ao limpar as tabelas', { erro: error });
  }
}
