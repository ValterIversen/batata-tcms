'use server';

import * as service from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';

export const createCaseType = action(({ app, user, form }) => {
  service.createCaseType(app, user, form.text('name'));
  return { to: '/case-types', flash: 'casetypes.created' };
}, { root: true });

export const updateCaseType = action(({ app, user, form }, typeId: number) => {
  service.updateCaseType(app, user, typeId, form.text('name'), form.text('active') === 'true');
  return { to: '/case-types', flash: 'casetypes.updated' };
}, { root: true });
