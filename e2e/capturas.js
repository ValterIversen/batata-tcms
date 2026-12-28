// Refaz as imagens do README com `make screenshots`. Elas saem da demonstração,
// criada em uma pasta temporária: tudo o que aparece é inventado, e o banco de
// quem roda não entra.
import { execFileSync, spawn } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const target = fileURLToPath(new URL('../docs/screenshots/', import.meta.url));
const port = process.env.E2E_PORT ?? '8099';
const base = `http://localhost:${port}`;

const shots = [
  { name: 'execucao', user: 'bia', path: '/projects/1/runs/6/executions/6' },
  { name: 'execucao-escuro', user: 'bia', path: '/projects/1/runs/6/executions/6', theme: 'dark' },
  { name: 'casos', user: 'bia', path: '/projects/1/cases' },
  { name: 'documentacao', user: 'bia', path: '/projects/1/docs/2' },
  { name: 'regras', user: 'bia', path: '/projects/1/docs/rules' },
  { name: 'relatorio', user: 'edu', path: '/projects/1/reports' },
];

const dataDir = mkdtempSync(`${tmpdir()}/batata-demo-`);
const env = { ...process.env, BATATA_DATA_DIR: dataDir, BATATA_PORT: port, BATATA_URL: '', BATATA_SMTP_HOST: '' };
execFileSync('go', ['run', './cmd/demo'], { cwd: root, env, stdio: 'inherit' });
const server = spawn('bin/batata', { cwd: root, env, stdio: 'ignore' });
let browser;

try {
  await until(async () => (await fetch(`${base}/healthz`)).ok);
  mkdirSync(target, { recursive: true });
  browser = await chromium.launch({ channel: process.env.E2E_CHANNEL });
  await Promise.all(shots.map(capture));
} finally {
  await browser?.close();
  server.kill();
  rmSync(dataDir, { recursive: true });
}

async function capture({ name, user, path, theme = 'light' }) {
  const page = await browser.newPage({
    locale: 'pt-BR',
    colorScheme: theme,
    viewport: { width: 1280, height: 800 },
    deviceScaleFactor: 1.5,
  });
  await page.goto(`${base}/login`);
  await page.locator('[name=email]').fill(`${user}@lojabatata.test`);
  await page.locator('[name=password]').fill('batata-demo');
  await page.getByRole('button', { name: 'Entrar' }).click();
  await page.waitForURL(`${base}/`);

  const response = await page.goto(base + path, { waitUntil: 'networkidle' });
  if (!response.ok()) throw new Error(`${name}: ${response.status()} em ${path}`);
  await page.screenshot({ path: `${target}${name}.png` });
}

async function until(ready) {
  for (let tries = 0; tries < 50; tries++) {
    if (await ready().catch(() => false)) return;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error('o servidor não subiu');
}
