import { getProject } from '@/lib/service/index.ts';
import { csvResponse } from '@/lib/web/csv.ts';
import { route } from '@/lib/web/page.ts';

const columns = [
  'suite', 'title', 'description', 'preconditions', 'test_data', 'accounts', 'priority', 'type', 'automated', 'tags', 'steps', 'expected',
];

// GET entrega a planilha modelo, com um caso de exemplo. A conta e o tipo dele não existem
// no projeto, então vão vazios.
export const GET = route(({ app, user, id, t }) => {
  getProject(app, user, id('projectId'));
  return csvResponse(`${t('import.template_name')}.csv`, [
    columns.map((column) => t(`sheet.${column}`)),
    columns.map((column) => (column === 'accounts' || column === 'type' ? '' : t(`sheet.example_${column}`))),
  ]);
});
