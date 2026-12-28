import assert from 'node:assert/strict';
import { test } from 'node:test';

import { newMember } from '../helpers.ts';
import * as service from '../../lib/service/index.ts';
import { lastCode, newSite, rootPassword } from './site.ts';

const signIn = (email: string) => ({ email, password: rootPassword });

test('ligar a confirmação em duas etapas e entrar com o código', async () => {
  const { root, inbox, browser } = await newSite({ mail: true });
  await browser.login(root.email);
  const asked = await browser.submit('/account', '>Ligar<');
  asked.has(`Enviamos um código de 6 números para ${root.email}`, 'one-time-code');
  (await browser.submit('/account/two-factor', 'name="code"', { code: 'abc' })).has('Código errado');
  (await browser.submit('/account/two-factor', 'name="code"', { code: lastCode(inbox, root.email) }))
    .has('Confirmação em duas etapas ligada', 'Desligar');
  await browser.logout();

  // A senha certa para no código, sem abrir sessão nenhuma.
  const second = await browser.submit('/login', 'name="password"', signIn(root.email));
  assert.equal(second.path, '/login/code');
  second.has(`Enviamos um código de 6 números para ${root.email}`);
  for (const path of ['/', '/projects', '/account', '/users']) assert.equal((await browser.open(path)).path, '/login', path);
  (await browser.submit('/login/code', 'Enviar outro')).has('Espere 30 segundos');
  (await browser.submit('/login/code', 'name="code"', { code: 'abc' })).has('Código errado');
  assert.equal((await browser.submit('/login/code', 'name="code"', { code: lastCode(inbox, root.email) })).path, '/');

  // Com a sessão aberta, a tela do código leva para o início; sem pedido, para o login.
  assert.equal((await browser.open('/login/code')).path, '/');
  await browser.logout();
  const expired = await browser.open('/login/code');
  assert.equal(expired.path, '/login?expired=1');
  expired.has('O código venceu');

  await browser.submit('/login', 'name="password"', signIn(root.email));
  await browser.submit('/login/code', 'name="code"', { code: lastCode(inbox, root.email) });
  (await browser.submit('/account/two-factor', 'Desligar', { current_password: 'errada' })).has('Senha atual incorreta');
  (await browser.submit('/account/two-factor', 'Desligar', { current_password: rootPassword }))
    .has('Confirmação em duas etapas desligada', 'Ligar');
});

test('a organização exige a confirmação de todos', async () => {
  const { app, root, inbox, browser } = await newSite({ mail: true });
  await browser.login(root.email);
  (await browser.open('/organization')).has('ligue primeiro na sua conta');
  assert.equal(await browser.call('organization#requireTwoFactor', [], { require: 1 }), 403);
  await browser.submit('/account', '>Ligar<');
  await browser.submit('/account/two-factor', 'name="code"', { code: lastCode(inbox, root.email) });
  (await browser.submit('/organization', 'name="require"')).has('agora é exigida de todos', 'Deixar de exigir');
  (await browser.open('/account')).has('A organização exige de todos').lacks('href="/account/two-factor"');

  // Quem recebeu senha temporária passa pelo código e só então troca a senha.
  const maria = await newMember(app, root, 'Maria', 'maria@batata.test');
  const temporary = await service.resetPassword(app, root, maria.id);
  await browser.logout();
  await browser.submit('/login', 'name="password"', { email: maria.email, password: temporary });
  const changing = await browser.submit('/login/code', 'name="code"', { code: lastCode(inbox, maria.email) });
  assert.equal(changing.path, '/account/password');
  changing.has('Sua senha é temporária');
  assert.equal((await browser.open('/projects')).path, '/account/password', 'nada abre antes da troca');
  await browser.submit(changing, 'name="new_password"', {
    current_password: temporary, new_password: rootPassword, confirm_password: rootPassword,
  });
  assert.equal((await browser.open('/account')).path, '/account');
  assert.equal(await browser.call('organization#requireTwoFactor', [], { require: 0 }), 403, 'só o Root decide');
});

// Sem envio de e-mails, as telas não oferecem o que não vai funcionar.
test('sem e-mail, a confirmação não aparece', async () => {
  const { root, browser } = await newSite();
  await browser.login(root.email);
  (await browser.open('/account')).lacks('Confirmação em duas etapas');
  (await browser.open('/organization')).has('BATATA_SMTP_HOST').lacks('name="require"');
  await browser.call('account#startTwoFactor', []);
  (await browser.open('/account')).has('Não conseguimos enviar');
});

test('trocar o e-mail confirma o endereço novo', async () => {
  const { root, inbox, browser } = await newSite({ mail: true });
  await browser.login(root.email);
  const save = (email: string, password: string) => browser.submit('/account', 'name="email"', { email, current_password: password });
  (await save('novo@batata.test', '')).has('Senha atual incorreta');
  (await save(root.email, '')).has('Dados atualizados');
  (await save('novo@batata.test', rootPassword)).has('Dados atualizados', 'value="novo@batata.test"');

  await browser.submit('/account', '>Ligar<');
  await browser.submit('/account/two-factor', 'name="code"', { code: lastCode(inbox, 'novo@batata.test') });
  (await save('outro@batata.test', rootPassword)).has('Digite o código enviado ao endereço novo', 'outro@batata.test');
  (await browser.submit('/account/two-factor', 'name="code"', { code: lastCode(inbox, 'outro@batata.test') }))
    .has('Confirmação em duas etapas ligada');
  // Pela tela de Usuários não há como pular a senha.
  assert.equal((await browser.open(`/users/${root.id}/edit`)).path, '/account');
});

test('esqueci minha senha', async () => {
  const { app, root, inbox, browser } = await newSite({ mail: true });
  app.baseUrl = 'https://tcms.exemplo.test';
  await browser.submit('/forgot-password', 'name="email"', { email: root.email });
  for (let tries = 0; tries < 50 && inbox.length === 0; tries++) await new Promise((resolve) => setTimeout(resolve, 20));
  const link = /https:\/\/tcms\.exemplo\.test(\/reset-password\S+)/.exec(inbox[0].body)![1];
  const next = 'senha-nova-de-novo';
  assert.match((await browser.open(link)).html, /name="referrer" content="no-referrer"/, 'o link não vaza para outros sites');
  (await browser.submit(link, 'name="new_password"', { new_password: next, confirm_password: next })).has('Entrar');
  await browser.login(root.email, next);
  (await browser.submit('/forgot-password', 'name="email"', { email: 'ninguem@batata.test' })).lacks('não existe');
});
