import { nextStatuses, type Bug, type BugStatus } from './bugs.ts';
import type { TestPlan } from './plans.ts';

// Permission é algo que um perfil deixa fazer num projeto. Ver casos, planos,
// runs, bugs, documentação e contas de teste não precisa de nenhuma: basta
// participar.
export type Permission =
  // Cria, edita, move e arquiva casos, suítes e contas de teste.
  | 'cases.manage'
  // Monta planos de teste e edita os que a própria pessoa criou.
  | 'plans.create'
  // Edita e inativa qualquer plano.
  | 'plans.manage'
  // Monta runs, registra resultados e encerra execuções.
  | 'runs.execute'
  // Registra bugs e edita os que a própria pessoa registrou.
  | 'bugs.create'
  // Edita qualquer bug e muda a situação: retestar, fechar, reabrir.
  | 'bugs.manage'
  // Escreve na documentação, aprova propostas e arquiva páginas.
  | 'docs.write'
  // Abre os relatórios do projeto.
  | 'reports.view'
  // Cria projetos e cuida dos que participa: configurações, pessoas, webhooks e
  // exclusão definitiva.
  | 'project.manage';

// permissions são todas, na ordem em que a tela mostra.
export const permissions: Permission[] = [
  'cases.manage',
  'plans.create',
  'plans.manage',
  'runs.execute',
  'bugs.create',
  'bugs.manage',
  'docs.write',
  'reports.view',
  'project.manage',
];

// implied devolve a permissão que vem junto, se houver: quem gerencia também cria.
export const implied: Partial<Record<Permission, Permission>> = {
  'plans.manage': 'plans.create',
  'bugs.manage': 'bugs.create',
};

// normalizePermissions descarta o que não existe, completa o que vem junto e
// devolve na ordem da tela, sem repetir.
export function normalizePermissions(values: string[]): Permission[] {
  const chosen = new Set<string | undefined>();
  for (const value of values) {
    chosen.add(value.trim());
    chosen.add(implied[value.trim() as Permission]);
  }
  return permissions.filter((permission) => chosen.has(permission));
}

// encodePermissions grava a lista como texto, separada por vírgulas.
export const encodePermissions = (list: Permission[]): string => list.join(',');

// decodePermissions lê a lista gravada.
export const decodePermissions = (value: string): Permission[] => normalizePermissions(value.split(','));

// Profile é um conjunto de permissões com nome. O Root monta os perfis, e cada
// pessoa recebe um por projeto.
export interface Profile {
  id: number;
  name: string;
  permissions: Permission[];
  // people conta quem tem o perfil em algum projeto.
  people: number;
}

export const noProfile = (): Profile => ({ id: 0, name: '', permissions: [], people: 0 });

// initialProfiles são os perfis de uma instalação nova. O nome do último muda
// com o idioma; os outros são iguais em qualquer time.
export function initialProfiles(manager: string): { name: string; permissions: Permission[] }[] {
  return [
    { name: 'Dev', permissions: ['cases.manage', 'plans.create', 'runs.execute', 'bugs.create', 'docs.write'] },
    { name: 'PO', permissions: ['cases.manage', 'plans.create', 'plans.manage', 'bugs.create', 'docs.write'] },
    {
      name: 'QA',
      permissions: [
        'cases.manage', 'plans.create', 'plans.manage', 'runs.execute', 'bugs.create', 'bugs.manage', 'docs.write',
      ],
    },
    { name: manager, permissions },
  ];
}

// Access reúne o que o usuário atual pode fazer em um projeto. O Root pode tudo,
// sem precisar participar.
export interface Access {
  isRoot: boolean;
  member: boolean;
  profile: Profile;
}

// rootAccess é o acesso de um usuário Root a qualquer projeto.
export const rootAccess = (): Access => ({ isRoot: true, member: true, profile: noProfile() });

// memberAccess é o acesso de quem participa do projeto com um perfil.
export const memberAccess = (profile: Profile): Access => ({ isRoot: false, member: true, profile });

export const noAccess = (): Access => ({ isRoot: false, member: false, profile: noProfile() });

// canView permite abrir o projeto.
export const canView = (access: Access): boolean => access.isRoot || access.member;

// can diz se a pessoa pode fazer isso no projeto.
export const can = (access: Access, permission: Permission): boolean =>
  access.isRoot || (access.member && access.profile.permissions.includes(permission));

// allowedPermissions lista tudo que a pessoa pode fazer no projeto.
export const allowedPermissions = (access: Access): Permission[] =>
  permissions.filter((permission) => can(access, permission));

// canEditPlan: quem gerencia planos edita qualquer um; quem só cria, os próprios.
export const canEditPlan = (access: Access, plan: Pick<TestPlan, 'createdBy'>, userId: number): boolean =>
  can(access, 'plans.manage') || (can(access, 'plans.create') && plan.createdBy === userId);

// canEditBug: quem gerencia bugs edita qualquer um; quem só registra, os
// próprios. A situação do bug é com bugMoves.
export const canEditBug = (access: Access, bug: Pick<Bug, 'reporterId'>, userId: number): boolean =>
  can(access, 'bugs.manage') || (can(access, 'bugs.create') && bug.reporterId === userId);

// bugMoves lista as situações para as quais a pessoa pode levar o bug. Quem
// gerencia bugs tem todas. Quem só é responsável por ele, que costuma ser quem
// desenvolve, avisa que começou e que corrigiu: retestar, fechar e dizer que não é
// bug fica com quem gerencia.
export function bugMoves(access: Access, bug: Pick<Bug, 'status' | 'assigneeId'>, userId: number): BugStatus[] {
  if (can(access, 'bugs.manage')) return nextStatuses(bug.status);
  if (canView(access) && bug.assigneeId === userId) {
    return nextStatuses(bug.status).filter((to) => to === 'in_progress' || to === 'resolved');
  }
  return [];
}
