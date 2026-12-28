import type { CaseType, User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requiredName, requireRoot, taken, type App } from './app.ts';

// listCaseTypes devolve os tipos cadastrados. Qualquer usuário autenticado precisa
// da lista para preencher os casos; só o Root altera o cadastro.
export const listCaseTypes = (app: App, onlyActive = false): CaseType[] => store.listCaseTypes(app.db, onlyActive);

export const getCaseType = (app: App, id: number): CaseType => store.getCaseType(app.db, id);

export function createCaseType(app: App, actor: User, rawName: string): CaseType {
  requireRoot(actor);
  const name = requiredName(rawName);
  return taken('name', 'err.case_type_taken', () => store.createCaseType(app.db, name, app.now()));
}

// updateCaseType renomeia ou (in)ativa o tipo. Tipos inativos somem dos casos
// novos, mas continuam valendo nos existentes.
export function updateCaseType(app: App, actor: User, id: number, rawName: string, active: boolean): CaseType {
  requireRoot(actor);
  const name = requiredName(rawName);
  return taken('name', 'err.case_type_taken', () => store.updateCaseType(app.db, id, name, active, app.now()));
}
