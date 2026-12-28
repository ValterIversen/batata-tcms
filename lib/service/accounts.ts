import { invalid, NotFoundError, ValidationError, type TestAccount, type User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requirePermission, requireView, taken, type App } from './app.ts';

// AccountInput são os campos de uma conta de teste.
export type AccountInput = Pick<store.NewAccount, 'name' | 'login'> & Partial<store.NewAccount>;

function cleanAccount(input: AccountInput): store.NewAccount {
  const account = {
    name: input.name.trim(),
    login: input.login.trim(),
    // A senha vai como foi digitada: espaço também pode fazer parte dela.
    password: input.password ?? '',
    environment: (input.environment ?? '').trim(),
    notes: (input.notes ?? '').trim(),
  };
  const errors = new ValidationError();
  if (!account.name) errors.add('name', 'err.required');
  if (!account.login) errors.add('login', 'err.required');
  errors.throwIfAny();
  return account;
}

const saveAccount = (save: () => TestAccount): TestAccount => taken('name', 'err.account_name_taken', save);

// listTestAccounts devolve as contas de teste com as senhas. Todos do projeto
// veem: quem confere um cenário precisa conseguir entrar.
export function listTestAccounts(app: App, actor: User, projectId: number): TestAccount[] {
  requireView(app, actor, projectId);
  return store.listTestAccounts(app.db, projectId);
}

export function createTestAccount(app: App, actor: User, projectId: number, input: AccountInput): TestAccount {
  requirePermission(app, actor, projectId, 'cases.manage');
  const account = cleanAccount(input);
  return saveAccount(() => store.createTestAccount(app.db, projectId, account, app.now()));
}

// updateTestAccount troca os dados da conta em todos os casos que a usam.
export function updateTestAccount(app: App, actor: User, projectId: number, accountId: number, input: AccountInput): TestAccount {
  checkEditable(app, actor, projectId, accountId);
  const account = cleanAccount(input);
  return saveAccount(() => store.updateTestAccount(app.db, accountId, account, app.now()));
}

// deleteTestAccount apaga a conta, que some também dos casos que a usam.
export function deleteTestAccount(app: App, actor: User, projectId: number, accountId: number): void {
  checkEditable(app, actor, projectId, accountId);
  store.deleteTestAccount(app.db, accountId);
}

function checkEditable(app: App, actor: User, projectId: number, accountId: number): void {
  requirePermission(app, actor, projectId, 'cases.manage');
  if (store.getTestAccount(app.db, accountId).projectId !== projectId) throw new NotFoundError();
}

// checkProjectAccounts recusa, nas contas escolhidas em um caso, as de outro
// projeto.
export function checkProjectAccounts(app: App, projectId: number, ids: number[]): void {
  if (ids.length === 0) return;
  const known = new Set(store.listTestAccounts(app.db, projectId).map((account) => account.id));
  if (!ids.every((id) => known.has(id))) throw invalid('accounts', 'err.not_found');
}
