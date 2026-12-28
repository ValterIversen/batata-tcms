'use server';

import * as service from '@/lib/service/index.ts';
import { invalid } from '@/lib/domain/index.ts';
import { action } from '@/lib/web/action.ts';
import { askTwoFactorCode, orCodeError } from '@/lib/web/codes.ts';
import { putSecret } from '@/lib/web/oneshot.ts';
import { clearCode, clientIp, readCode, saveCode, startSession } from '@/lib/web/session.ts';

export const saveAccount = action(async ({ app, user, form }) => {
  const saved = await service.updateUser(app, user, user.id, {
    name: form.text('name'), email: form.text('email'), locale: form.text('locale'), theme: form.text('theme'),
    password: form.raw('current_password'),
  });
  // O e-mail mudou e a segunda etapa foi desligada: já começa a ligá-la de novo, com um
  // código para o endereço novo.
  if (user.twoFactor && !saved.twoFactor && service.canSendCodes(app)) return askTwoFactorCode(app, saved, 'twofactor.new_email');
  return { to: '/account', flash: 'account.updated' };
});

export const changeOwnPassword = action(async ({ app, user, form }) => {
  if (form.raw('new_password') !== form.raw('confirm_password')) throw invalid('confirm_password', 'err.password_mismatch');
  await service.changePassword(app, user.id, form.raw('current_password'), form.raw('new_password'));
  // As outras sessões da conta acabaram; esta recomeça.
  await startSession(user);
  return { to: '/account', flash: user.mustChangePassword ? 'password.changed' : 'password.changed_everywhere' };
}, { temporary: true });

export const startTwoFactor = action(({ app, user }) => askTwoFactorCode(app, user));

export const resendTwoFactorCode = action(({ app }) => orCodeError('/account/two-factor', '/account', async () => {
  await saveCode(await service.resendCode(app, await readCode()));
  return { to: '/account/two-factor', flash: 'twofactor.resent' };
}));

export const enableTwoFactor = action(({ app, user, form }) => orCodeError('/account/two-factor', '/account', async () => {
  service.enableTwoFactor(app, user, await readCode(), form.raw('code'), await clientIp());
  await clearCode();
  return { to: '/account', flash: 'twofactor.enabled' };
}));

export const disableTwoFactor = action(async ({ app, user, form }) => {
  await service.disableTwoFactor(app, user, form.raw('current_password'));
  return { to: '/account', flash: 'twofactor.disabled' };
});

export const createToken = action(({ app, user, form }) => {
  const { token, value } = service.createApiToken(app, user, form.text('name'));
  return { to: `/account/tokens?tp=${putSecret(token.name, value)}` };
});

export const revokeToken = action(({ app, user }, tokenId: number) => {
  service.revokeApiToken(app, user, tokenId);
  return { to: '/account/tokens', flash: 'tokens.revoked' };
});
