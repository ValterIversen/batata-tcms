'use server';

import * as service from '@/lib/service/index.ts';
import { action, orFlash } from '@/lib/web/action.ts';
import type { Fields } from '@/lib/web/fields.ts';
import { putSecret } from '@/lib/web/oneshot.ts';
import { projectUrl } from '@/lib/web/urls.ts';

const inputFrom = (form: Fields) => ({ key: form.text('key'), name: form.text('name'), description: form.text('description') });

export const createProject = action(({ app, user, form }) => {
  const project = service.createProject(app, user, inputFrom(form));
  return { to: projectUrl(project.id), flash: 'projects.created' };
});

export const updateProject = action(({ app, user, form }, projectId: number) => {
  service.updateProject(app, user, projectId, inputFrom(form));
  return { to: projectUrl(projectId), flash: 'projects.updated' };
});

export const archiveProject = action(({ app, user }, projectId: number, archived: number) => {
  service.setProjectArchived(app, user, projectId, archived === 1);
  return { to: projectUrl(projectId), flash: archived === 1 ? 'projects.archived_ok' : 'projects.restored_ok' };
});

export const deleteProject = action(({ app, user }, projectId: number) => orFlash(projectUrl(projectId), () => {
  service.deleteProject(app, user, projectId);
  return { to: '/projects', flash: 'projects.deleted' };
}), { root: true });

export const setMember = action(({ app, user, form }, projectId: number) => orFlash(projectUrl(projectId), () => {
  service.setProjectMember(app, user, projectId, form.id('user_id'), form.id('profile_id'));
  return { to: projectUrl(projectId), flash: 'projects.member_saved' };
}));

export const removeMember = action(({ app, user, form }, projectId: number) => orFlash(projectUrl(projectId), () => {
  service.removeProjectMember(app, user, projectId, form.id('user_id'));
  return { to: projectUrl(projectId) };
}));

// createPerson cadastra alguém e já põe no projeto, com a senha temporária mostrada uma
// única vez.
export const createPerson = action(async ({ app, user, org, form }, projectId: number) => {
  const { project } = service.getProject(app, user, projectId);
  const created = await service.createUser(app, user, {
    name: form.text('name'), email: form.text('email'), locale: org.defaultLocale, projectId: project.id, profileId: form.id('profile_id'),
  });
  return { to: `${projectUrl(project.id)}?tp=${putSecret(created.user.name, created.password)}`, flash: 'users.created' };
});
