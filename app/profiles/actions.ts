'use server';

import * as service from '@/lib/service/index.ts';
import { action, orFlash } from '@/lib/web/action.ts';

// saveProfile cria um perfil, com id zero, ou altera um que já existe.
export const saveProfile = action(({ app, user, form }, profileId: number) => {
  service.saveProfile(app, user, profileId, form.text('name'), form.all('permissions'));
  return { to: '/profiles', flash: profileId ? 'profiles.updated' : 'profiles.created' };
}, { root: true });

export const deleteProfile = action(({ app, user }, profileId: number) => orFlash('/profiles', () => {
  service.deleteProfile(app, user, profileId);
  return { to: '/profiles', flash: 'profiles.deleted' };
}), { root: true });
