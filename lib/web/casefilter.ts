import { validCaseStatus, validPriority, type CaseFilter, type SuiteNode } from '../domain/index.ts';
import { projectUrl, withQuery } from './urls.ts';

// caseFilterFrom lê os filtros de casos, do endereço ou de um formulário.
export function caseFilterFrom(read: (name: string) => string | null): CaseFilter {
  const text = (name: string): string => read(name)?.trim() ?? '';
  const [status, priority] = [text('status'), text('priority')];
  return {
    suiteId: Number(text('suite')) || 0,
    typeId: Number(text('type')) || 0,
    tag: text('tag'),
    query: text('q'),
    includeArchived: text('archived') === '1',
    status: validCaseStatus(status) ? status : '',
    priority: validPriority(priority) ? priority : '',
  };
}

export const hasFilters = ({ query, status, priority, typeId, tag, includeArchived }: CaseFilter): boolean =>
  Boolean(query || status || priority || typeId || tag || includeArchived);

// newCaseUrl abre o formulário já com a suíte escolhida.
export const newCaseUrl = (projectId: number, suite = 0): string => withQuery(projectUrl(projectId, 'cases/new'), { suite });

// suiteLabel mostra a suíte com o recuo do nível dela, para um campo de seleção.
export const suiteLabel = ({ suite, depth }: SuiteNode): string => '— '.repeat(depth) + suite.name;
