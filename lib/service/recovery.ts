import { hashToken, randomToken } from '../auth.ts';
import { invalid, validPassword } from '../domain/index.ts';
import { translator } from '../i18n/index.ts';
import * as store from '../store/index.ts';
import { link, RuleError, type App } from './app.ts';
import { loginWindow, savePassword } from './auth.ts';

const resetLinkTtl = 60 * 60 * 1000;

// Um limite baixo evita que alguém encha a caixa de entrada de outra pessoa.
const maxResetRequests = 3;

// canRecoverByEmail diz se a instalação envia links de recuperação. Além do SMTP,
// precisa da URL pública: montar o link pelo cabeçalho da requisição deixaria um
// atacante apontá-lo para outro endereço.
export const canRecoverByEmail = (app: App): boolean => app.mailer !== null && app.baseUrl !== '';

// requestPasswordReset envia o link de recuperação. Não diz se a conta existe:
// quem chama responde sempre a mesma coisa.
export function requestPasswordReset(app: App, email: string): void {
  if (!canRecoverByEmail(app)) return;
  const user = store.getUserWithHash(app.db, email.trim())?.user;
  if (!user?.active) return;
  const now = app.now();
  if (store.countRecentPasswordResets(app.db, user.id, new Date(now.getTime() - loginWindow)) >= maxResetRequests) return;

  const token = randomToken();
  store.createPasswordReset(app.db, hashToken(token), user.id, new Date(now.getTime() + resetLinkTtl), now);
  // Em segundo plano: além de não fazer ninguém esperar pelo SMTP, a resposta leva
  // o mesmo tempo quando a conta não existe.
  const t = translator(user.locale);
  const body = t('recover.mail_body', user.name, link(app, `/reset-password?token=${token}`));
  app.mailer!.send(user.email, t('recover.mail_subject'), body)
    .catch((error) => app.log?.warn('falha ao enviar o e-mail de recuperação', { erro: error }));
}

// resetPasswordWithLink grava a senha nova, encerra as sessões abertas e invalida
// todos os links da conta.
export async function resetPasswordWithLink(app: App, token: string, next: string): Promise<void> {
  const user = store.passwordResetUser(app.db, hashToken(token), app.now());
  if (!user?.active) throw new RuleError('invalid_reset_link');
  if (!validPassword(next)) throw invalid('new_password', 'err.password_min');
  // O link vale uma vez só, mesmo com dois envios ao mesmo tempo.
  store.deleteUserPasswordResets(app.db, user.id);
  await savePassword(app, user.id, next, false);
  store.clearLoginAttempts(app.db, user.email);
}
