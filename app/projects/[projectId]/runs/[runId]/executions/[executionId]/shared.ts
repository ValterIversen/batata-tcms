import { notFound } from 'next/navigation';

import type { ExecutionReport } from '@/lib/domain/index.ts';
import { executionReport } from '@/lib/service/index.ts';
import type { Page } from '@/lib/web/page.ts';

// loadReport traz o relatório da execução, se ela for mesmo do projeto do endereço.
export function loadReport({ app, user, id }: Page): ExecutionReport {
  const report = executionReport(app, user, id('executionId'));
  if (report.project.id !== id('projectId')) notFound();
  return report;
}
