import { fold, invalid, suitePath, ValidationError, type Priority, type User } from '../domain/index.ts';
import { requirePermission, type App } from './app.ts';
import { CaseLookup, createCases, type CaseDraft } from './casedrafts.ts';
import { readTestLink, type TestLinkNotes } from './testlink.ts';

// maxSheetBytes é o tamanho máximo do arquivo importado.
export const maxSheetBytes = 5 * 1024 * 1024;
// maxSheetCases mantém a prévia e a importação dentro de um tempo razoável.
export const maxSheetCases = 5000;

// sheetColumns traduz o cabeçalho da planilha, já sem acento e em minúsculas, para
// o campo do caso.
const sheetColumns = new Map(Object.entries({
  title: ['titulo', 'title', 'nome', 'name', 'caso de teste', 'test case'],
  suite: ['suite', 'pasta', 'folder', 'section'],
  description: ['descricao', 'description', 'objetivo', 'summary'],
  preconditions: ['pre-condicoes', 'precondicoes', 'pre-requisitos', 'preconditions'],
  test_data: ['dados de teste', 'dados', 'test data'],
  priority: ['prioridade', 'importancia', 'priority', 'importance'],
  type: ['tipo', 'type'],
  automated: ['automatizado', 'automated'],
  tags: ['tags', 'modulo', 'module'],
  accounts: ['contas de teste', 'contas', 'test accounts', 'accounts'],
  steps: ['passos', 'passo', 'acao', 'steps', 'step', 'action'],
  expected: ['resultado esperado', 'resultados esperados', 'esperado', 'expected result', 'expected results', 'expected'],
}).flatMap(([field, names]) => names.map((name): [string, string] => [name, field])));

const sheetPriorities = new Map<string, Priority>([
  ['', 'medium'], ['baixa', 'low'], ['media', 'medium'], ['alta', 'high'], ['critica', 'critical'],
  ['low', 'low'], ['medium', 'medium'], ['high', 'high'], ['critical', 'critical'],
]);

const sheetBooleans = new Map<string, boolean>([
  ...['', 'nao', 'n', 'no', 'false', 'falso', '0', 'manual'].map((word): [string, boolean] => [word, false]),
  ...['sim', 's', 'yes', 'y', 'true', 'verdadeiro', '1', 'x', 'automatizado', 'automated'].map((word): [string, boolean] => [word, true]),
]);

// SheetCase é um caso lido da planilha.
export interface SheetCase extends CaseDraft {
  // line é a linha da planilha em que o caso começa, como no Excel: uma quebra
  // dentro da célula não conta.
  line: number;
  // existing marca o título que já está na suíte, que não será criado de novo.
  existing: boolean;
}

// SheetProblem é algo que impede a importação, com a linha para corrigir.
export interface SheetProblem {
  line: number;
  field: string;
  key: string;
}

// CaseSheet é a prévia da importação.
export interface CaseSheet {
  cases: SheetCase[];
  // newSuites são as suítes que a importação vai criar.
  newSuites: string[];
  // ignored são as colunas que não dizem respeito a nenhum campo.
  ignored: string[];
  problems: SheetProblem[];
  // testLink só vem quando o arquivo é dele.
  testLink: TestLinkNotes | null;
}

export const emptySheet = (): CaseSheet => ({ cases: [], newSuites: [], ignored: [], problems: [], testLink: null });

// newCases é quantos casos a importação vai criar.
export const newCases = (sheet: CaseSheet): number => sheet.cases.filter((row) => !row.existing).length;

// previewCaseSheet lê a planilha e diz o que a importação faria, sem gravar nada.
// Casos sem suíte vão para defaultSuite.
export function previewCaseSheet(app: App, actor: User, projectId: number, content: Uint8Array, defaultSuite: string): CaseSheet {
  requirePermission(app, actor, projectId, 'cases.manage');
  const sheet = readCaseSheet(content);
  const lookup = new CaseLookup(app, projectId);
  const seen = new Set<string>();
  const created = new Set<string>();
  for (const row of sheet.cases) {
    if (row.suite.length === 0) row.suite = [defaultSuite];
    try {
      lookup.resolve(row);
    } catch (error) {
      if (!(error instanceof ValidationError)) throw error;
      for (const [field, key] of Object.entries(error.fields)) sheet.problems.push({ line: row.line, field, key });
    }

    const path = row.suite.join(' / ');
    const suite = path.toLowerCase();
    const title = row.title.trim().toLowerCase();
    const suiteId = lookup.suiteId(row.suite);
    if (suiteId) {
      row.existing = lookup.titlesIn(suiteId).has(title);
    } else if (!created.has(suite)) {
      created.add(suite);
      sheet.newSuites.push(path);
    }
    // Repetido dentro do próprio arquivo também conta como existente.
    const place = `${suite}\n${title}`;
    row.existing ||= seen.has(place);
    seen.add(place);
  }
  sheet.problems.sort((a, b) => a.line - b.line || (a.field < b.field ? -1 : a.field > b.field ? 1 : 0));
  return sheet;
}

