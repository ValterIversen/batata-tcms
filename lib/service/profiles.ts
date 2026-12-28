import { invalid, normalizePermissions, NotFoundError, type Profile, type User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requiredName, requireRoot, taken, type App } from './app.ts';

// listProfiles lista os perfis. Não é segredo o que cada um pode fazer: quem
// gerencia um projeto escolhe entre eles, e a tela do projeto explica.
export const listProfiles = (app: App): Profile[] => store.listProfiles(app.db);

// getProfile carrega um perfil para o Root editar.
export function getProfile(app: App, actor: User, id: number): Profile {
  requireRoot(actor);
  return store.getProfile(app.db, id);
}

// saveProfile cria um perfil, com id zero, ou altera um que já existe. Só o Root
// mexe neles, porque um perfil vale em todos os projetos.
export function saveProfile(app: App, actor: User, id: number, rawName: string, permissions: string[]): Profile {
  requireRoot(actor);
  const name = requiredName(rawName);
  const allowed = normalizePermissions(permissions);
  return taken('name', 'err.profile_name_taken', () => {
    if (id === 0) return store.createProfile(app.db, name, allowed, app.now());
    store.updateProfile(app.db, id, name, allowed, app.now());
    return store.getProfile(app.db, id);
  });
}

// deleteProfile apaga um perfil que ninguém usa.
export function deleteProfile(app: App, actor: User, id: number): void {
  requireRoot(actor);
  if (store.getProfile(app.db, id).people > 0) throw invalid('profile', 'err.profile_in_use');
  store.deleteProfile(app.db, id);
}

// checkProfile confere se o perfil escolhido para alguém existe.
export function checkProfile(app: App, id: number): void {
  try {
    store.getProfile(app.db, id);
  } catch (error) {
    throw error instanceof NotFoundError ? invalid('profile_id', 'err.required') : error;
  }
}
