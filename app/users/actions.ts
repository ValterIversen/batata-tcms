'use server';

import * as service from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';
import { putSecret } from '@/lib/web/oneshot.ts';

export const createUser = action(async ({ app, user, form }) => {
  const created = await service.createUser(app, user, {
    name: form.text('name'), email: form.text('email'), locale: form.text('locale'), projectId: form.id('project_id'),
    profileId: form.id('profile_id'),
  });
  return { to: `/users?tp=${putSecret(created.user.name, created.password)}`, flash: 'users.created' };
}, { root: true });

export const updateUser = action(async ({ app, user, form }, userId: number) => {
  const { theme } = service.getUser(app, user, userId);
  await service.updateUser(app, user, userId, { name: form.text('name'), email: form.text('email'), locale: form.text('locale'), theme });
  return { to: '/users', flash: 'users.updated' };
}, { root: true });

export const setActive = action(({ app, user, form }, userId: number) => {
  service.setUserActive(app, user, userId, form.text('active') === 'true');
  return { to: '/users', flash: 'users.updated' };
}, { root: true });

export const deleteUser = action(({ app, user }, userId: number) => {
  service.deleteUser(app, user, userId);
  return { to: '/users', flash: 'users.deleted' };
}, { root: true });

export const resetUserPassword = action(async ({ app, user }, userId: number) => {
  const { name } = service.getUser(app, user, userId);
  const password = await service.resetPassword(app, user, userId);
  return { to: `/users?tp=${putSecret(name, password)}`, flash: 'users.updated' };
}, { root: true });
