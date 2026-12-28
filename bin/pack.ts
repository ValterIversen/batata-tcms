import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';

// Monta em dist/ o pacote pronto para outra máquina: o build do Next com só o que ele usa,
// o código do servidor e as bibliotecas dele. Quem recebe só precisa do Node.
const root = path.dirname(import.meta.dirname);
const dist = path.join(root, 'dist');
const target = path.join(dist, 'batata');
const { dependencies, scripts: _scripts, devDependencies: _dev, ...manifest } = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));

process.chdir(root);
fs.rmSync(dist, { recursive: true, force: true });
execFileSync(process.execPath, ['node_modules/next/dist/bin/next', 'build'], { stdio: 'inherit', env: { ...process.env, BATATA_DIST: '1' } });

// Só estas duas pastas: o Next também copia o .env de quem fez o build, com as senhas
// dele. Por isso a cópia do Next some logo depois.
for (const item of ['.next', 'node_modules']) copy(`.next/standalone/${item}`, item);
fs.rmSync(path.join(root, '.next/standalone'), { recursive: true });
for (const item of ['.next/static', 'public', 'lib', 'bin/batata.ts', 'LICENSE', 'README.md']) copy(item);
// Os scripts do npm são de quem desenvolve.
fs.writeFileSync(path.join(target, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);

const require = createRequire(import.meta.url);
const copied = new Set<string>();
for (const name of Object.keys(dependencies)) if (!['next', 'react', 'react-dom'].includes(name)) copyPackage(name, root);

const archive = 'batata-tcms.tar.gz';
execFileSync('tar', ['-czf', path.join(dist, archive), '-C', dist, 'batata']);
const sum = createHash('sha256').update(fs.readFileSync(path.join(dist, archive))).digest('hex');
fs.writeFileSync(path.join(dist, 'checksums.txt'), `${sum}  ${archive}\n`);
console.log(`dist/${archive}: ${(fs.statSync(path.join(dist, archive)).size / 1024 / 1024).toFixed(1)} MB`);

function copy(source: string, to = source): void {
  fs.cpSync(path.join(root, source), path.join(target, to), { recursive: true, force: true });
}

// copyPackage leva uma biblioteca e as que ela usa. O que as telas usam já vai dentro do
// build, mas o servidor e os comandos rodam direto do código.
function copyPackage(name: string, from: string): void {
  const dir = (require.resolve.paths(name) ?? [])
    .concat(path.join(from, 'node_modules')).toReversed()
    .map((folder) => path.join(folder, name)).find((folder) => fs.existsSync(path.join(folder, 'package.json')));
  if (!dir) throw new Error(`não achei a biblioteca ${name}`);
  if (copied.has(dir)) return;
  copied.add(dir);
  copy(path.relative(root, dir));
  const { dependencies: own = {} } = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8'));
  for (const dependency of Object.keys(own)) copyPackage(dependency, dir);
}
