'use server';

import { TagInUseError } from '@/lib/domain/index.ts';
import * as service from '@/lib/service/index.ts';
import { action } from '@/lib/web/action.ts';
import { projectUrl } from '@/lib/web/urls.ts';

export const deleteTag = action(({ app, user }, projectId: number, name: string) => {
  const to = projectUrl(projectId, 'tags');
  try {
    service.deleteTag(app, user, projectId, name);
  } catch (error) {
    if (error instanceof TagInUseError) return { to, error: 'err.tag_in_use' };
    throw error;
  }
  return { to, flash: 'tags.deleted' };
});
