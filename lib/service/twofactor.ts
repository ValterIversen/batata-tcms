import { hashToken, randomCode, randomToken, sameSecret } from '../auth.ts';
import { ForbiddenError, type User } from '../domain/index.ts';
import { translator } from '../i18n/index.ts';
import * as store from '../store/index.ts';
import { RuleError, type App } from './app.ts';
import { checkOwnPassword, loginWindow, takeAttempt } from './auth.ts';

const codeTtl = 10 * 60 * 1000;
const codeInterval = 30 * 1000;

// Um limite baixo, na mesma janela das tentativas, evita que alguém com a senha
// encha a caixa de entrada de outra pessoa.
const maxCodes = 5;

// canSendCodes diz se a instalação envia códigos. Sem SMTP, a segunda etapa não é
// pedida nem de quem a ligou: uma configuração que saiu do ar não pode trancar
// todo mundo do lado de fora.
export const canSendCodes = (app: App): boolean => app.mailer !== null;

export const needsCode = (app: App, user: User): boolean =>
  canSendCodes(app) && (user.twoFactor || Boolean(store.getOrganization(app.db)?.requireTwoFactor));

// sendLoginCode manda o código a quem acertou a senha. O token devolvido
// identifica o pedido e fica só no navegador dessa pessoa.
export const sendLoginCode = (app: App, user: User): Promise<string> => sendCode(app, user, 'login');

// sendTwoFactorCode começa a ligar a segunda etapa na própria conta. O código
// prova que os e-mails chegam antes de passarem a ser exigidos.
export const sendTwoFactorCode = (app: App, actor: User): Promise<string> => sendCode(app, actor, 'enable');

// resendCode manda outro código para um pedido que ainda vale. O token muda, e o
// código anterior deixa de servir.
export async function resendCode(app: App, token: string): Promise<string> {
  const { pending, user } = pendingCode(app, token);
  if (app.now().getTime() - pending.createdAt.getTime() < codeInterval) throw new RuleError('code_too_soon');
  return sendCode(app, user, pending.purpose);
}

async function sendCode(app: App, user: User, purpose: store.LoginCode['purpose']): Promise<string> {
  if (!app.mailer) throw new RuleError('code_not_sent');
  const now = app.now();
  if (store.countRecentLoginCodes(app.db, user.id, new Date(now.getTime() - loginWindow)) >= maxCodes) {
    throw new RuleError('too_many_codes');
  }
  const token = randomToken();
  const code = randomCode();
  store.createLoginCode(app.db, hashToken(token), {
    userId: user.id, purpose, codeHash: codeHash(token, code), createdAt: now,
  }, new Date(now.getTime() + codeTtl));
  // Ao contrário da recuperação de senha, a pessoa espera o envio: aqui não há
  // conta a esconder, e ela precisa saber quando o e-mail não sai.
  const t = translator(user.locale);
  try {
    await app.mailer.send(user.email, t('twofactor.mail_subject', code), t('twofactor.mail_body', user.name, code));
  } catch (error) {
    app.log?.warn('falha ao enviar o código de confirmação', { erro: error });
    // O que não saiu não conta no limite de envios.
    store.deleteLoginCode(app.db, hashToken(token));
    throw new RuleError('code_not_sent');
  }
  return token;
}

// codeHash amarra o código ao pedido: sem o token, que não fica no banco, o resumo
// não serve para descobrir os 6 números.
const codeHash = (token: string, code: string): string => hashToken(`${token}:${code}`);

// pendingCode devolve o pedido e a conta que espera por ele.
function pendingCode(app: App, token: string): { pending: store.LoginCode; user: User } {
  const pending = store.getLoginCode(app.db, hashToken(token), app.now());
  if (!pending) throw new RuleError('code_expired');
  const user = store.getUser(app.db, pending.userId);
  if (!user.active) throw new RuleError('account_inactive');
  return { pending, user };
}

// pendingLogin devolve a conta que acertou a senha e ainda precisa do código.
export function pendingLogin(app: App, token: string): User {
  const { pending, user } = pendingCode(app, token);
  if (pending.purpose !== 'login') throw new RuleError('code_expired');
  return user;
}

// confirmLogin confere o código e devolve a conta, que já pode entrar.
export const confirmLogin = (app: App, token: string, code: string, ip: string): User => confirmCode(app, token, 'login', code, ip);

// enableTwoFactor liga a segunda etapa na própria conta.
export function enableTwoFactor(app: App, actor: User, token: string, code: string, ip: string): void {
  // Outra conta é o pedido de quem usou este navegador antes.
  if (confirmCode(app, token, 'enable', code, ip).id !== actor.id) throw new RuleError('code_expired');
  store.setUserTwoFactor(app.db, actor.id, true, app.now());
}

// confirmCode confere o código de um pedido. Acertar encerra os pedidos da conta e
// zera as tentativas.
function confirmCode(app: App, token: string, purpose: store.LoginCode['purpose'], code: string, ip: string): User {
  const { pending, user } = pendingCode(app, token);
  if (pending.purpose !== purpose) throw new RuleError('code_expired');
  takeAttempt(app, user.email, ip);
  // Quem copia do e-mail pode trazer espaços junto.
  if (!sameSecret(codeHash(token, code.replace(/\s/g, '')), pending.codeHash)) throw new RuleError('wrong_code');
  store.deleteUserLoginCodes(app.db, user.id);
  store.clearLoginAttempts(app.db, user.email);
  return user;
}

// disableTwoFactor desliga a segunda etapa da própria conta. Pede a senha, para
// ninguém tirar a proteção em um computador que ficou aberto.
export async function disableTwoFactor(app: App, actor: User, password: string): Promise<void> {
  await checkOwnPassword(app, actor.id, password);
  store.setUserTwoFactor(app.db, actor.id, false, app.now());
}

// requireTwoFactor passa a exigir, ou deixa de exigir, a segunda etapa de todas as
// contas. Quem exige precisa já usar a própria: é a prova de que os e-mails chegam.
export function requireTwoFactor(app: App, actor: User, on: boolean): void {
  if (!actor.isRoot || (on && !(canSendCodes(app) && actor.twoFactor))) throw new ForbiddenError();
  store.setRequireTwoFactor(app.db, on, app.now());
}
