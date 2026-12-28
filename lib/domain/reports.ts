import {
  addToSummary, emptyBugSummary, isFixed, isPending, isReopening, isSevere,
  type Bug, type BugEvent, type BugSummary,
} from './bugs.ts';
import type { CaseStatus } from './cases.ts';
import type { Project } from './models.ts';
import { moduleTags } from './rules.ts';
import {
  addProgress, emptyProgress, executedCount, passRate, percent,
  type Execution, type Progress, type Result, type Run,
} from './runs.ts';

// ReportPeriod é o intervalo do relatório do projeto, em meses inteiros. Começar
// sempre no dia primeiro evita um mês cortado no gráfico, que pareceria uma
// queda.
export type ReportPeriod = '1m' | '3m' | '6m' | '12m' | 'all';

// reportPeriods lista os períodos na ordem da interface.
export const reportPeriods: ReportPeriod[] = ['1m', '3m', '6m', '12m', 'all'];

// parseReportPeriod aceita o valor da URL e cai em 12 meses quando ele falta ou
// não existe.
export const parseReportPeriod = (value: string): ReportPeriod =>
  (reportPeriods as string[]).includes(value) ? (value as ReportPeriod) : '12m';

// periodStart é o primeiro instante do período, no fuso do servidor. Para todo o
// período, devolve null.
export function periodStart(period: ReportPeriod, now: Date): Date | null {
  if (period === 'all') return null;
  return new Date(now.getFullYear(), now.getMonth() + 1 - parseInt(period, 10), 1);
}

// ReportFilter é o recorte do relatório. Versão e tag vazias não filtram.
export interface ReportFilter {
  period: ReportPeriod;
  version: string;
  tag: string;
}

// ProjectReport reúne os números do projeto mostrados no relatório.
export interface ProjectReport {
  project: Project;
  filter: ReportFilter;

  // Opções dos filtros.
  versions: string[];
  tags: string[];

  // Casos de teste. Coberto é o caso executado ao menos uma vez no período.
  totalCases: number;
  readyCases: number;
  draftCases: number;
  coveredCases: number;

  // Execuções do período, da mais antiga para a mais recente, e a soma dos
  // resultados de todas elas.
  executions: ExecutionPoint[];
  openExecutions: number;
  results: Progress;

  // bugs resume os bugs registrados no período. Os demais campos olham para o
  // que aconteceu no período com qualquer bug, mesmo registrado antes.
  bugs: BugSummary;
  openBugs: number; // em aberto agora, seja qual for o período
  fixedBugs: number;
  reopenedBugs: number;
  fixTime: number; // mediana em milissegundos; zero quando nada foi corrigido
  bugsPerMonth: MonthPoint[];

  byModule: ModuleRow[];
  byVersion: VersionRow[];
  byAssignee: AssigneeRow[];
}

// coverage é a fatia de casos de teste executada ao menos uma vez no período.
export const coverage = (report: ProjectReport): number => percent(report.coveredCases, report.totalCases);

// historyLimit é quantas execuções cabem no gráfico de evolução sem deixar o
// eixo ilegível.
const historyLimit = 20;

// reportHistory são as execuções mais recentes, para o gráfico e a tabela.
export const reportHistory = (report: ProjectReport): ExecutionPoint[] => report.executions.slice(-historyLimit);

// ExecutionPoint é um ponto da evolução da taxa de aprovação.
export interface ExecutionPoint {
  executionId: number;
  runId: number;
  runName: string;
  number: number;
  build: string;
  open: boolean;
  date: Date;
  progress: Progress;
}

export const pointPassRate = (point: ExecutionPoint): number => passRate(point.progress);

// MonthPoint é o movimento de bugs em um mês. start é o dia primeiro dele.
export interface MonthPoint {
  start: Date;
  created: number;
  fixed: number;
}

// ModuleRow são os números de uma tag. Tag vazia reúne o que não tem tag.
export interface ModuleRow {
  tag: string;
  cases: number;
  covered: number;
  results: Progress;
  bugs: number; // registrados no período
  severe: number; // dos registrados, os de gravidade alta ou crítica
  open: number; // em aberto agora
}

// VersionRow são os números de uma versão. Versão vazia reúne o que não tem.
export interface VersionRow {
  version: string;
  executions: number;
  results: Progress;
  found: number;
  fixed: number;
}

// AssigneeRow é a carga de correção de um responsável. userId zero reúne os
// bugs sem responsável.
export interface AssigneeRow {
  userId: number;
  name: string;
  open: number;
  fixed: number;
  reopened: number;
  fixTime: number;
}

// CaseRecord é um caso com os resultados que recebeu no período.
export interface CaseRecord {
  id: number;
  status: CaseStatus | '';
  archived: boolean;
  tags: string[];
  results: Progress;
}

