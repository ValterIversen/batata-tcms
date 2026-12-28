import { decodeHTML } from 'entities';
import { SaxesParser } from 'saxes';

import { cleanSteps, invalid, type Priority } from '../domain/index.ts';
import { imageMark, plainText } from '../htmltext.ts';
import { maxSuiteDepth, type CaseDraft } from './casedrafts.ts';
import { emptySheet, maxSheetCases, type CaseSheet } from './sheets.ts';

// LeftOut é o que há no arquivo e não tem lugar aqui.
export type LeftOut = 'attachments' | 'images' | 'suites' | 'relations' | 'platforms' | 'duration';

// TestLinkNotes diz o que não chega igual do TestLink, para a prévia avisar.
export interface TestLinkNotes {
  // noSteps são os casos sem passos, que entram com o título no lugar deles.
  noSteps: number;
  // obsolete são os casos que o TestLink marca como obsoletos. Ficam de fora.
  obsolete: number;
  // noKeywords avisa que nenhum caso trouxe palavra-chave: o TestLink só as exporta
  // quando a pessoa pede.
  noKeywords: boolean;
  leftOut: LeftOut[];
}

// O TestLink grava a importância, a execução e a situação como números.
const automated = '2';
const obsolete = '5';
const importance: Partial<Record<string, Priority>> = { 1: 'low', 2: 'medium', 3: 'high' };

// Element é um elemento lido por inteiro, com o texto que está direto nele.
interface Element {
  name: string;
  attributes: Record<string, string>;
  text: string;
  children: Element[];
}

const childrenOf = (element: Element | undefined, name: string): Element[] =>
  element?.children.filter((child) => child.name === name) ?? [];
const childOf = (element: Element, name: string): Element | undefined => childrenOf(element, name).at(-1);
const textIn = (element: Element, name: string): string => childOf(element, name)?.text ?? '';

const oneLine = (text = ''): string => text.split(/\s+/).filter(Boolean).join(' ');

// captured são os elementos lidos por inteiro. O resto do arquivo só importa pela
// árvore de suítes.
const captured = new Set(['testcase', 'details', 'value', 'attachments', 'relation']);

// readTestLink entende o XML exportado pelo TestLink: a árvore de suítes ou só os
// casos de uma delas.
export function readTestLink(text: string): CaseSheet {
  const reader = new Reader();
  // O texto já está em UTF-8, seja qual for a codificação que o arquivo declara. O
  // TestLink exporta caracteres que o XML não aceita quando alguém colou um texto do
  // Word, e usa os nomes de caracteres do HTML.
  const clean = text
    .replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/g, '')
    .replace(/&(?!(?:amp|lt|gt|quot|apos);)[a-z][a-z0-9]*;/gi, (name) => {
      const value = decodeHTML(name);
      return value === name ? name : [...value].map((char) => `&#${char.codePointAt(0)};`).join('');
    });
  const start = clean.length - clean.trimStart().length;
  const skipped = clean.slice(0, start).split('\n').length - 1;

  const parser = new SaxesParser();
  parser.on('error', () => { throw invalid('file', 'err.testlink_unreadable'); });
  parser.on('opentag', ({ name, attributes }) => reader.open(name, attributes, parser.line + skipped));
  parser.on('text', (value) => reader.write(value));
  parser.on('cdata', (value) => reader.write(value));
  parser.on('closetag', ({ name }) => reader.close(name));
  parser.write(clean.slice(start)).close();
  return reader.finish();
}

// Reader monta os casos enquanto o arquivo passa.
class Reader {
  private notes: TestLinkNotes = { noSteps: 0, obsolete: 0, noKeywords: true, leftOut: [] };
  private sheet: CaseSheet = { ...emptySheet(), testLink: this.notes };
  private suites: string[] = [];
  private titles = new Map<string, number>();
  // stack são os elementos abertos dentro do que está sendo lido por inteiro.
  private stack: Element[] = [];
  private line = 0;

  open(name: string, attributes: Record<string, string>, line: number): void {
    if (this.stack.length > 0 || captured.has(name)) {
      const element = { name, attributes, text: '', children: [] };
      this.stack.at(-1)?.children.push(element);
      if (this.stack.length === 0) this.line = line;
      this.stack.push(element);
    } else if (name === 'testsuite') {
      this.suites.push(oneLine(attributes.name));
      if (this.suites.length > maxSuiteDepth) throw invalid('file', 'err.suite_depth');
    } else if (name === 'keyword') {
      this.leaveOut('suites');
    }
  }

  write(text: string): void {
    const element = this.stack.at(-1);
    if (element) element.text += text;
  }

  close(name: string): void {
    const element = this.stack.pop();
    if (!element) {
      if (name === 'testsuite') this.suites.pop();
    } else if (this.stack.length === 0) {
      this.take(element);
    }
  }

  finish(): CaseSheet {
    if (this.sheet.cases.length === 0 && this.notes.obsolete === 0) throw invalid('file', 'err.testlink_empty');
    return this.sheet;
  }

