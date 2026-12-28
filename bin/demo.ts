import fs from 'node:fs';

import { createDemo, password } from '../demo/index.ts';
import { people } from '../demo/content.ts';
import { loadConfig } from '../lib/config.ts';
import { createRuntime } from '../lib/runtime.ts';

// Cria uma instalação de demonstração em data-demo/ e sobe o servidor nela. Serve para
// conhecer o sistema e para as imagens do README. Tudo ali é inventado.
process.env.BATATA_DATA_DIR ??= 'data-demo';
const config = loadConfig();

if (fs.existsSync(config.databasePath)) {
  console.log(`Já existe um banco em ${config.dataDir}. Para criar a demonstração de novo, apague a pasta.`);
} else {
  const { app } = createRuntime(config);
  await createDemo(app);
  app.db.close();
}
console.log(`Entre com ${people[0].email} (Root) ou ${people[1].email}, senha ${password}.`);

await import('./batata.ts');
