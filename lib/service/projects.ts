import {
  can, ForbiddenError, invalid, rootAccess, ValidationError, validProjectKey,
  type Access, type Member, type Project, type ProjectMembership, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requirePermission, requireRoot, requireView, taken, type App } from './app.ts';
import { deleteWithFiles } from './attachments.ts';
import { checkProfile } from './profiles.ts';

// listProjects devolve os projetos visíveis para o usuário: todos, se for Root;
// apenas os que participa, caso contrário.
export const listProjects = (app: App, user: User, includeArchived = false): ProjectMembership[] =>
  user.isRoot
    ? store.listProjects(app.db, includeArchived).map((project) => ({ project, access: rootAccess() }))
    : store.listProjectsForUser(app.db, user.id, includeArchived);

// getProject carrega um projeto verificando o acesso do usuário.
export function getProject(app: App, user: User, projectId: number): { project: Project; access: Access } {
  const access = requireView(app, user, projectId);
  return { project: store.getProject(app.db, projectId), access };
}

// ProjectInput são os campos do formulário do projeto.
export interface ProjectInput {
  key: string;
  name: string;
  description: string;
}

function cleanProject(input: ProjectInput): ProjectInput {
  const project = { key: input.key.trim().toUpperCase(), name: input.name.trim(), description: input.description.trim() };
  const errors = new ValidationError();
  if (!validProjectKey(project.key)) errors.add('key', 'err.project_key');
  if (!project.name) errors.add('name', 'err.required');
  errors.throwIfAny();
  return project;
}

// createProject cria um projeto. Podem o Root e quem já gerencia algum projeto, que
// entra no novo com o mesmo perfil. O Root não precisa entrar: ele já enxerga tudo.
export function createProject(app: App, actor: User, input: ProjectInput): Project {
  const manager = actor.isRoot
    ? null
    : store.listProjectsForUser(app.db, actor.id, true).find(({ access }) => can(access, 'project.manage'));
  if (manager === undefined) throw new ForbiddenError();
  const { key, name, description } = cleanProject(input);
  return app.db.tx(() => {
    const project = taken('key', 'err.project_key_taken', () => store.createProject(app.db, key, name, description, app.now()));
    if (manager) store.setProjectMember(app.db, project.id, actor.id, manager.access.profile.id, app.now());
    return project;
  });
}

// updateProject muda o nome, o prefixo e a descrição.
export function updateProject(app: App, actor: User, projectId: number, input: ProjectInput): Project {
  requirePermission(app, actor, projectId, 'project.manage');
  const { key, name, description } = cleanProject(input);
  return taken('key', 'err.project_key_taken', () => store.updateProject(app.db, projectId, key, name, description, app.now()));
}

// setProjectArchived arquiva ou restaura o projeto (exclusão reversível).
export function setProjectArchived(app: App, actor: User, projectId: number, archived: boolean): void {
  requirePermission(app, actor, projectId, 'project.manage');
  store.setProjectArchived(app.db, projectId, archived ? app.now() : null, app.now());
}

// deleteProject apaga de vez, e só depois de arquivado, para evitar perda acidental
// de dados. É a única ação de projeto que só o Root faz.
export function deleteProject(app: App, actor: User, projectId: number): void {
  requireRoot(actor);
  if (!store.getProject(app.db, projectId).archived) throw invalid('project', 'err.archive_first');
  deleteWithFiles(app, store.projectAttachments(app.db, projectId), () => store.deleteProject(app.db, projectId));
}

export function listProjectMembers(app: App, actor: User, projectId: number): Member[] {
  requireView(app, actor, projectId);
  return store.listProjectMembers(app.db, projectId);
}

// setProjectMember põe alguém no projeto ou troca o perfil de quem já está.
export function setProjectMember(app: App, actor: User, projectId: number, userId: number, profileId: number): void {
  canChangeMember(app, actor, projectId, userId);
  checkProfile(app, profileId);
  store.setProjectMember(app.db, projectId, userId, profileId, app.now());
}

export function removeProjectMember(app: App, actor: User, projectId: number, userId: number): void {
  canChangeMember(app, actor, projectId, userId);
  store.removeProjectMember(app.db, projectId, userId);
}

// canChangeMember deixa quem gerencia o projeto cuidar do perfil dos outros. O
// próprio fica com outra pessoa: assim ninguém se dá mais permissões nem perde o
// acesso ao projeto por engano.
function canChangeMember(app: App, actor: User, projectId: number, userId: number): void {
  requirePermission(app, actor, projectId, 'project.manage');
  if (!actor.isRoot && actor.id === userId) throw invalid('profile_id', 'err.own_profile');
}
