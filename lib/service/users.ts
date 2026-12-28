import { hashPassword, temporaryPassword } from '../auth.ts';
import { ForbiddenError, ValidationError, validEmail, validLocale, validTheme, type User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requirePermission, requireRoot, taken, type App } from './app.ts';
import { checkOwnPassword } from './auth.ts';
import { collectErrors } from './errors.ts';
import { checkProfile } from './profiles.ts';

// NewUserInput descreve o cadastro de um usuário. Com projectId, o usuário já entra
// nesse projeto com o perfil informado — é assim que quem gerencia um projeto
// cadastra alguém sem ser Root.
export interface NewUserInput {
  name: string;
  email: string;
  locale: string;
  projectId?: number;
  profileId?: number;
}

// createUser cadastra o usuário e devolve a senha temporária, que é mostrada uma
// única vez na tela para o admin repassar.
export async function createUser(app: App, actor: User, input: NewUserInput): Promise<{ user: User; password: string }> {
  const { projectId, profileId = 0 } = input;
  if (!actor.isRoot) {
    if (!projectId) throw new ForbiddenError();
    requirePermission(app, actor, projectId, 'project.manage');
  }
  const name = input.name.trim();
  const email = input.email.trim();
  const errors = new ValidationError();
  if (!name) errors.add('name', 'err.required');
  if (!validEmail(email)) errors.add('email', 'err.email');
  if (projectId) collectErrors(errors, '', () => checkProfile(app, profileId));
  errors.throwIfAny();

  const password = temporaryPassword();
  const passwordHash = await hashPassword(password);
  const user = app.db.tx(() => {
    const created = taken('email', 'err.email_taken', () => store.createUser(app.db, {
      email, name, passwordHash,
      isRoot: false,
      mustChangePassword: true,
      locale: validLocale(input.locale) ? input.locale : 'pt-BR',
      theme: 'system',
    }, app.now()));
    if (projectId) store.setProjectMember(app.db, projectId, created.id, profileId, app.now());
    return created;
  });
  return { user, password };
}

export function listUsers(app: App, actor: User): User[] {
  requireRoot(actor);
  return store.listUsers(app.db);
}

export function getUser(app: App, actor: User, userId: number): User {
  requireRoot(actor);
  return store.getUser(app.db, userId);
}

// listAssignableUsers lista quem pode ser adicionado a um projeto. Quem gerencia o
// projeto precisa enxergar essa lista para montar o time, mesmo sem ser Root.
// Contas desativadas não entram em projetos novos.
export function listAssignableUsers(app: App, actor: User, projectId: number): User[] {
  requirePermission(app, actor, projectId, 'project.manage');
  return store.listUsers(app.db).filter((user) => user.active);
}

// UserInput são os dados editáveis de uma conta.
export interface UserInput {
  name: string;
  email: string;
  locale: string;
  theme: string;
  // password é a senha atual, pedida a quem troca o próprio e-mail.
  password?: string;
}

// updateUser altera os dados de uma conta. Cada um muda os próprios; o Root, os de
// qualquer um.
//
// O e-mail é a chave da conta: recebe o link que redefine a senha e o código da
// segunda etapa. Por isso, trocar o próprio exige a senha atual e desliga a segunda
// etapa até o endereço novo ser confirmado: com um erro de digitação, a pessoa
// ficaria do lado de fora.
export async function updateUser(app: App, actor: User, userId: number, input: UserInput): Promise<User> {
  const own = actor.id === userId;
  if (!actor.isRoot && !own) throw new ForbiddenError();
  const name = input.name.trim();
  const email = input.email.trim();
  const errors = new ValidationError();
  if (!name) errors.add('name', 'err.required');
  if (!validEmail(email)) errors.add('email', 'err.email');
  errors.throwIfAny();

  const newEmail = own && email.toLowerCase() !== actor.email.toLowerCase();
  if (newEmail) await checkOwnPassword(app, userId, input.password ?? '');
  return app.db.tx(() => {
    const user = taken('email', 'err.email_taken', () => store.updateUser(app.db, userId, {
      name, email,
      locale: validLocale(input.locale) ? input.locale : 'pt-BR',
      theme: validTheme(input.theme) ? input.theme : 'system',
    }, app.now()));
    if (newEmail && user.twoFactor) {
      user.twoFactor = false;
      store.setUserTwoFactor(app.db, userId, false, app.now());
    }
    return user;
  });
}

// setUserActive desativa ou reativa uma conta. Desativar derruba as sessões.
export function setUserActive(app: App, actor: User, userId: number, active: boolean): void {
  requireRoot(actor);
  if (actor.id === userId || store.getUser(app.db, userId).isRoot) throw new ForbiddenError();
  store.setUserActive(app.db, userId, active, app.now());
  if (!active) store.deleteUserSessions(app.db, userId);
}

// deleteUser remove a conta definitivamente. O Root nunca pode ser removido.
export function deleteUser(app: App, actor: User, userId: number): void {
  if (!actor.isRoot || actor.id === userId) throw new ForbiddenError();
  store.deleteUser(app.db, userId);
}
