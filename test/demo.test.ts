import assert from 'node:assert/strict';
import { test } from 'node:test';

import { people } from '../demo/content.ts';
import { createDemo, password } from '../demo/index.ts';
import { countCovered } from '../lib/domain/index.ts';
import { FileStorage } from '../lib/files.ts';
import * as service from '../lib/service/index.ts';
import { newApp, tempDir } from './helpers.ts';

// A demonstração usa quase todos os serviços: se um deles muda, ela quebra aqui, e não na
// mão de quem rodou o "npm run demo".
test('a demonstração sai completa', async () => {
  const { app } = newApp();
  app.files = new FileStorage(tempDir());
  await createDemo(app);

  for (const { name, email } of people) {
    const { user } = await service.authenticate(app, email, password, '127.0.0.1');
    assert.equal(service.listProjects(app, user).length, 2, `${name} vê os dois projetos`);
  }

  const { user: root } = await service.authenticate(app, people[0].email, password, '127.0.0.1');
  const { project } = service.listProjects(app, root).find((item) => item.project.key === 'LOJA')!;
  const { rules, unknown } = service.ruleCoverage(app, root, project.id);
  const covered = countCovered(rules);
  assert.ok(covered > 0 && covered < rules.length, `${covered} de ${rules.length}: a demonstração tem regras com e sem caso`);
  assert.deepEqual(unknown, []);
});
