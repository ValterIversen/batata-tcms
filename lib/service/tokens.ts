import { hashToken, randomToken } from '../auth.ts';
import { ForbiddenError, type ApiToken, type User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requiredName, RuleError, type App } from './app.ts';
import { orNull } from './errors.ts';

// tokenPrefix identifica os tokens do Batata em ferramentas de varredura de
// segredos.
const tokenPrefix = 'batata_';

// createApiToken gera um token pessoal e devolve o valor em texto, que só aparece
// uma vez.
export function createApiToken(app: App, actor: User, name: string): { token: ApiToken; value: string } {
  name = requiredName(name);
  const value = tokenPrefix + randomToken();
  return { token: store.createApiToken(app.db, actor.id, name, hashToken(value), value.slice(0, 14), app.now()), value };
}

export const listApiTokens = (app: App, actor: User): ApiToken[] => store.listApiTokens(app.db, actor.id);

// revokeApiToken desativa o token. Cada um só mexe nos próprios.
export function revokeApiToken(app: App, actor: User, tokenId: number): void {
  if (store.getApiToken(app.db, tokenId).userId !== actor.id) throw new ForbiddenError();
  store.revokeApiToken(app.db, tokenId, app.now());
}

// authenticateToken identifica o usuário dono de um token válido e registra o uso.
export function authenticateToken(app: App, value: string): User {
  const token = value.trim() ? orNull(() => store.apiTokenByHash(app.db, hashToken(value.trim()))) : null;
  const user = token && store.getUser(app.db, token.userId);
  // Conta desativada invalida os tokens dela.
  if (!token || !user?.active) throw new RuleError('invalid_token');
  store.touchApiToken(app.db, token.id, app.now());
  return { ...user, via: token.name };
}
