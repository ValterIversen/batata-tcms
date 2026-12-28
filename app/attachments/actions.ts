'use server';

import * as service from '@/lib/service/index.ts';
import { action, previousPath } from '@/lib/web/action.ts';

export const deleteAttachment = action(async ({ app, user }, attachmentId: number) => {
  const to = await previousPath();
  try {
    service.deleteAttachment(app, user, attachmentId);
  } catch (error) {
    if (service.isRule(error, 'execution_closed')) return { to, error: 'err.execution_closed' };
    throw error;
  }
  return { to, flash: 'exec.attachment_removed' };
});
