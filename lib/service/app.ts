import {
  can, canView, ConflictError, ForbiddenError, invalid, memberAccess, noAccess, rootAccess,
  type Access, type Permission, type User,
} from '../domain/index.ts';
import { SystemError } from '../errors.ts';
import type { FileStorage } from '../files.ts';
import { translator, type Translate } from '../i18n/index.ts';
import type { Logger } from '../log.ts';
import type { Mailer } from '../mail.ts';
import { getMemberProfile, getOrganization, type Db } from '../store/index.ts';

// App reúne o que os casos de uso precisam. As telas e a API chamam as mesmas
// funções, então as duas nunca divergem de comportamento.
export interface App {
  db: Db;
  now: () => Date;
  // Sem o armazenamento de anexos, o sistema funciona, mas recusa envios.
  files: FileStorage | null;
  // O envio de e-mails é opcional.
  mailer: Mailer | null;
  // Entrega os webhooks. Sem ele, os eventos são ignorados, o que mantém os
  // testes rápidos e sem rede.
  fetch: typeof fetch | null;
  // A URL pública da instalação, sem barra no fim, ou vazio.
  baseUrl: string;
  log: Logger | null;
}

// RuleCode identifica uma recusa que não é de um campo do formulário.
export type RuleCode =
  | 'invalid_credentials' | 'account_locked' | 'account_inactive' | 'invalid_reset_link'
  | 'needs_code' | 'wrong_code' | 'code_expired' | 'code_too_soon' | 'too_many_codes' | 'code_not_sent'
  | 'already_setup' | 'invalid_token' | 'unknown_project'
  | 'version_locked' | 'case_not_ready' | 'execution_closed' | 'run_empty' | 'no_file_storage';

const ruleMessages: Record<RuleCode, string> = {
  // Vale tanto para e-mail inexistente quanto para senha errada, para não revelar
  // quais contas existem.
  invalid_credentials: 'e-mail ou senha inválidos',
  account_locked: 'muitas tentativas de login',
  account_inactive: 'conta desativada',
  // Cobre o link vencido, já usado ou adulterado.
  invalid_reset_link: 'link de recuperação inválido ou vencido',
  // Acompanha a senha certa de quem ainda precisa do código. É um erro para
  // ninguém abrir a sessão esquecendo a segunda etapa.
  needs_code: 'falta o código enviado por e-mail',
  wrong_code: 'código errado',
  // Cobre o código vencido, já usado ou que nunca existiu.
  code_expired: 'código vencido',
  code_too_soon: 'o último código acabou de sair',
  too_many_codes: 'muitos códigos em pouco tempo',
  code_not_sent: 'o e-mail com o código não saiu',
  // Evita que alguém refaça a configuração inicial e crie um segundo Root depois
  // que a instalação já está em uso.
  already_setup: 'a organização já foi configurada',
  invalid_token: 'token de API inválido',
  // O prefixo informado na API não existe ou o token não tem acesso a ele.
  unknown_project: 'projeto não encontrado',
  version_locked: 'apenas versões em rascunho podem ser editadas',
  case_not_ready: 'apenas versões prontas entram em um plano',
  execution_closed: 'execução encerrada não pode ser alterada',
  run_empty: 'a run precisa de ao menos um caso',
  no_file_storage: 'armazenamento de anexos não configurado',
};

export class RuleError extends SystemError {
  static kind = 'RuleError';

  code: RuleCode;

  constructor(code: RuleCode) {
    super(ruleMessages[code]);
    this.code = code;
  }
}

export const isRule = (error: unknown, code: RuleCode): error is RuleError => error instanceof RuleError && error.code === code;

// link monta o endereço completo de uma tela. Sem URL pública configurada,
// devolve vazio.
export const link = (app: App, path: string): string => (app.baseUrl ? app.baseUrl + path : '');

// orgTranslator traduz no idioma padrão da organização, para mensagens que não têm
// um destinatário específico.
export const orgTranslator = (app: App): Translate => translator(getOrganization(app.db)?.defaultLocale ?? '');

// accessFor resolve o que o usuário pode fazer em um projeto. O Root tem acesso
// total sem precisar ser membro.
export function accessFor(app: App, user: User, projectId: number): Access {
  if (user.isRoot) return rootAccess();
  const profile = getMemberProfile(app.db, projectId, user.id);
  return profile ? memberAccess(profile) : noAccess();
}

// requireView confere se a pessoa participa do projeto.
export function requireView(app: App, actor: User, projectId: number): Access {
  const access = accessFor(app, actor, projectId);
  if (!canView(access)) throw new ForbiddenError();
  return access;
}

// requirePermission confere se o perfil da pessoa no projeto deixa fazer.
export function requirePermission(app: App, actor: User, projectId: number, permission: Permission): Access {
  const access = accessFor(app, actor, projectId);
  if (!can(access, permission)) throw new ForbiddenError();
  return access;
}

export function requireRoot(actor: User): void {
  if (!actor.isRoot) throw new ForbiddenError();
}

// taken troca o conflito do banco por um aviso no campo que já está em uso.
export function taken<T>(field: string, message: string, save: () => T): T {
  try {
    return save();
  } catch (error) {
    if (error instanceof ConflictError) throw invalid(field, message);
    throw error;
  }
}

// requiredName tira os espaços das pontas e recusa um nome vazio.
export function requiredName(value: string, field = 'name'): string {
  const name = value.trim();
  if (!name) throw invalid(field, 'err.required');
  return name;
}
