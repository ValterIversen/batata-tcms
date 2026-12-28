import { decodeHTML, decodeHTMLAttribute } from 'entities';

// Troca HTML por texto simples, para aproveitar o que foi escrito no editor rico
// de outro sistema.

// imageMark marca no texto o lugar de uma imagem, que não vem junto.
export const imageMark = '[img]';

// maxIndent limita o recuo das listas aninhadas. Sem ele, um arquivo com listas
// demais umas dentro das outras viraria um texto de tamanho quadrático.
const maxIndent = 6;

const names = (list: string): Set<string> => new Set(list.split(/\s+/));

// blocks são os elementos que começam e terminam em uma linha própria.
const blocks = names(`address article aside blockquote caption center dd div dl dt fieldset figcaption figure \
footer form h1 h2 h3 h4 h5 h6 header hr li main nav ol p pre section table tbody tfoot thead tr ul`);
// inlines somem e deixam o texto no lugar.
const inlines = names(`a abbr acronym b big body br button cite code col colgroup del em font html i img input ins \
kbd label link mark meta option q s samp select small span strike strong sub sup td textarea th tt u var wbr`);
// hidden somem com o texto junto.
const hidden = names('head script style title');

const isKnown = (name: string): boolean => blocks.has(name) || inlines.has(name) || hidden.has(name);

// plainText devolve o texto com um bloco por linha, listas com marcador ou número
// e as células de uma tabela separadas por " | ". Diz também se havia imagens.
//
// Sem nenhum elemento conhecido, o texto não é HTML: as quebras de linha são de
// quem escreveu, e algo como "<usuario>" faz parte do que a pessoa quis dizer.
export function plainText(raw: string): { text: string; images: boolean } {
  raw = raw.replaceAll('\r\n', '\n');
  if (!hasTags(raw)) return { text: tidy(visible(decodeHTML(raw)).split('\n')), images: false };
  const writer = new Writer();
  for (const token of tokens(raw)) {
    if (token.kind === 'text') {
      writer.write(decodeHTML(token.source));
    } else if (hidden.has(token.name)) {
      writer.hidden = token.kind === 'start';
    } else if (!isKnown(token.name)) {
      // O Word deixa os seus próprios elementos, como <o:p>.
      if (!token.source.includes(':')) writer.write(token.source);
    } else if (token.kind === 'end') {
      writer.end(token.name);
    } else {
      writer.start(token);
    }
  }
  writer.block();
  return { text: tidy(writer.lines), images: writer.images };
}

function hasTags(raw: string): boolean {
  for (const [, name] of raw.matchAll(/<\/?([a-zA-Z][a-zA-Z0-9]*)/g)) {
    if (isKnown(name.toLowerCase())) return true;
  }
  return false;
}

interface Token {
  kind: 'text' | 'start' | 'end';
  name: string;
  source: string;
}

// tokens separa o texto dos elementos, sem montar uma árvore: o HTML que chega
// aqui costuma vir com elementos abertos e nunca fechados.
function* tokens(raw: string): Generator<Token> {
  let at = 0;
  let textStart = 0;
  while (at < raw.length) {
    const open = raw.indexOf('<', at);
    if (open < 0) break;
    const next = raw[open + 1] ?? '';
    const isTag = /[a-zA-Z]/.test(next) || (next === '/' && /[a-zA-Z]/.test(raw[open + 2] ?? ''));
    if (!isTag && next !== '!' && next !== '?') {
      at = open + 1;
      continue;
    }
    if (open > textStart) yield { kind: 'text', name: '', source: raw.slice(textStart, open) };
    if (!isTag) {
      const mark = raw.startsWith('<!--', open) ? '-->' : '>';
      const close = raw.indexOf(mark, open + 2);
      if (close < 0) return;
      at = textStart = close + mark.length;
      continue;
    }
    const close = tagEnd(raw, open);
    if (close < 0) return;
    const source = raw.slice(open, close + 1);
    const name = /^<\/?([^\s/>]+)/.exec(source)![1].toLowerCase();
    yield { kind: next === '/' ? 'end' : 'start', name, source };
    at = textStart = close + 1;
  }
  if (textStart < raw.length) yield { kind: 'text', name: '', source: raw.slice(textStart) };
}

// tagEnd acha o fim do elemento, pulando um ">" dentro do valor de um atributo.
function tagEnd(raw: string, open: number): number {
  let quote = '';
  for (let i = open + 1; i < raw.length; i++) {
    const char = raw[i];
    if (quote) {
      if (char === quote) quote = '';
    } else if ((char === '"' || char === "'") && /=\s*$/.test(raw.slice(Math.max(open, i - 8), i))) {
      quote = char;
    } else if (char === '>') {
      return i;
    }
  }
  return -1;
}

