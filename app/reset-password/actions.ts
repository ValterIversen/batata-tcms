'use server';

import { invalid } from '@/lib/domain/index.ts';
import { isRule, requestPasswordReset, resetPasswordWithLink } from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';

// requestReset responde sempre igual, para não revelar quais contas existem.
export const requestReset = action(({ app, form }) => {
  requestPasswordReset(app, form.text('email'));
  return { to: '/login', flash: 'recover.sent' };
}, { open: true });

export const resetPassword = action(async ({ app, form }) => {
  if (form.raw('new_password') !== form.raw('confirm_password')) throw invalid('confirm_password', 'err.password_mismatch');
  try {
    await resetPasswordWithLink(app, form.raw('token'), form.raw('new_password'));
  } catch (error) {
    if (isRule(error, 'invalid_reset_link')) return { to: '/forgot-password', error: 'recover.invalid' };
    throw error;
  }
  return { to: '/login', flash: 'recover.done' };
}, { open: true });
