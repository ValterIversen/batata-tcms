import assert from 'node:assert/strict';
import { test } from 'node:test';

import type { User } from '../../lib/domain/index.ts';
import * as service from '../../lib/service/index.ts';
import { getUser } from '../../lib/store/index.ts';
import { fails, newMember, validSetup, withRoot } from '../helpers.ts';

const password = validSetup().rootPassword;

// wrong devolve um código parecido com o certo, mas errado.
const wrong = (code: string): string => (code[0] === '1' ? '2' : '1') + code.slice(1);

// withCodes prepara uma instalação que envia e-mails, com a segunda etapa do Root já
// ligada, e um relógio que o teste adianta.
async function withCodes() {
  const { app, root, clock } = await withRoot();
  clock.now = new Date(Date.UTC(2026, 0, 1, 12));
  const mail = { down: false, sent: [] as string[] };
  app.mailer = {
    send: async (to, subject, body) => {
      if (mail.down) throw new Error('servidor fora do ar');
      mail.sent.push(`${to}\n${subject}\n${body}`);
    },
  };
  // code tira o código do último e-mail, conferindo para quem ele foi.
  const code = (to: string): string => {
    const last = mail.sent.at(-1) ?? '';
    const found = /^\d{6}$/m.exec(last)?.[0] ?? '';
    assert.ok(found && last.startsWith(`${to}\n${found} `), `e-mail inesperado para ${to}: ${last}`);
    return found;
  };
  const enable = async (user: User): Promise<User> => {
    service.enableTwoFactor(app, user, await service.sendTwoFactorCode(app, user), code(user.email), '');
    const updated = getUser(app.db, user.id);
    assert.ok(updated.twoFactor);
    return updated;
  };
  const wait = (seconds: number) => { clock.now = new Date(clock.now!.getTime() + seconds * 1000); };
  const authenticate = (user: User, secret: string) => service.authenticate(app, user.email, secret, '');
  // enter acerta a senha do Root e devolve o pedido de código.
  const enter = async (): Promise<string> => {
    const { user, needsCode } = await authenticate(root, password);
    assert.ok(needsCode, 'a senha sozinha não deveria bastar');
    return service.sendLoginCode(app, user);
  };
  return { app, mail, code, enable, wait, authenticate, enter, root: await enable(root) };
}

test('entrar com o código', async () => {
  const { app, root, code, enter } = await withCodes();
  const token = await enter();
  const right = code(root.email);
  assert.equal(service.pendingLogin(app, token).id, root.id);
  await fails(() => service.confirmLogin(app, token, wrong(right), ''), 'wrong_code');
  // Quem copia do e-mail pode trazer espaços.
  assert.equal(service.confirmLogin(app, token, ` ${right.slice(0, 3)} ${right.slice(3)}\n`, '').id, root.id);
  await fails(() => service.confirmLogin(app, token, right, ''), 'code_expired');
  await fails(() => service.confirmLogin(app, '', right, ''), 'code_expired');
});

test('o código vence e pode ser reenviado', async () => {
  const { app, root, code, enter, wait } = await withCodes();
  const first = await enter();
  const old = code(root.email);
  await fails(() => service.resendCode(app, first), 'code_too_soon');
  wait(31);
  const second = await service.resendCode(app, first);
  const fresh = code(root.email);
  if (old !== fresh) await fails(() => service.confirmLogin(app, second, old, ''), 'wrong_code');
  wait(600);
  await fails(() => service.confirmLogin(app, second, fresh, ''), 'code_expired');
  await fails(() => service.resendCode(app, second), 'code_expired');
});

test('limite de códigos enviados', async () => {
  const { app, root, mail, enter, wait } = await withCodes();
  // O que não saiu não conta no limite.
  mail.down = true;
  for (let i = 0; i < 6; i++) await fails(() => service.sendLoginCode(app, root), 'code_not_sent');
  mail.down = false;
  for (let i = 0; i < 5; i++) await enter();
  await fails(() => service.sendLoginCode(app, root), 'too_many_codes');
  wait(16 * 60);
  await enter();
});

// A senha certa não zera os erros: quem a descobriu teria tentativas sem fim para
// adivinhar o código.
test('a senha e o código dividem as tentativas', async () => {
  const { app, root, code, enter, wait, authenticate } = await withCodes();
  for (let i = 0; i < 2; i++) await fails(() => authenticate(root, 'errada'), 'invalid_credentials');
  const token = await enter();
  const right = code(root.email);
  for (let i = 0; i < 3; i++) await fails(() => service.confirmLogin(app, token, wrong(right), ''), 'wrong_code');
  await fails(() => service.confirmLogin(app, token, right, ''), 'account_locked');
  await fails(() => authenticate(root, password), 'account_locked');
  wait(16 * 60);
  service.confirmLogin(app, await enter(), code(root.email), '');
});