function attribute(source: string, name: string): string {
  for (const [, key, double, single, bare] of source.matchAll(/\s([^\s=>/]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/g)) {
    if (key.toLowerCase() === name) return decodeHTMLAttribute(double ?? single ?? bare ?? '').trim();
  }
  return '';
}

// visible troca por espaço comum o que ocupa lugar e tira o que não aparece,
// como o espaço de largura zero que os editores deixam para trás.
const visible = (text: string): string =>
  text.replace(/[\u200b\ufeff]/g, '').replace(/[^\S\n\t]/g, ' ').replace(/[\u0000-\u0008\u000e-\u001f\u007f-\u009f]/g, '');

// tidy junta as linhas sem espaço sobrando no fim e com no máximo uma em branco
// entre dois trechos.
function tidy(lines: string[]): string {
  const kept: string[] = [];
  for (const line of lines) {
    const trimmed = line.replace(/[ \t]+$/, '');
    if (trimmed === '' && !kept.at(-1)) continue;
    kept.push(trimmed);
  }
  return kept.join('\n').trim();
}

// Writer monta o texto enquanto os elementos passam.
class Writer {
  lines: string[] = [];
  images = false;
  hidden = false;
  private line = '';
  // space é um espaço visto e ainda não escrito: no fim da linha ele não vale.
  private space = false;
  private pre = false;
  // lists guarda o próximo número de cada lista aberta, ou zero sem número.
  private lists: number[] = [];
  private marker = '';
  // row diz que o texto é de uma linha de tabela, que não pode ser quebrada.
  private row = false;
  private cells = 0;
  private href = '';
  private link = '';

  start({ name, source }: Token): void {
    switch (name) {
      case 'br':
        this.newline();
        break;
      case 'ul':
        this.block();
        this.lists.push(0);
        break;
      case 'ol':
        this.block();
        this.lists.push(Math.max(1, parseInt(attribute(source, 'start'), 10) || 1));
        break;
      case 'li': {
        this.block();
        this.marker = '- ';
        const number = this.lists.at(-1);
        if (number) {
          this.marker = `${number}. `;
          this.lists[this.lists.length - 1]++;
        }
        break;
      }
      case 'tr':
        this.block();
        this.row = true;
        this.cells = 0;
        break;
      case 'td':
      case 'th':
        if (this.cells > 0) this.write(' | ');
        this.cells++;
        break;
      case 'pre':
        this.block();
        this.pre = true;
        break;
      case 'img':
        this.images = true;
        this.write(imageMark);
        break;
      case 'a':
        this.href = attribute(source, 'href');
        this.link = '';
        break;
      default:
        if (blocks.has(name)) this.block();
    }
  }

  end(name: string): void {
    switch (name) {
      case 'ul':
      case 'ol':
        this.block();
        this.lists.pop();
        break;
      case 'li':
        this.block();
        this.marker = '';
        break;
      case 'tr':
      case 'table':
        this.row = false;
        this.block();
        break;
      case 'pre':
        this.block();
        this.pre = false;
        break;
      case 'p':
        // Um parágrafo vazio é a linha em branco de quem apertou Enter duas vezes.
        if (this.line === '' && this.marker === '' && !this.row) this.lines.push('');
        this.block();
        break;
      case 'a': {
        const address = this.href;
        if (address.startsWith('http') && bareUrl(address) !== bareUrl(this.link)) this.write(` (${address})`);
        this.href = '';
        break;
      }
      default:
        if (blocks.has(name)) this.block();
    }
  }

  // write junta o texto à linha atual, com um espaço só entre as palavras.
  write(text: string): void {
    if (this.hidden) return;
    if (this.href) this.link += text;
    text = visible(text);
    if (this.pre) {
      text.split('\n').forEach((part, index) => {
        if (index > 0) this.newline();
        this.line += part;
      });
      return;
    }
    for (const part of text.split(/(\s+)/)) {
      if (part === '') continue;
      if (/^\s/.test(part)) {
        this.space = true;
        continue;
      }
      if (this.space && this.line) this.line += ' ';
      this.space = false;
      this.line += part;
    }
  }

  // block faz o que vem a seguir começar em uma linha nova.
  block(): void {
    if (this.row || this.line) this.newline();
  }

  // newline encerra a linha, mesmo vazia. Dentro de uma tabela ela vira um espaço.
  private newline(): void {
    if (this.row) {
      this.space = true;
      return;
    }
    let indent = '';
    if (this.lists.length > 0) {
      indent = '  '.repeat(Math.min(this.lists.length - 1, maxIndent));
      // A continuação de um item fica alinhada com o texto dele.
      if (!this.marker) indent += '  ';
    }
    if (this.line) {
      this.lines.push(indent + this.marker + this.line);
      this.marker = '';
    } else {
      this.lines.push('');
    }
    this.line = '';
    this.space = false;
  }
}

// bareUrl tira do endereço o que a pessoa costuma não escrever.
const bareUrl = (address: string): string =>
  address.trim().toLowerCase().replace(/^.*?:\/\//, '').replace(/^www\./, '').replace(/\/$/, '');
