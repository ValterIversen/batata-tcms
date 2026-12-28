import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as service from '../../lib/service/index.ts';
import { getUser } from '../../lib/store/index.ts';
import { fails, newApp, newMember, validSetup, withRoot } from '../helpers.ts';

const password = validSetup().rootPassword;
const login = (app: service.App, email: string, secret: string) => service.authenticate(app, email, secret, '127.0.0.1');

test('a configuração inicial cria a organização e o Root, uma vez só', async () => {
  const { app } = newApp();
  assert.ok(service.needsSetup(app));
  const root = await service.setup(app, validSetup());
  assert.ok(root.isRoot);
  assert.ok(!root.mustChangePassword, 'o Root escolhe a própria senha');
  assert.ok(!service.needsSetup(app));
  await fails(() => service.setup(app, { ...validSetup(), rootEmail: 'outro@batata.test' }), 'already_setup');
});

test('a configuração inicial aponta todos os campos errados', async () => {
  const { app } = newApp();
  const input = { ...validSetup(), name: '  ', rootEmail: 'não-é-email', rootPassword: 'curta', colorPrimary: 'azul' };
  await fails(() => service.setup(app, input), {
    org_name: 'err.required', root_email: 'err.email', root_password: 'err.password_min', color_primary: 'err.color',
  });
});

test('entrar com a senha certa, errada e de conta que não existe', async () => {
  const { app, root } = await withRoot();
  assert.equal((await login(app, root.email, password)).user.id, root.id);
  // O e-mail não diferencia maiúsculas de minúsculas.
  await login(app, 'ROOT@BATATA.TEST', password);
  await fails(() => login(app, root.email, 'errada'), 'invalid_credentials');
  await fails(() => login(app, 'ninguem@batata.test', 'qualquer'), 'invalid_credentials');
});

test('cinco erros bloqueiam a conta, e acertar zera a conta', async () => {
  const { app, root } = await withRoot();
  for (let i = 0; i < 4; i++) await fails(() => login(app, root.email, 'errada'), 'invalid_credentials');
  await login(app, root.email, password);
  for (let i = 0; i < 5; i++) await fails(() => login(app, root.email, 'errada'), 'invalid_credentials');
  await fails(() => login(app, root.email, password), 'account_locked');
});

test('várias tentativas ao mesmo tempo não passam juntas pelo limite', async () => {
  const { app, root } = await withRoot();
  const results = await Promise.allSettled(Array.from({ length: 30 }, () => login(app, root.email, 'errada')));
  const codes = results.map((result) => (result as PromiseRejectedResult).reason.code);
  assert.equal(codes.filter((code) => code === 'invalid_credentials').length, 5);
  assert.equal(codes.filter((code) => code === 'account_locked').length, 25);
});

test('cadastrar alguém gera uma senha temporária', async () => {
  const { app, root } = await withRoot();
  const input = { name: 'Maria QA', email: 'maria@batata.test', locale: 'pt-BR' };
  const created = await service.createUser(app, root, input);
  assert.ok(created.user.mustChangePassword);
  await login(app, 'maria@batata.test', created.password);
  // Mesmo e-mail com outra caixa também é duplicado.
  await fails(() => service.createUser(app, root, { ...input, email: 'MARIA@batata.test' }), { email: 'err.email_taken' });
  await fails(() => service.createUser(app, created.user, { ...input, email: 'joao@batata.test' }), 'forbidden');
});

test('trocar a senha', async () => {
  const { app, root } = await withRoot();
  await fails(() => service.changePassword(app, root.id, 'errada', 'nova-senha-longa'), { current_password: 'err.wrong_password' });
  await fails(() => service.changePassword(app, root.id, password, 'curta'), { new_password: 'err.password_min' });
  await fails(() => service.changePassword(app, root.id, password, password), { new_password: 'err.password_same' });
  await service.changePassword(app, root.id, password, 'nova-senha-longa');
  await login(app, root.email, 'nova-senha-longa');
});