// importCaseSheet cria os casos da planilha em rascunho e devolve quantos entraram.
// Com algum problema na planilha, nada entra.
export function importCaseSheet(app: App, actor: User, projectId: number, content: Uint8Array, defaultSuite: string): number {
  const sheet = previewCaseSheet(app, actor, projectId, content, defaultSuite);
  if (sheet.problems.length > 0) throw invalid('file', 'err.sheet_problems');
  return createCases(app, actor, projectId, sheet.cases).filter((result) => !result.existing).length;
}

// readCaseSheet entende o arquivo sem consultar o banco. Uma planilha nunca começa
// com "<": aí é o XML do TestLink.
export function readCaseSheet(content: Uint8Array): CaseSheet {
  if (content.length > maxSheetBytes) throw invalid('file', 'err.sheet_too_large');
  const text = decodeSheet(content);
  return text.trimStart().startsWith('<') ? readTestLink(text) : readCsv(text);
}

type Cells = Partial<Record<string, string>>;

function readCsv(text: string): CaseSheet {
  const sheet = emptySheet();
  let fields: string[] | null = null;
  let line = 0;
  for (const record of csvRecords(text, sheetSeparator(text))) {
    line++;
    if (!fields) {
      if (record.length === 1 && !record[0].trim()) continue;
      fields = record.map((name) => sheetColumns.get(foldHeader(name)) ?? '');
      sheet.ignored = record.filter((name, i) => !fields![i] && name.trim()).map((name) => name.trim());
      if (!fields.includes('title')) throw invalid('file', 'err.sheet_no_title');
      continue;
    }
    const cells: Cells = {};
    record.forEach((value, i) => {
      if (fields![i] && value.trim()) cells[fields![i]] = value.trim();
    });
    if (Object.keys(cells).length === 0) continue;

    let row = sheet.cases.at(-1);
    if (!row || !continues(row, cells)) {
      if (sheet.cases.length === maxSheetCases) throw invalid('file', 'err.sheet_too_many');
      row = newCase(sheet, line, cells);
      sheet.cases.push(row);
    }
    addSteps(sheet, row, line, cells);
  }
  if (!fields) throw invalid('file', 'err.sheet_unreadable');
  if (sheet.cases.length === 0) throw invalid('file', 'err.sheet_empty');
  return sheet;
}

// csvRecords separa as linhas e as células. Aspas fora do lugar valem como texto,
// porque muita planilha é editada à mão.
function* csvRecords(text: string, separator: string): Generator<string[]> {
  let record: string[] = [];
  let at = 0;
  while (at < text.length) {
    let cell = '';
    if (text[at] === '"') {
      at++;
      for (;;) {
        const quote = text.indexOf('"', at);
        if (quote < 0) {
          cell += text.slice(at);
          at = text.length;
          break;
        }
        cell += text.slice(at, quote);
        at = quote + 1;
        const next = text[at];
        if (next === undefined || next === separator || next === '\n') break;
        cell += '"';
        if (next === '"') at++;
      }
    } else {
      const start = at;
      while (at < text.length && text[at] !== separator && text[at] !== '\n') at++;
      cell = text.slice(start, at);
    }
    record.push(cell);
    if (text[at] === separator) {
      at++;
      // Um separador no fim do arquivo abre uma última célula, vazia.
      if (at < text.length) continue;
      record.push('');
    } else {
      at++;
    }
    yield record;
    record = [];
  }
}

function newCase(sheet: CaseSheet, line: number, cells: Cells): SheetCase {
  const priority = sheetPriorities.get(foldCell(cells.priority));
  if (!priority) sheet.problems.push({ line, field: 'priority', key: 'err.sheet_option' });
  const automated = sheetBooleans.get(foldCell(cells.automated));
  if (automated === undefined) sheet.problems.push({ line, field: 'automated', key: 'err.sheet_option' });
  return {
    line,
    existing: false,
    title: cells.title ?? '',
    description: cells.description,
    preconditions: cells.preconditions,
    testData: cells.test_data,
    priority: priority ?? 'medium',
    automated: automated ?? false,
    tags: (cells.tags ?? '').replace(/[;\n]/g, ','),
    suite: suitePath(cells.suite ?? ''),
    type: cells.type,
    accounts: (cells.accounts ?? '').split(/[,;\n]/).map((name) => name.trim()).filter(Boolean),
    steps: [],
  };
}