  private leaveOut(what: LeftOut): void {
    if (!this.notes.leftOut.includes(what)) this.notes.leftOut.push(what);
  }

  private take(element: Element): void {
    switch (element.name) {
      case 'details':
      case 'value':
        // Descrição e campos personalizados da própria suíte.
        if (plainText(element.text).text) this.leaveOut('suites');
        break;
      case 'attachments':
        this.leaveOut('attachments');
        break;
      case 'relation':
        this.leaveOut('relations');
        break;
      case 'testcase':
        this.takeCase(element);
        break;
    }
  }

  private takeCase(element: Element): void {
    // Só o resultado de testes automatizados, o JUnit, tem estes atributos. Ele usa os
    // mesmos nomes de elemento.
    if (element.attributes.classname || element.attributes.time) throw invalid('file', 'err.testlink_empty');
    if (textIn(element, 'status').trim() === obsolete) {
      this.notes.obsolete++;
      return;
    }
    if (this.sheet.cases.length === maxSheetCases) throw invalid('file', 'err.sheet_too_many');

    const draft = this.draft(element);
    // O TestLink deixa repetir o título na mesma suíte. Aqui o segundo passaria por um
    // caso que já existe, então ganha o próximo número livre.
    const count = (title: string) => this.titles.get(place(title)) ?? 0;
    const place = (title: string) => [...draft.suite, title].join('\n').toLowerCase();
    const { title } = draft;
    for (let n = count(title) + 1; count(draft.title) > 0; n++) {
      draft.title = `${title} (${n})`;
      this.titles.set(place(title), n);
    }
    this.titles.set(place(draft.title), count(draft.title) + 1);
    this.sheet.cases.push({ ...draft, line: this.line, existing: false });
  }

  // text converte um campo do editor do TestLink, que aponta para um anexo no meio do
  // texto com uma marca própria.
  private text(raw: string): string {
    const marked = raw.replace(/\[tlInlineImage\][^[]*\[\/tlInlineImage\]/g, imageMark);
    const { text, images } = plainText(marked);
    if (images || marked !== raw) this.leaveOut('images');
    return text;
  }

  // draft converte o caso, anotando o que fica para trás.
  private draft(element: Element): CaseDraft {
    const title = oneLine(element.attributes.name);
    const description = this.description(element);
    const preconditions = this.text(textIn(element, 'preconditions'));
    const keywords = childrenOf(childOf(element, 'keywords'), 'keyword');
    if (keywords.length > 0) this.notes.noKeywords = false;

    const steps = childrenOf(childOf(element, 'steps'), 'step')
      .map((step) => ({ action: this.text(textIn(step, 'actions')), expected: this.text(textIn(step, 'expectedresults')) }));
    // O formato antigo, de antes de os passos serem separados, tem um texto só.
    steps.push({ action: this.text(textIn(element, 'steps')), expected: this.text(textIn(element, 'expectedresults')) });
    let cleaned: CaseDraft['steps'] = cleanSteps(steps);
    if (cleaned.length === 0) {
      cleaned = [{ action: title, expected: '' }];
      this.notes.noSteps++;
    }

    if (childrenOf(childOf(element, 'attachments'), 'attachment').length > 0) this.leaveOut('attachments');
    if (childOf(element, 'relation')) this.leaveOut('relations');
    if (childrenOf(childOf(element, 'platforms'), 'platform').length > 0) this.leaveOut('platforms');
    if (textIn(element, 'estimated_exec_duration').trim()) this.leaveOut('duration');
    return {
      title,
      description,
      preconditions,
      priority: importance[textIn(element, 'importance').trim()] ?? 'medium',
      automated: (textIn(element, 'execution_type') || textIn(element, 'executiontype')).trim() === automated,
      tags: keywords.map((keyword) => oneLine(keyword.attributes.name)).join(','),
      // A raiz do projeto é uma suíte sem nome.
      suite: this.suites.filter(Boolean),
      steps: cleaned,
    };
  }

  // description junta ao resumo o que não tem campo próprio aqui: os campos
  // personalizados, os requisitos e o número que o caso tinha no TestLink, com o qual
  // outros sistemas ainda se referem a ele.
  private description(element: Element): string {
    const extra: string[] = [];
    for (const field of childrenOf(childOf(element, 'custom_fields'), 'custom_field')) {
      const value = this.text(textIn(field, 'value'));
      if (value) extra.push(`${oneLine(textIn(field, 'name'))}: ${value}`);
    }
    for (const requirement of childrenOf(childOf(element, 'requirements'), 'requirement')) {
      extra.push([textIn(requirement, 'doc_id'), textIn(requirement, 'title')].map(oneLine).filter(Boolean).join(': '));
    }
    const id = oneLine(textIn(element, 'fullexternalid')) || oneLine(textIn(element, 'externalid'));
    if (id) extra.push(`TestLink: ${id}`);
    return `${this.text(textIn(element, 'summary'))}\n\n${extra.join('\n')}`.trim();
  }
}