// BugRecord é um bug com o seu histórico, do evento mais antigo para o mais
// recente.
export type BugRecord = Pick<
  Bug,
  'severity' | 'status' | 'tags' | 'foundVersion' | 'fixedVersion' | 'assigneeId' | 'assigneeName' | 'createdAt'
> & { events: BugEvent[] };

// fixedAt é quando o bug foi corrigido pela última vez. Passar de resolvido
// para fechado é o reteste, não outra correção. Devolve null se o bug não está
// corrigido hoje.
export function fixedAt(bug: BugRecord): Date | null {
  if (!isFixed(bug.status)) return null;
  return bug.events.findLast((event) => isFixed(event.to) && !isFixed(event.from))?.createdAt ?? null;
}

// reopenedSince diz se o bug voltou a precisar de correção desde uma data.
export const reopenedSince = (bug: BugRecord, since: Date | null): boolean =>
  bug.events.some((event) => isReopening(event) && inPeriod(event.createdAt, since));

const inPeriod = (at: Date, since: Date | null): boolean => since === null || at >= since;

// ReportData é a matéria-prima do relatório. Casos e execuções já chegam com os
// resultados do recorte; os bugs chegam todos, porque um bug antigo pode ter
// sido corrigido no período.
export interface ReportData {
  cases: CaseRecord[];
  executions: ExecutionPoint[];
  bugs: BugRecord[];
  versions: string[]; // da mais recente para a mais antiga
}

const noTag = [''];

// buildReport calcula o relatório do projeto. Os meses seguem o fuso do servidor.
export function buildReport(
  data: ReportData, filter: ReportFilter, now: Date,
): Omit<ProjectReport, 'project' | 'tags'> {
  const since = periodStart(filter.period, now);
  const modules = new RowSet<string, ModuleRow>((tag) => ({
    tag, cases: 0, covered: 0, results: emptyProgress(), bugs: 0, severe: 0, open: 0,
  }));
  const versions = new RowSet<string, VersionRow>((version) => ({
    version, executions: 0, results: emptyProgress(), found: 0, fixed: 0,
  }));
  const assignees = new RowSet<number, AssigneeRow>((userId) => ({
    userId, name: '', open: 0, fixed: 0, reopened: 0, fixTime: 0,
  }));
  const months = new RowSet<number, MonthPoint>((start) => ({ start: new Date(start), created: 0, fixed: 0 }));
  const month = (at: Date) => months.get(monthStart(at).getTime());
  const fixTimes = new Map<number, number[]>();
  let firstBug: Date | null = null;

  const report: Omit<ProjectReport, 'project' | 'tags'> = {
    filter,
    versions: data.versions,
    totalCases: 0,
    readyCases: 0,
    draftCases: 0,
    coveredCases: 0,
    executions: data.executions,
    openExecutions: 0,
    results: emptyProgress(),
    bugs: emptyBugSummary(),
    openBugs: 0,
    fixedBugs: 0,
    reopenedBugs: 0,
    fixTime: 0,
    bugsPerMonth: [],
    byModule: [],
    byVersion: [],
    byAssignee: [],
  };

  const hasTag = (tags: string[]) => !filter.tag || tags.includes(filter.tag);

  // Diz em quais linhas da tabela de módulos algo entra. Com filtro de tag, só
  // naquela: as outras mostrariam números pela metade.
  const rowTags = (tags: string[]) => {
    if (filter.tag) return [filter.tag];
    const found = moduleTags(tags);
    return found.length > 0 ? found : noTag;
  };

  for (const testCase of data.cases) {
    const covered = executedCount(testCase.results) > 0;
    // Caso arquivado saiu do conjunto, mas o resultado que teve no período
    // continua valendo.
    if (!hasTag(testCase.tags) || (testCase.archived && !covered)) continue;
    for (const tag of rowTags(testCase.tags)) {
      const row = modules.get(tag);
      row.results = addProgress(row.results, testCase.results);
      if (!testCase.archived) {
        row.cases++;
        if (covered) row.covered++;
      }
    }
    if (testCase.archived) continue;
    report.totalCases++;
    if (covered) report.coveredCases++;
    if (testCase.status === 'ready') report.readyCases++;
    if (testCase.status === 'draft') report.draftCases++;
  }

  for (const execution of data.executions) {
    report.results = addProgress(report.results, execution.progress);
    if (execution.open) report.openExecutions++;
    const row = versions.get(execution.build);
    row.executions++;
    row.results = addProgress(row.results, execution.progress);
  }

  for (const bug of data.bugs) {
    if (!hasTag(bug.tags)) continue;
    const fixedOn = fixedAt(bug);
    const fixed = fixedOn !== null && inPeriod(fixedOn, since);
    // "Corrigido na versão" olha para onde a correção saiu, não para onde o bug
    // apareceu, então vem antes do filtro de versão.
    if (fixed && (!filter.version || bug.fixedVersion === filter.version)) versions.get(bug.fixedVersion).fixed++;
    if (filter.version && bug.foundVersion !== filter.version) continue;
    if (firstBug === null || bug.createdAt < firstBug) firstBug = bug.createdAt;

    const created = inPeriod(bug.createdAt, since);
    const pending = isPending(bug.status);
    const reopened = reopenedSince(bug, since);
    if (created) {
      addToSummary(report.bugs, bug);
      month(bug.createdAt).created++;
      versions.get(bug.foundVersion).found++;
    }
    if (fixed) {
      report.fixedBugs++;
      month(fixedOn).fixed++;
    }
    if (pending) report.openBugs++;
    if (reopened) report.reopenedBugs++;

    if (created || pending) {
      for (const tag of rowTags(bug.tags)) {
        const row = modules.get(tag);
        if (created) row.bugs++;
        if (created && isSevere(bug.severity)) row.severe++;
        if (pending) row.open++;
      }
    }
    if (pending || fixed || reopened) {
      const row = assignees.get(bug.assigneeId ?? 0);
      row.name = bug.assigneeName;
      if (pending) row.open++;
      if (fixed) row.fixed++;
      if (reopened) row.reopened++;
      // Bug registrado já corrigido não tem tempo de correção a medir.
      if (fixed && fixedOn > bug.createdAt) {
        const times = fixTimes.get(row.userId) ?? [];
        times.push(fixedOn.getTime() - bug.createdAt.getTime());
        fixTimes.set(row.userId, times);
      }
    }
  }

  report.fixTime = median([...fixTimes.values()].flat());

  // Completa os meses sem registros com zero, para o gráfico não mentir sobre o
  // intervalo. Começa no primeiro bug quando ele é mais novo que o período:
  // antes disso não havia o que contar.
  if (months.rows.size > 0 && firstBug !== null) {
    let at = monthStart(firstBug);
    if (since !== null && at < since) at = since;
    for (; at <= now; at = new Date(at.getFullYear(), at.getMonth() + 1, 1)) {
      report.bugsPerMonth.push(months.get(at.getTime()));
    }
  }

  // Os módulos com mais bugs primeiro: é onde olhar. Sem tag fica no fim.
  report.byModule = [...modules.rows.values()].sort(
    (x, y) => Number(x.tag === '') - Number(y.tag === '') || y.bugs - x.bugs || compare(x.tag, y.tag),
  );
  report.byVersion = [...data.versions, ''].flatMap((version) => versions.rows.get(version) ?? []);

  // Ordem alfabética de propósito: a tabela serve para equilibrar a carga, não
  // para classificar pessoas.
  for (const row of assignees.rows.values()) row.fixTime = median(fixTimes.get(row.userId) ?? []);
  report.byAssignee = [...assignees.rows.values()].sort(
    (x, y) =>
      Number(x.userId === 0) - Number(y.userId === 0) ||
      compare(x.name.toLowerCase(), y.name.toLowerCase()) ||
      x.userId - y.userId,
  );
  return report;
}

