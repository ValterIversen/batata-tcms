import type { Priority } from './cases.ts';

// ResultStatus é o status de um caso dentro de uma execução.
export type ResultStatus = 'not_run' | 'passed' | 'failed' | 'blocked' | 'skipped';

// resultStatuses lista os status que o QA pode marcar, na ordem dos botões.
export const resultStatuses: ResultStatus[] = ['passed', 'failed', 'blocked', 'skipped'];

export const validResultStatus = (value: string): value is ResultStatus =>
  value === 'not_run' || (resultStatuses as string[]).includes(value);

// isExecuted diz se o caso já recebeu algum resultado.
export const isExecuted = (status: ResultStatus): boolean => status !== 'not_run';

// ExecutionStatus controla se a execução ainda aceita alterações.
export type ExecutionStatus = 'open' | 'closed';

// Run é a definição do ciclo de teste, reutilizável em várias execuções.
export interface Run {
  id: number;
  projectId: number;
  name: string;
  description: string;
  environment: string;
  build: string;
  createdBy: number | null;
  archived: boolean;
  archivedAt: Date | null;
  caseCount: number;
  assignees: Assignee[];
  createdAt: Date;
  updatedAt: Date;
}

// Assignee é quem responde por uma run, um caso em execução ou um bug.
export interface Assignee {
  id: number;
  name: string;
}

// RunCase é um caso do conjunto da run, com a versão fixada.
export interface RunCase {
  caseId: number;
  versionId: number;
  position: number;
  seq: number;
  suiteId: number;
  version: number;
  title: string;
  priority: Priority;
  automated: boolean;
  typeName: string;
}

// Execution é uma tentativa numerada de rodar a run.
export interface Execution {
  id: number;
  runId: number;
  number: number;
  status: ExecutionStatus;
  // build é a versão testada nesta execução.
  build: string;
  createdBy: number | null;
  closedAt: Date | null;
  createdAt: Date;
  updatedAt: Date;
  progress: Progress;
}

// isOpen diz se a execução ainda aceita resultados.
export const isOpen = (execution: Pick<Execution, 'status'>): boolean => execution.status === 'open';

// Result é o resultado de um caso dentro de uma execução.
export interface Result {
  id: number;
  executionId: number;
  caseId: number;
  versionId: number;
  position: number;
  status: ResultStatus;
  comment: string;
  assigneeId: number | null;
  assigneeName: string;
  executedBy: number | null;
  executedByName: string;
  executedAt: Date | null;
  via: string;
  updatedAt: Date;
  seq: number;
  version: number;
  title: string;
  priority: Priority;
  automated: boolean;
  steps: StepResult[];
  attachments: Attachment[];
}

// StepResult é o resultado de um passo, quando o QA detalha passo a passo.
export interface StepResult {
  position: number;
  status: ResultStatus;
}

// Attachment é um arquivo anexado a um resultado, a um bug ou à documentação.
export interface Attachment {
  id: number;
  ownerType: string;
  ownerId: number;
  filename: string;
  mime: string;
  size: number;
  storageKey: string;
  uploadedBy: number | null;
  createdAt: Date;
}

// isImage permite mostrar prints direto na tela, em vez de só o link.
export const isImage = ({ mime }: Pick<Attachment, 'mime'>): boolean =>
  ['image/png', 'image/jpeg', 'image/gif', 'image/webp'].includes(mime);

// isVideo permite assistir à gravação na própria tela.
export const isVideo = ({ mime }: Pick<Attachment, 'mime'>): boolean =>
  ['video/mp4', 'video/webm', 'video/quicktime'].includes(mime);

// opensInline diz se o navegador pode abrir o arquivo em vez de baixá-lo. Só
// entram formatos que não executam nada na página.
export const opensInline = (attachment: Pick<Attachment, 'mime'>): boolean =>
  isImage(attachment) || isVideo(attachment) || attachment.mime === 'application/pdf';