// O Root não tem quem redefina a senha dele pelas telas, então a linha de comando
// precisa devolver o acesso mesmo com a conta bloqueada por tentativas.
test('a linha de comando devolve o acesso ao Root bloqueado', async () => {
  const { app, root } = await withRoot();
  for (let i = 0; i < 5; i++) await fails(() => login(app, root.email, 'errada'), 'invalid_credentials');
  await fails(() => login(app, root.email, password), 'account_locked');
  const recovered = await service.recoverAccess(app, '  ROOT@batata.test ');
  assert.ok((await login(app, root.email, recovered.password)).user.mustChangePassword);
  await fails(() => login(app, root.email, password), 'invalid_credentials');
  await fails(() => service.recoverAccess(app, 'ninguem@batata.test'), 'not_found');
});

test('conta desativada não entra, e o Root não se desativa', async () => {
  const { app, root } = await withRoot();
  const { user, password: temporary } = await service.createUser(app, root, { name: 'Maria', email: 'maria@batata.test', locale: 'en' });
  service.setUserActive(app, root, user.id, false);
  await fails(() => login(app, user.email, temporary), 'account_inactive');
  await fails(() => service.setUserActive(app, root, root.id, false), 'forbidden');
  await fails(() => service.deleteUser(app, root, root.id), 'forbidden');
  service.deleteUser(app, root, user.id);
  await fails(() => getUser(app.db, user.id), 'not_found');
});

test('recuperar a senha por e-mail', async () => {
  const { app, root, clock } = await withRoot();
  clock.now = new Date();
  const sent: string[] = [];
  app.mailer = { send: async (to, _subject, body) => { sent.push(`${to}\n${body}`); } };
  assert.ok(!service.canRecoverByEmail(app), 'sem URL pública, não dá para montar o link');
  app.baseUrl = 'https://tcms.exemplo.com';

  const request = (): string => {
    service.requestPasswordReset(app, root.email);
    return /https:\/\/tcms\.exemplo\.com\/reset-password\?token=(\S+)/.exec(sent.pop() ?? '')![1];
  };
  // Conta inexistente: mesma resposta, nenhum envio.
  service.requestPasswordReset(app, 'ninguem@batata.test');
  assert.equal(sent.length, 0);

  const expired = request();
  clock.now = new Date(clock.now.getTime() + 2 * 60 * 60 * 1000);
  await fails(() => service.resetPasswordWithLink(app, expired, 'outra-senha-boa'), 'invalid_reset_link');
  const token = request();
  await fails(() => service.resetPasswordWithLink(app, token, 'curta'), { new_password: 'err.password_min' });
  await service.resetPasswordWithLink(app, token, 'outra-senha-boa');
  await login(app, root.email, 'outra-senha-boa');
  await fails(() => service.resetPasswordWithLink(app, token, 'mais-uma-senha'), 'invalid_reset_link');

  // No quarto pedido seguido, nada é enviado.
  for (let i = 0; i < 3; i++) request();
  service.requestPasswordReset(app, root.email);
  assert.equal(sent.length, 0);
});

test('tokens de API', async () => {
  const { app, root } = await withRoot();
  const maria = await newMember(app, root, 'Maria', 'maria@batata.test');
  const { token, value } = service.createApiToken(app, root, 'Pipeline do CI');
  assert.ok(value.length > 20 && value.startsWith(token.prefix));

  const user = service.authenticateToken(app, value);
  assert.equal(user.id, root.id);
  assert.equal(user.via, 'Pipeline do CI');
  assert.ok(service.listApiTokens(app, root)[0].lastUsedAt, 'o uso fica registrado');
  await fails(() => service.authenticateToken(app, `${value}x`), 'invalid_token');
  await fails(() => service.authenticateToken(app, ''), 'invalid_token');

  // Cada um só enxerga e revoga os próprios.
  await fails(() => service.revokeApiToken(app, maria, token.id), 'forbidden');
  assert.equal(service.listApiTokens(app, maria).length, 0);
  service.revokeApiToken(app, root, token.id);
  await fails(() => service.authenticateToken(app, value), 'invalid_token');

  const hers = service.createApiToken(app, maria, 'Pipeline').value;
  service.authenticateToken(app, hers);
  service.setUserActive(app, root, maria.id, false);
  await fails(() => service.authenticateToken(app, hers), 'invalid_token');
});
