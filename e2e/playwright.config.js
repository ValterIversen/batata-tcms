import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { defineConfig } from '@playwright/test';

// Cada rodada usa um diretório de dados novo: o teste começa pela instalação.
const port = process.env.E2E_PORT ?? '8099';
const dataDir = (process.env.E2E_DATA_DIR ??= mkdtempSync(join(tmpdir(), 'batata-e2e-')));
// O teste atende nesta porta e lê os e-mails que o sistema envia.
const smtpPort = (process.env.E2E_SMTP_PORT ??= '8098');

export default defineConfig({
  testDir: '.',
  timeout: 60_000,
  retries: 0,
  use: {
    baseURL: `http://localhost:${port}`,
    locale: 'pt-BR',
    viewport: { width: 1280, height: 800 },
    // No próprio computador, E2E_CHANNEL=chrome usa o Chrome já instalado.
    channel: process.env.E2E_CHANNEL,
    actionTimeout: 10_000,
    trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node ../bin/batata.ts',
    url: `http://localhost:${port}/healthz`,
    env: {
      BATATA_PORT: port,
      BATATA_DATA_DIR: dataDir,
      BATATA_SMTP_HOST: `127.0.0.1:${smtpPort}`,
      BATATA_SMTP_FROM: 'Batata TCMS <tcms@batata.test>',
    },
    reuseExistingServer: false,
  },
});
