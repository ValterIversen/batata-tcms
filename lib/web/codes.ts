import { RuleError, sendTwoFactorCode, type App, type RuleCode } from '../service/index.ts';
import type { User } from '../domain/index.ts';
import type { Done } from './action.ts';
import { saveCode } from './session.ts';

const messages: Partial<Record<RuleCode, string>> = {
  wrong_code: 'twofactor.wrong',
  code_too_soon: 'twofactor.too_soon',
  too_many_codes: 'twofactor.too_many',
  code_not_sent: 'twofactor.not_sent',
  account_locked: 'login.locked',
  account_inactive: 'login.inactive',
  code_expired: 'twofactor.expired',
};

// orCodeError diz por que o código não passou, ou não foi enviado. restart é por onde
// recomeçar quando o pedido já não vale.
export async function orCodeError(to: string, restart: string, run: () => Promise<Done>): Promise<Done> {
  try {
    return await run();
  } catch (error) {
    const message = error instanceof RuleError && messages[error.code];
    if (!message) throw error;
    const over = error.code === 'account_inactive' || error.code === 'code_expired';
    return { to: over ? restart : to, error: message };
  }
}

// askTwoFactorCode envia o código que liga a segunda etapa. O aviso, opcional, explica
// por que a pessoa chegou à tela.
export const askTwoFactorCode = (app: App, user: User, flash?: string): Promise<Done> => orCodeError('/account', '/account', async () => {
  await saveCode(await sendTwoFactorCode(app, user));
  return { to: '/account/two-factor', flash };
});
