#!/usr/bin/env node
import path from 'node:path';

// A pasta do sistema é a do código, e não a de onde o comando foi chamado.
const root = path.dirname(import.meta.dirname);
process.env.BATATA_ROOT ??= root;

const [command, ...args] = process.argv.slice(2);

// Sem argumentos, sobe o servidor. "dev" sobe recarregando a cada mudança no código.
if (command === undefined || command === 'dev') {
  const dev = command === 'dev';
  (process.env as Record<string, string>).NODE_ENV = dev ? 'development' : 'production';
  const { startServer } = await import('../lib/server.ts');
  const { consoleLogger } = await import('../lib/log.ts');
  await startServer({ root, dev }).catch((error) => {
    consoleLogger.error('encerrando por erro', { erro: error });
    process.exit(1);
  });
} else {
  const { runCommand } = await import('../lib/cli.ts');
  process.exitCode = await runCommand([command, ...args], process.stdout, process.stderr);
}