test('cada código só serve para o que foi pedido', async () => {
  const { app, root, code } = await withCodes();
  const maria = await newMember(app, root, 'Maria', 'maria@batata.test');
  const enabling = await service.sendTwoFactorCode(app, maria);
  const right = code(maria.email);
  await fails(() => service.pendingLogin(app, enabling), 'code_expired');
  await fails(() => service.confirmLogin(app, enabling, right, ''), 'code_expired');
  await fails(() => service.enableTwoFactor(app, root, enabling, right, ''), 'code_expired');
  assert.ok(!getUser(app.db, maria.id).twoFactor);
  const entering = await service.sendLoginCode(app, maria);
  await fails(() => service.enableTwoFactor(app, maria, entering, code(maria.email), ''), 'code_expired');
});

test('exigir a segunda etapa de todos', async () => {
  const { app, root, mail, code, enable, authenticate } = await withCodes();
  const { user: maria, password: temporary } = await service.createUser(app, root, { name: 'Maria', email: 'maria@batata.test', locale: 'en' });
  assert.ok(!(await authenticate(maria, temporary)).needsCode);
  const withOwn = await enable(maria);
  await fails(() => service.requireTwoFactor(app, withOwn, true), 'forbidden');
  await service.disableTwoFactor(app, maria, temporary);
  await fails(() => service.requireTwoFactor(app, { ...root, twoFactor: false }, true), 'forbidden');
  service.requireTwoFactor(app, root, true);

  const { user, needsCode } = await authenticate(maria, temporary);
  assert.ok(needsCode);
  const token = await service.sendLoginCode(app, user);
  assert.match(mail.sent.at(-1)!, /is your Batata TCMS code/, 'no idioma de quem recebe');
  service.confirmLogin(app, token, code(maria.email), '');

  // Sem envio de e-mails, ninguém fica trancado do lado de fora.
  const { mailer } = app;
  app.mailer = null;
  assert.ok(!(await authenticate(root, password)).needsCode);
  await fails(() => service.requireTwoFactor(app, root, true), 'forbidden');
  service.requireTwoFactor(app, root, false);
  app.mailer = mailer;
  assert.ok(!(await authenticate(maria, temporary)).needsCode);
});

test('desligar a segunda etapa pede a senha', async () => {
  const { app, root, authenticate } = await withCodes();
  await fails(() => service.disableTwoFactor(app, root, 'errada'), { current_password: 'err.wrong_password' });
  await service.disableTwoFactor(app, root, password);
  assert.ok(!(await authenticate(root, password)).needsCode);
});

test('trocar a senha ou desativar a conta encerra quem parou no código', async () => {
  const { app, root, code, enable } = await withCodes();
  const maria = await enable(await newMember(app, root, 'Maria', 'maria@batata.test'));
  let token = await service.sendLoginCode(app, maria);
  const right = code(maria.email);
  await service.resetPassword(app, root, maria.id);
  await fails(() => service.confirmLogin(app, token, right, ''), 'code_expired');
  token = await service.sendLoginCode(app, maria);
  service.setUserActive(app, root, maria.id, false);
  await fails(() => service.confirmLogin(app, token, code(maria.email), ''), 'code_expired');
});

// O e-mail recebe o link da senha e o código: trocá-lo é trocar a chave da conta.
test('trocar o próprio e-mail pede a senha e desliga a segunda etapa', async () => {
  const { app, root, enable } = await withCodes();
  const input = { name: 'Raiz', email: 'novo@batata.test', locale: 'pt-BR', theme: 'dark' };
  await fails(() => service.updateUser(app, root, root.id, input), { current_password: 'err.wrong_password' });
  assert.ok((await service.updateUser(app, root, root.id, { ...input, email: root.email.toUpperCase() })).twoFactor);
  assert.ok(!(await service.updateUser(app, root, root.id, { ...input, password })).twoFactor);
  const stored = getUser(app.db, root.id);
  assert.ok(!stored.twoFactor && stored.email === 'novo@batata.test');

  // Quem cuida das contas corrige o e-mail dos outros sem a senha deles, e a proteção
  // continua.
  const maria = await enable(await newMember(app, root, 'Maria', 'maria@batata.test'));
  const fixed = await service.updateUser(app, root, maria.id, { name: 'Maria', email: 'maria.nova@batata.test', locale: '', theme: '' });
  assert.ok(fixed.twoFactor && fixed.email === 'maria.nova@batata.test');
});