// monthStart devolve o dia primeiro do mês de uma data, no fuso do servidor.
export const monthStart = (at: Date): Date => new Date(at.getFullYear(), at.getMonth(), 1);

export const compare = (a: string, b: string): number => (a < b ? -1 : a > b ? 1 : 0);

// RowSet acumula as linhas de uma tabela, criando cada uma no primeiro uso.
class RowSet<K, R> {
  rows = new Map<K, R>();
  private create: (key: K) => R;

  constructor(create: (key: K) => R) {
    this.create = create;
  }

  get(key: K): R {
    let row = this.rows.get(key);
    if (row === undefined) {
      row = this.create(key);
      this.rows.set(key, row);
    }
    return row;
  }
}

// median é o valor do meio. Ao contrário da média, um bug esquecido por meses
// não distorce o resultado.
function median(values: number[]): number {
  if (values.length === 0) return 0;
  const sorted = values.toSorted((a, b) => a - b);
  const middle = Math.trunc(sorted.length / 2);
  return sorted.length % 2 === 1 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2;
}

// ExecutionReport é o relatório de uma execução: o resumo e as falhas com os
// bugs ligados a elas.
export interface ExecutionReport {
  project: Project;
  run: Run;
  execution: Execution;
  results: Result[];
  failures: FailureWithBugs[];
  bugs: Bug[];
}

// FailureWithBugs é um caso que não passou, junto dos bugs registrados para ele
// naquela execução.
export interface FailureWithBugs {
  result: Result;
  bugs: Bug[];
}

// failures separa os resultados que não passaram, que é o que interessa em uma
// análise de execução.
export const failures = (results: Result[]): Result[] =>
  results.filter((result) => result.status === 'failed' || result.status === 'blocked');