const sameText = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase();

// continues diz se a linha é mais um passo do caso de cima: ou vem sem título, ou
// repete o título, como fazem algumas ferramentas ao exportar.
function continues(row: SheetCase, cells: Cells): boolean {
  if (!cells.title) return true;
  return sameText(cells.title, row.title)
    && (!cells.suite || sameText(suitePath(cells.suite).join('\n'), row.suite.join('\n')));
}

// addSteps junta os passos de uma linha aos do caso.
function addSteps(sheet: CaseSheet, row: SheetCase, line: number, cells: Cells): void {
  const actions = splitSteps(cells.steps, false);
  // Com as ações numeradas, o primeiro resultado pode ser o do passo 2.
  const { steps, matched } = pairSteps(actions, splitSteps(cells.expected, actions[0]?.number > 0));
  if (!matched) sheet.problems.push({ line, field: 'expected', key: 'err.sheet_steps' });
  row.steps.push(...steps);
}

// SheetStep é um passo da célula, com o número que veio escrito, ou zero.
interface SheetStep {
  number: number;
  text: string;
}

// splitSteps separa os passos de uma célula, um por linha. Se eles estiverem
// numerados, uma linha sem número continua o passo de cima. Sem saber se a lista é
// numerada, ela só conta como tal se começar do 1: "3. andar" também é texto.
function splitSteps(cell = '', numbered: boolean): SheetStep[] {
  const steps: SheetStep[] = [];
  for (const raw of cell.split('\n')) {
    const line = raw.trim();
    if (!line) continue;
    const match = /^(\d{1,3})\s*[.)\-:]\s*(.*)$/.exec(line);
    if (match && (numbered || (steps.length === 0 && match[1] === '1'))) {
      numbered = true;
      steps.push({ number: Number(match[1]), text: match[2] });
    } else if (numbered && steps.length > 0) {
      steps.at(-1)!.text += `\n${line}`;
    } else {
      steps.push({ number: 0, text: line });
    }
  }
  return steps;
}

// pairSteps casa cada ação com o seu resultado: pelo número, pela ordem quando as
// quantidades batem, ou no último passo quando há um resultado só.
function pairSteps(actions: SheetStep[], results: SheetStep[]): { steps: { action: string; expected: string }[]; matched: boolean } {
  const steps = actions.map(({ text }) => ({ action: text, expected: '' }));
  if (results.length === 0) return { steps, matched: true };
  if (steps.length === 0) return { steps, matched: false };
  if (results.length === steps.length) {
    results.forEach(({ text }, i) => { steps[i].expected = text; });
    return { steps, matched: true };
  }
  if (results.length === 1 && results[0].number === 0) {
    steps.at(-1)!.expected = results[0].text;
    return { steps, matched: true };
  }
  for (const { number, text } of results) {
    const i = actions.findIndex((action) => action.number !== 0 && action.number === number);
    if (i < 0) return { steps, matched: false };
    steps[i].expected = text;
  }
  return { steps, matched: true };
}

// sheetSeparator descobre o separador pelo cabeçalho: o Excel em português usa
// ponto e vírgula.
function sheetSeparator(text: string): string {
  const header = text.split('\n', 1)[0];
  const count = (separator: string) => header.split(separator).length;
  return [',', ';', '\t'].reduce((best, separator) => (count(separator) > count(best) ? separator : best));
}

// decodeSheet devolve o texto em UTF-8. O Excel em português ainda salva CSV na
// codificação antiga do Windows.
export function decodeSheet(content: Uint8Array): string {
  let text = new TextDecoder().decode(content);
  if (!mostlyUtf8(text)) text = new TextDecoder('windows-1252').decode(content);
  return text.replaceAll('\r\n', '\n');
}

// mostlyUtf8 aceita um byte estragado no meio de um arquivo em UTF-8: sem isso, ele
// faria todos os acentos do arquivo saírem errados. Na codificação do Windows quase
// nenhum acento forma um caractere válido.
function mostlyUtf8(text: string): boolean {
  const broken = text.match(/\ufffd/g)?.length ?? 0;
  return broken === 0 || (text.match(/[^\u0000-\u007f\ufffd]/gu)?.length ?? 0) > broken;
}

// foldCell compara o que foi escrito à mão: sem acento, sem maiúsculas e sem espaço
// sobrando.
const foldCell = (value = ''): string => fold(value.trim());

// foldHeader ignora também o que costuma enfeitar um cabeçalho, como "Título *" e
// "test_data".
const foldHeader = (name: string): string => foldCell(name).replaceAll('_', ' ').replace(/^[*: ]+|[*: ]+$/g, '');
