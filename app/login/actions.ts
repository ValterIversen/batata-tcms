'use server';

import type { User } from '@/lib/domain/index.ts';
import { authenticate, confirmLogin, resendCode, RuleError, sendLoginCode, type RuleCode } from '@/lib/service/index.ts';
import { action, type Done } from '@/lib/web/action.ts';
import { orCodeError } from '@/lib/web/codes.ts';
import { passwordPath } from '@/lib/web/page.ts';
import { clearCode, clientIp, endSession, readCode, saveCode, startSession } from '@/lib/web/session.ts';

const refusals: Partial<Record<RuleCode, string>> = {
  invalid_credentials: 'login.invalid', account_locked: 'login.locked', account_inactive: 'login.inactive',
};

// enter abre a sessão de quem passou por todas as etapas.
async function enter(user: User): Promise<Done> {
  await startSession(user);
  return { to: user.mustChangePassword ? passwordPath : '/' };
}

export const login = action(async ({ app, form, t }) => {
  let found;
  try {
    found = await authenticate(app, form.text('email'), form.raw('password'), await clientIp());
  } catch (error) {
    const message = error instanceof RuleError && refusals[error.code];
    if (!message) throw error;
    return { message: t(message) };
  }
  const { user, needsCode } = found;
  if (!needsCode) return enter(user);
  return orCodeError('/login', '/login', async () => {
    await saveCode(await sendLoginCode(app, user));
    return { to: '/login/code' };
  });
}, { open: true });

export const confirmLoginCode = action(({ app, form }) => orCodeError('/login/code', '/login', async () => {
  const user = confirmLogin(app, await readCode(), form.raw('code'), await clientIp());
  await clearCode();
  return enter(user);
}), { open: true });

export const resendLoginCode = action(({ app }) => orCodeError('/login/code', '/login', async () => {
  await saveCode(await resendCode(app, await readCode()));
  return { to: '/login/code', flash: 'twofactor.resent' };
}), { open: true });

export const logout = action(async () => {
  await endSession();
  return { to: '/login' };
}, { open: true });
