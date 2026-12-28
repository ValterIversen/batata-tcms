import type { Attachment } from './runs.ts';

// Severity é a gravidade do bug.
export type Severity = 'low' | 'medium' | 'high' | 'critical';

// severities lista as gravidades na ordem da interface.
export const severities: Severity[] = ['low', 'medium', 'high', 'critical'];

export const validSeverity = (value: string): value is Severity => (severities as string[]).includes(value);

// isSevere diz se a gravidade pede atenção antes das demais.
export const isSevere = (severity: Severity): boolean => severity === 'high' || severity === 'critical';

// BugStatus é o andamento da correção.
export type BugStatus = 'open' | 'in_progress' | 'resolved' | 'closed' | 'not_a_bug';

// bugStatuses lista os status na ordem do fluxo de trabalho.
export const bugStatuses: BugStatus[] = ['open', 'in_progress', 'resolved', 'closed', 'not_a_bug'];

export const validBugStatus = (value: string): value is BugStatus => (bugStatuses as string[]).includes(value);

// isPending diz se o bug ainda demanda ação do time de desenvolvimento.
export const isPending = (status: BugStatus | ''): boolean => status === 'open' || status === 'in_progress';

// isFixed diz se o defeito foi corrigido, retestado ou não.
export const isFixed = (status: BugStatus | ''): boolean => status === 'resolved' || status === 'closed';

// nextStatuses lista as situações que fazem sentido a partir da atual, na ordem
// em que a tela oferece. Um bug resolvido espera o reteste: passou, fecha;
// falhou, reabre.
export function nextStatuses(status: BugStatus): BugStatus[] {
  switch (status) {
    case 'open':
      return ['in_progress', 'resolved', 'not_a_bug'];
    case 'in_progress':
      return ['resolved', 'not_a_bug'];
    case 'resolved':
      return ['closed', 'open'];
    default:
      return ['open'];
  }
}

// BugEvent é uma mudança de situação do bug. Sem "from", é a abertura dele.
export interface BugEvent {
  from: BugStatus | '';
  to: BugStatus;
  userName: string;
  note: string;
  via: string;
  createdAt: Date;
}

export const isCreation = (event: BugEvent): boolean => event.from === '';

// isReopening diz se o bug voltou a precisar de correção.
export const isReopening = (event: BugEvent): boolean =>
  !isCreation(event) && !isPending(event.from) && isPending(event.to);

// Bug é um defeito encontrado, ligado ou não a um caso e a uma execução.
export interface Bug {
  id: number;
  projectId: number;
  seq: number;
  title: string;
  description: string;
  steps: string;
  actual: string;
  expected: string;
  severity: Severity;
  status: BugStatus;
  environment: string;
  externalLink: string;
  tags: string[];
  // foundVersion é onde o defeito apareceu; fixedVersion, onde foi corrigido.
  foundVersion: string;
  fixedVersion: string;
  caseId: number | null;
  caseSeq: number;
  executionId: number | null;
  reporterId: number | null;
  reporterName: string;
  assigneeId: number | null;
  assigneeName: string;
  attachments: Attachment[];
  createdAt: Date;
  updatedAt: Date;
}

// bugKey monta o identificador visível do bug, como APP-B7.
export const bugKey = (projectKey: string, seq: number): string => `${projectKey}-B${seq}`;

// BugFilter são os filtros da listagem de bugs. Sem limit, traz tudo.
export interface BugFilter {
  status?: BugStatus | '';
  severity?: Severity | '';
  assigneeId?: number;
  executionId?: number;
  caseId?: number;
  tag?: string;
  version?: string;
  query?: string;
  limit?: number;
  offset?: number;
}

// BugSummary é a contagem de bugs por gravidade e por status, usada no
// relatório e nos painéis.
export interface BugSummary {
  total: number;
  bySeverity: Record<Severity, number>;
  byStatus: Record<BugStatus, number>;
  pendingCount: number;
}

export const emptyBugSummary = (): BugSummary => ({
  total: 0,
  bySeverity: { low: 0, medium: 0, high: 0, critical: 0 },
  byStatus: { open: 0, in_progress: 0, resolved: 0, closed: 0, not_a_bug: 0 },
  pendingCount: 0,
});

export function addToSummary(summary: BugSummary, bug: Pick<Bug, 'severity' | 'status'>): void {
  summary.total++;
  summary.bySeverity[bug.severity]++;
  summary.byStatus[bug.status]++;
  if (isPending(bug.status)) summary.pendingCount++;
}

// summarizeBugs monta o resumo a partir de uma lista de bugs.
export function summarizeBugs(bugs: Bug[]): BugSummary {
  const summary = emptyBugSummary();
  for (const bug of bugs) addToSummary(summary, bug);
  return summary;
}
