// LineKind é o que aconteceu com uma linha entre dois textos. "skipped" resume um
// trecho igual longe das mudanças.
export type LineKind = 'same' | 'added' | 'removed' | 'skipped';

// DiffLine é uma linha da comparação.
export interface DiffLine {
  kind: LineKind;
  text: string;
  // skipped é quantas linhas iguais o trecho resume.
  skipped: number;
}

// diffContext é quantas linhas iguais aparecem em volta de cada mudança.
const diffContext = 3;

// diffLimit barra a comparação fina de textos enormes, que pediria memória
// demais. Acima dele, o trecho aparece trocado por inteiro.
const diffLimit = 4_000_000;

// diff compara dois textos linha a linha. Sem mudança, devolve vazio.
export function diff(before: string, after: string): DiffLine[] {
  before = normalizeLines(before);
  after = normalizeLines(after);
  return before === after ? [] : collapse(diffLines(splitLines(before), splitLines(after)));
}

// normalizeLines tira o que não aparece na tela: o navegador manda as quebras
// como \r\n.
const normalizeLines = (value: string): string => value.replaceAll('\r\n', '\n').replace(/[\n ]+$/, '');

const splitLines = (value: string): string[] => (value === '' ? [] : value.split('\n'));

const mark = (kind: LineKind, texts: string[]): DiffLine[] => texts.map((text) => ({ kind, text, skipped: 0 }));

// diffLines acha a maior sequência em comum. O começo e o fim iguais saem antes:
// na maioria das edições, é quase o texto todo.
function diffLines(a: string[], b: string[]): DiffLine[] {
  let prefix = 0;
  while (prefix < a.length && prefix < b.length && a[prefix] === b[prefix]) prefix++;
  let suffix = 0;
  while (suffix < a.length - prefix && suffix < b.length - prefix && a[a.length - 1 - suffix] === b[b.length - 1 - suffix]) suffix++;
  return [
    ...mark('same', a.slice(0, prefix)),
    ...diffMiddle(a.slice(prefix, a.length - suffix), b.slice(prefix, b.length - suffix)),
    ...mark('same', a.slice(a.length - suffix)),
  ];
}

function diffMiddle(a: string[], b: string[]): DiffLine[] {
  if (a.length * b.length > diffLimit) return [...mark('removed', a), ...mark('added', b)];
  // common[i][j] é o tamanho do que há em comum entre a[i:] e b[j:].
  const common = Array.from({ length: a.length + 1 }, () => new Int32Array(b.length + 1));
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      common[i][j] = a[i] === b[j] ? common[i + 1][j + 1] + 1 : Math.max(common[i + 1][j], common[i][j + 1]);
    }
  }
  const lines: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      lines.push(...mark('same', [a[i]]));
      i++;
      j++;
    } else if (common[i + 1][j] >= common[i][j + 1]) {
      lines.push(...mark('removed', [a[i++]]));
    } else {
      lines.push(...mark('added', [b[j++]]));
    }
  }
  return [...lines, ...mark('removed', a.slice(i)), ...mark('added', b.slice(j))];
}

// collapse troca os trechos iguais longe das mudanças por um resumo.
function collapse(lines: DiffLine[]): DiffLine[] {
  const keep = new Set<number>();
  lines.forEach((line, i) => {
    if (line.kind === 'same') return;
    for (let near = i - diffContext; near <= i + diffContext; near++) keep.add(near);
  });
  const out: DiffLine[] = [];
  lines.forEach((line, i) => {
    if (keep.has(i)) {
      out.push(line);
      return;
    }
    const last = out.at(-1);
    if (last?.kind === 'skipped') last.skipped++;
    else out.push({ kind: 'skipped', text: '', skipped: 1 });
  });
  return out;
}
