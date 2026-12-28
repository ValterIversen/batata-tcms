import { parseReportPeriod, type ProjectReport } from '@/lib/domain/index.ts';
import { getProject, projectReport } from '@/lib/service/index.ts';
import type { Page } from '@/lib/web/page.ts';

// loadReport traz o relatório do projeto no recorte pedido no endereço, que vale para a tela
// e para a planilha.
export function loadReport({ app, user, id, query }: Page): ProjectReport {
  const { project } = getProject(app, user, id('projectId'));
  return projectReport(app, user, project.id, {
    period: parseReportPeriod(query.get('period') ?? ''), version: query.get('version') ?? '', tag: query.get('tag') ?? '',
  });
}
