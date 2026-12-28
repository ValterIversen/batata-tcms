import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import path from 'node:path';
import { Writable } from 'node:stream';
import { beforeEach, test } from 'node:test';

import { runCommand } from '../lib/cli.ts';
import { authenticate } from '../lib/service/index.ts';
import { setUserTwoFactor } from '../lib/store/index.ts';
import { tempDir, withRoot } from './helpers.ts';

function sink() {
  const chunks: Buffer[] = [];
  return { stream: new Writable({ write: (chunk, _encoding, done) => done(void chunks.push(Buffer.from(chunk))) }), read: () => Buffer.concat(chunks) };
}

async function execute(...args: string[]): Promise<{ code: number; out: string; raw: Buffer; err: string }> {
  const [out, err] = [sink(), sink()];
  const code = await runCommand(args, out.stream, err.stream);
  return { code, out: out.read().toString(), raw: out.read(), err: err.read().toString() };
}

// install prepara uma instalação em disco. A conexão fica aberta de propósito: os comandos
// rodam com o servidor no ar.
async function install() {
  const dir = tempDir();
  process.env.BATATA_DATA_DIR = dir;
  return { dir, ...(await withRoot(path.join(dir, 'batata.db'))) };
}

beforeEach(() => {
  for (const name of Object.keys(process.env)) if (name.startsWith('BATATA_')) delete process.env[name];
});

test('um BATATA_DATA_DIR errado não vira um banco vazio', async () => {
  const dir = tempDir();
  process.env.BATATA_DATA_DIR = dir;
  for (const args of [['reset-password', 'alguem@batata.test'], ['backup', path.join(dir, 'x.tar.gz')]]) {
    const { code, err } = await execute(...args);
    assert.equal(code, 1);
    assert.match(err, /BATATA_DATA_DIR/);
  }
  assert.deepEqual(fs.readdirSync(dir), []);
});

test('redefinir a senha pelo servidor', async () => {
  const { app } = await install();
  const list = await execute('reset-password');
  assert.equal(list.code, 0, list.err);
  assert.match(list.out, /root@batata\.test +Raiz +Root/);

  const { code, out, err } = await execute('reset-password', 'root@batata.test');
  assert.equal(code, 0, err);
  const password = /Senha temporária: (\S+)/.exec(out)![1];
  await authenticate(app, 'root@batata.test', password, '127.0.0.1');

  const unknown = await execute('reset-password', 'ninguem@batata.test');
  assert.equal(unknown.code, 1);
  assert.match(unknown.err, /nenhuma conta com o e-mail/);
});

// Quem recupera o acesso pelo servidor precisa saber que falta a segunda etapa.
test('redefinir a senha avisa da segunda etapa', async () => {
  const { app, root } = await install();
  setUserTwoFactor(app.db, root.id, true, new Date());
  assert.doesNotMatch((await execute('reset-password', root.email)).out, /código/, 'sem SMTP, só a senha é pedida');
  process.env.BATATA_SMTP_HOST = 'smtp.batata.test';
  assert.match((await execute('reset-password', root.email)).out, /código enviado por e-mail/);
});

test('comandos desconhecidos mostram a ajuda', async () => {
  for (const args of [['apagar-tudo'], ['test-email'], ['backup']]) {
    const { code, err } = await execute(...args);
    assert.equal(code, 2, args[0]);
    assert.match(err, /Uso:/);
  }
  assert.match((await execute('--help')).out, /Uso:/);
  assert.match((await execute('version')).out, /^\d+\.\d+\.\d+/);
});

// O backup precisa abrir como uma instalação nova: banco e anexos no lugar.
test('o backup restaura a instalação', async () => {
  const { dir } = await install();
  fs.mkdirSync(path.join(dir, 'attachments/ab'), { recursive: true });
  fs.writeFileSync(path.join(dir, 'attachments/ab/print.png'), 'imagem');

  const target = path.join(tempDir(), 'backup.tar.gz');
  const made = await execute('backup', target);
  assert.equal(made.code, 0, made.err);
  assert.equal(fs.statSync(target).mode & 0o777, 0o600, 'só o dono lê');
  assert.equal((await execute('backup', target)).code, 1, 'um backup existente não é sobrescrito');
  const piped = await execute('backup', '-');
  assert.deepEqual([piped.code, piped.raw.subarray(0, 2).toString('hex')], [0, '1f8b'], 'com "-", a saída é só o arquivo');
  assert.deepEqual(fs.readdirSync(dir).filter((name) => name.startsWith('backup-')), [], 'sobraram arquivos temporários');

  const restored = tempDir();
  execFileSync('tar', ['-xzf', target, '-C', restored]);
  assert.equal(fs.readFileSync(path.join(restored, 'attachments/ab/print.png'), 'utf8'), 'imagem');
  process.env.BATATA_DATA_DIR = restored;
  assert.match((await execute('reset-password')).out, /root@batata\.test/);
});

test('o teste de e-mail explica o que falta', async () => {
  const off = await execute('test-email', 'eu@batata.test');
  assert.equal(off.code, 1);
  assert.match(off.err, /BATATA_SMTP_HOST/);

  // Uma porta que acabou de fechar: o erro da conexão precisa aparecer.
  const probe = net.createServer().listen(0, '127.0.0.1');
  await new Promise((resolve) => probe.once('listening', resolve));
  const { port } = probe.address() as net.AddressInfo;
  await new Promise((resolve) => probe.close(resolve));
  process.env.BATATA_SMTP_HOST = `127.0.0.1:${port}`;
  process.env.BATATA_SMTP_FROM = 'tcms@batata.test';
  const down = await execute('test-email', 'eu@batata.test');
  assert.equal(down.code, 1);
  assert.match(down.err, /conectar ao SMTP/);
});
