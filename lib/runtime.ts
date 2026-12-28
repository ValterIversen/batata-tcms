import path from 'node:path';

import { loadConfig, type Config } from './config.ts';
import { FileStorage } from './files.ts';
import { consoleLogger } from './log.ts';
import { createMailer } from './mail.ts';
import type { App } from './service/index.ts';
import { openDatabase } from './store/index.ts';

export interface Runtime {
  app: App;
  config: Config;
}

// createRuntime abre o banco e monta tudo o que os casos de uso precisam, com as
// configurações do ambiente.
export function createRuntime(config = loadConfig()): Runtime {
  return {
    config,
    app: {
      db: openDatabase(path.resolve(/* turbopackIgnore: true */ config.databasePath)),
      now: () => new Date(),
      files: new FileStorage(config.attachmentsDir),
      mailer: config.smtp && createMailer(config.smtp),
      fetch: globalThis.fetch,
      baseUrl: config.baseUrl,
      log: consoleLogger,
    },
  };
}

// O Next carrega este módulo mais de uma vez no mesmo processo, então o que já foi
// aberto fica no objeto global.
const shared = globalThis as { batataRuntime?: Runtime };

// getRuntime abre o banco no primeiro uso, e não ao carregar o módulo: o build do Next
// também o carrega, e lá não há banco nenhum.
export const getRuntime = (): Runtime => (shared.batataRuntime ??= createRuntime());

export const getApp = (): App => getRuntime().app;
