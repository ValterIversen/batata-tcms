import { can, type ProjectMembership, type ReportFilter } from '../domain/index.ts';

// Endereços das telas. O que vem depois do último número é a parte de dentro dela, como
// "edit" ou "history".

type Part = string | number;

const path = (...parts: Part[]): string => `/${parts.join('/')}`;

export const projectUrl = (projectId: number, ...rest: Part[]): string => path('projects', projectId, ...rest);
export const caseUrl = (projectId: number, caseId: number, ...rest: Part[]): string => projectUrl(projectId, 'cases', caseId, ...rest);
export const planUrl = (projectId: number, planId: number, ...rest: Part[]): string => projectUrl(projectId, 'plans', planId, ...rest);
export const runUrl = (projectId: number, runId: number, ...rest: Part[]): string => projectUrl(projectId, 'runs', runId, ...rest);
export const bugUrl = (projectId: number, bugId: number, ...rest: Part[]): string => projectUrl(projectId, 'bugs', bugId, ...rest);
export const docUrl = (projectId: number, pageId: number, ...rest: Part[]): string => projectUrl(projectId, 'docs', pageId, ...rest);
export const executionUrl = (projectId: number, runId: number, executionId: number, ...rest: Part[]): string =>
  runUrl(projectId, runId, 'executions', executionId, ...rest);
export const userUrl = (userId: number, ...rest: Part[]): string => path('users', userId, ...rest);
export const attachmentUrl = (id: number): string => path('attachments', id);

// withQuery acrescenta os filtros a um endereço, deixando de fora os vazios.
export function withQuery(url: string, query: Record<string, string | number | boolean | null | undefined>): string {
  const params = new URLSearchParams();
  for (const [name, value] of Object.entries(query)) if (value) params.set(name, value === true ? '1' : String(value));
  return params.size ? `${url}?${params}` : url;
}

// projectHome é por onde se entra num projeto: os números dele, para quem vê relatórios,
// ou os casos de teste.
export const projectHome = ({ project, access }: ProjectMembership): string =>
  projectUrl(project.id, can(access, 'reports.view') ? 'reports' : 'cases');

// executionCaseUrl abre a execução com um caso selecionado.
export const executionCaseUrl = (projectId: number, runId: number, executionId: number, caseId: number): string =>
  withQuery(executionUrl(projectId, runId, executionId), { case: caseId });

// newBugFromResultUrl abre o formulário de bug já preenchido com os dados do caso que
// falhou.
export const newBugFromResultUrl = (projectId: number, executionId: number, caseId: number): string =>
  withQuery(projectUrl(projectId, 'bugs/new'), { execution: executionId, case: caseId });

export const caseVersionUrl = (projectId: number, caseId: number, versionId: number): string =>
  withQuery(caseUrl(projectId, caseId), { version: versionId });

// reportCsvUrl leva os filtros da tela para a planilha.
export const reportCsvUrl = (projectId: number, { period, version, tag }: ReportFilter): string =>
  withQuery(projectUrl(projectId, 'reports/export.csv'), { period, version, tag });
