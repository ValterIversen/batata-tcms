import { fold } from '../domain/index.ts';
import { markdown, parseTree, ruleRe, textOf, walk, type Node } from './markdown.ts';

// Heading é um título do texto, para o sumário da página.
export interface Heading {
  id: string;
  text: string;
  level: number;
}

// Page é o texto pronto para a tela.
export interface Page {
  html: string;
  headings: Heading[];
}

// render transforma o Markdown em HTML. Os títulos e as regras de negócio ganham
// âncora, então dá para mandar o link de uma regra (#rn-03).
export function render(source: string): Page {
  const { tokens, nodes } = parseTree(source);
  const headings: Heading[] = [];
  const used = new Set<string>();

  walk(nodes, (node) => {
    if (node.type !== 'heading') return;
    // Uma regra escrita como título fica só com o código, igual às das listas.
    const title = (node.children[0]?.token.content ?? '').replace(/^[*_ ]+|[*_ ]+$/g, '');
    const id = unique(used, slug(ruleRe.exec(title)?.[0] ?? title));
    node.token.attrSet('id', id);
    if (node.level === 2 || node.level === 3) headings.push({ id, text: textOf(node), level: node.level });
  });

  // A regra põe a âncora no item, parágrafo ou célula que começa pelo código.
  const markRule = (node: Node) => {
    const code = ruleRe.exec(textOf(node).trim())?.[0];
    if (!code || used.has(slug(code))) return;
    used.add(slug(code));
    node.token.attrSet('id', slug(code));
  };
  walk(nodes, (node, parent) => {
    if (['list_item', 'th', 'td'].includes(node.type)) markRule(node);
    // Dentro de uma lista, a âncora já é do item.
    else if (node.type === 'paragraph' && parent?.type !== 'list_item') markRule(node);
  });

  return { html: markdown.renderer.render(tokens, markdown.options, {}), headings };
}

function unique(used: Set<string>, id: string): string {
  id ||= 'secao';
  let candidate = id;
  for (let n = 2; used.has(candidate); n++) candidate = `${id}-${n}`;
  used.add(candidate);
  return candidate;
}

// clean prepara o texto que vai ser guardado. Quem cola um arquivo .md inteiro
// traz junto o cabeçalho e o título, que a página já mostra.
export function clean(title: string, body: string): string {
  body = body.replaceAll('\r\n', '\n').trim();
  if (body.startsWith('---\ntitle:')) {
    const end = body.indexOf('\n---\n');
    if (end >= 0) body = body.slice(end + 5).trim();
  }
  const [first] = body.split('\n', 1);
  return first.startsWith('# ') && slug(first) === slug(title) ? body.slice(first.length).trim() : body;
}

// slug prepara um texto para endereço e nome de arquivo: "Regras de negócio" vira
// "regras-de-negocio".
export const slug = (value: string): string => fold(value).replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
