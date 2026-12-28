import { hashPassword, temporaryPassword, verifyPassword } from '../auth.ts';
import { invalid, NotFoundError, validPassword, type User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requireRoot, RuleError, type App } from './app.ts';
import { needsCode } from './twofactor.ts';

// Limite de força bruta: 5 falhas em 15 minutos bloqueiam novas tentativas. Vale
// para a senha e o código juntos.
const maxLoginAttempts = 5;
export const loginWindow = 15 * 60 * 1000;

// decoyHash é conferido quando o e-mail não tem conta: sem isso, a resposta mais
// rápida revelaria quais contas existem.
let decoyHash: Promise<string> | undefined;

// authenticate confere a senha, com o limite de tentativas. Quando a conta usa a
// confirmação em duas etapas, devolve needsCode: ela só entra depois de
// confirmLogin.
export async function authenticate(
  app: App, email: string, password: string, ip: string,
): Promise<{ user: User; needsCode: boolean }> {
  email = email.trim();
  // A tentativa conta também quando a conta não existe, para o limite valer na
  // varredura de e-mails.
  const attempt = takeAttempt(app, email, ip);
  const account = store.getUserWithHash(app.db, email);
  const matches = await verifyPassword(password, account?.hash ?? (await (decoyHash ??= hashPassword('conta que não existe'))));
  if (!account || !matches) throw new RuleError('invalid_credentials');
  // Senha certa não gasta tentativa.
  store.deleteLoginAttempt(app.db, attempt);
  if (!account.user.active) throw new RuleError('account_inactive');
  // Os erros anteriores continuam contando até o código: zerar aqui daria a quem
  // tem a senha tentativas sem fim.
  if (needsCode(app, account.user)) return { user: account.user, needsCode: true };
  store.clearLoginAttempts(app.db, email);
  return { user: account.user, needsCode: false };
}

// takeAttempt conta mais uma tentativa de entrar, ou recusa quem já passou do
// limite.
export function takeAttempt(app: App, email: string, ip: string): number {
  const now = app.now();
  const id = store.takeLoginAttempt(app.db, email, ip, now, new Date(now.getTime() - loginWindow), maxLoginAttempts);
  if (id === null) throw new RuleError('account_locked');
  return id;
}

// checkOwnPassword confere a senha atual de quem já entrou, antes de uma mudança
// que abriria a conta para outra pessoa.
export async function checkOwnPassword(app: App, userId: number, password: string): Promise<void> {
  if (!(await verifyPassword(password, store.getUserHash(app.db, userId)))) {
    throw invalid('current_password', 'err.wrong_password');
  }
}

// changePassword troca a senha do próprio usuário, exigindo a senha atual, e
// encerra as sessões da conta: quem troca por desconfiar de alguém espera que ela
// saia.
export async function changePassword(app: App, userId: number, current: string, next: string): Promise<void> {
  await checkOwnPassword(app, userId, current);
  if (!validPassword(next)) throw invalid('new_password', 'err.password_min');
  if (current === next) throw invalid('new_password', 'err.password_same');
  await savePassword(app, userId, next, false);
}

// savePassword grava a senha e derruba as sessões abertas da conta.
export async function savePassword(app: App, userId: number, password: string, mustChange: boolean): Promise<void> {
  const hash = await hashPassword(password);
  app.db.tx(() => {
    store.updateUserPassword(app.db, userId, hash, mustChange, app.now());
    store.deleteUserSessions(app.db, userId);
  });
}

// resetPassword gera uma nova senha temporária. Só o Root usa, quando alguém
// esquece a senha e não há SMTP configurado.
export async function resetPassword(app: App, actor: User, userId: number): Promise<string> {
  requireRoot(actor);
  return issueTemporaryPassword(app, store.getUser(app.db, userId).id);
}

// recoverAccess redefine a senha a partir do e-mail, sem exigir um ator. Só a
// linha de comando usa: quem chega até ela já tem acesso ao arquivo do banco, e é
// a única saída quando o próprio Root esquece a senha.
export async function recoverAccess(app: App, email: string): Promise<{ user: User; password: string }> {
  const account = store.getUserWithHash(app.db, email.trim());
  if (!account) throw new NotFoundError();
  const password = await issueTemporaryPassword(app, account.user.id);
  // Quem esqueceu a senha costuma ter errado várias vezes antes: sem isto, a
  // senha nova continuaria bloqueada pelo limite de tentativas.
  store.clearLoginAttempts(app.db, account.user.email);
  return { user: account.user, password };
}

// issueTemporaryPassword grava uma senha temporária, de troca obrigatória no
// próximo login.
async function issueTemporaryPassword(app: App, userId: number): Promise<string> {
  const password = temporaryPassword();
  await savePassword(app, userId, password, true);
  return password;
}