// attachmentTypes são os formatos de evidência mais comuns.
const attachmentTypes: Record<string, string> = {
  '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.gif': 'image/gif', '.webp': 'image/webp',
  '.mp4': 'video/mp4', '.webm': 'video/webm', '.mov': 'video/quicktime',
  '.pdf': 'application/pdf', '.csv': 'text/csv', '.txt': 'text/plain', '.log': 'text/plain',
  '.json': 'application/json',
};

// fileExt devolve a extensão com o ponto, ou vazio.
export const fileExt = (filename: string): string => /\.[^./\\]*$/.exec(filename)?.[0] ?? '';

// attachmentMime decide o tipo do arquivo pela extensão. O tipo declarado só
// vale para as demais: o curl, por exemplo, manda vídeos sem tipo nenhum.
export const attachmentMime = (filename: string, declared: string): string =>
  attachmentTypes[fileExt(filename).toLowerCase()] ?? declared;

// Progress resume como está a execução.
export interface Progress {
  total: number;
  passed: number;
  failed: number;
  blocked: number;
  skipped: number;
  notRun: number;
}

export const emptyProgress = (): Progress => ({ total: 0, passed: 0, failed: 0, blocked: 0, skipped: 0, notRun: 0 });

// executedCount é quantos casos já receberam resultado.
export const executedCount = (progress: Progress): number => progress.total - progress.notRun;

// isDone diz se todos os casos já foram executados.
export const isDone = (progress: Progress): boolean => progress.total > 0 && progress.notRun === 0;

// passRate é a taxa de aprovação sobre os casos já executados, de 0 a 100.
// Bloqueados e pulados entram no denominador porque também são resultados.
export const passRate = (progress: Progress): number => percent(progress.passed, executedCount(progress));

// addProgress soma dois resumos.
export const addProgress = (a: Progress, b: Progress): Progress => ({
  total: a.total + b.total,
  passed: a.passed + b.passed,
  failed: a.failed + b.failed,
  blocked: a.blocked + b.blocked,
  skipped: a.skipped + b.skipped,
  notRun: a.notRun + b.notRun,
});

const progressField: Record<ResultStatus, keyof Progress> = {
  passed: 'passed', failed: 'failed', blocked: 'blocked', skipped: 'skipped', not_run: 'notRun',
};

// countResult soma n resultados de uma situação.
export function countResult(progress: Progress, status: ResultStatus, n = 1): void {
  const field = progressField[status];
  if (!field) return;
  progress[field] += n;
  progress.total += n;
}

export const progressCount = (progress: Progress, status: ResultStatus): number => progress[progressField[status]];

// percent devolve a fatia de um total, usada nas barras de progresso.
export const percent = (part: number, total: number): number => (total <= 0 ? 0 : Math.trunc((part * 100) / total));

// nextPendingCase devolve o próximo caso ainda não executado, para a tela de
// execução avançar sozinha depois de cada marcação. Quem está executando recebe
// primeiro os casos atribuídos a si, depois os sem responsável e só então os
// dos outros. O caso atual nunca é o próximo. Zero é nenhum.
export function nextPendingCase(
  results: Pick<Result, 'caseId' | 'status' | 'assigneeId'>[],
  afterCaseId: number,
  userId: number,
): number {
  const rank = (assigneeId: number | null) => (assigneeId === null ? 1 : assigneeId === userId ? 0 : 2);
  // A procura começa logo depois do caso atual e dá a volta na lista.
  const start = results.findIndex((result) => result.caseId === afterCaseId) + 1;
  let best = 0;
  let bestRank = 3;
  for (let i = 0; i < results.length; i++) {
    const result = results[(start + i) % results.length];
    if (isExecuted(result.status) || result.caseId === afterCaseId) continue;
    const current = rank(result.assigneeId);
    if (current < bestRank) {
      best = result.caseId;
      bestRank = current;
    }
  }
  return best;
}
