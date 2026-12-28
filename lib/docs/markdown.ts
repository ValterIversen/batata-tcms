import MarkdownIt from 'markdown-it';

type Token = ReturnType<InstanceType<typeof MarkdownIt>['parse']>[number];

// markdown usa o Markdown do GitHub, com tabela e lista de tarefas. HTML escrito
// no meio do texto não passa: a página é lida por outras pessoas do projeto. O
// markdown-it também recusa links "javascript:".
export const markdown = new MarkdownIt({ html: false, linkify: true, breaks: true });

// Só vira link o que tem cara de endereço: "cupom.pt" no meio da frase não tem.
markdown.linkify.set({ fuzzyLink: false }).add('www.', {
  validate: (text, pos) => /^[^\s<>()]+\.[a-z]{2,}[^\s<>()]*/i.exec(text.slice(pos))?.[0].replace(/[.,;:!?'"]+$/, '').length ?? 0,
  normalize: (match) => {
    match.url = `http://${match.url}`;
  },
});

// A lista de tarefas: "- [x] feito" vira uma caixa marcada, só para leitura.
markdown.core.ruler.after('inline', 'tasks', (state) => {
  state.tokens.forEach((token, i) => {
    if (token.type !== 'inline' || state.tokens[i - 2]?.type !== 'list_item_open') return;
    const first = token.children?.[0];
    const task = first?.type === 'text' ? /^\[([ xX])\]\s/.exec(first.content) : null;
    if (!first || !task) return;
    first.content = first.content.slice(3);
    const box = new state.Token('html_inline', '', 0);
    box.content = `<input type="checkbox" disabled${task[1] === ' ' ? '' : ' checked'}>`;
    token.children!.unshift(box);
  });
});

// Node é um elemento do texto com o que está dentro dele.
export interface Node {
  type: string;
  token: Token;
  level: number;
  children: Node[];
}

// parseTree lê o texto e monta a árvore dos elementos. tokens é o que o renderer
// espera: mexer no token de um nó muda o HTML.
export function parseTree(source: string): { tokens: Token[]; nodes: Node[] } {
  const tokens = markdown.parse(source, {});
  return { tokens, nodes: treeOf(tokens) };
}

function treeOf(tokens: Token[]): Node[] {
  const root: Node[] = [];
  const open = [root];
  for (const token of tokens) {
    if (token.nesting === -1) {
      open.pop();
      continue;
    }
    const node: Node = {
      type: token.type.replace(/_open$/, ''),
      token,
      level: Number(/^h([1-6])$/.exec(token.tag)?.[1] ?? 0),
      children: token.children ? treeOf(token.children) : [],
    };
    open.at(-1)!.push(node);
    if (token.nesting === 1) open.push(node.children);
  }
  return root;
}

// walk percorre a árvore na ordem do texto. Quando visit devolve false, o que
// está dentro do nó é pulado.
export function walk(nodes: Node[], visit: (node: Node, parent: Node | null) => boolean | void, parent: Node | null = null): void {
  for (const node of nodes) {
    if (visit(node, parent) !== false) walk(node.children, visit, node);
  }
}

const inlineTypes = new Set(['inline', 'text', 'code_inline', 'softbreak', 'hardbreak', 'link', 'strong', 'em', 's', 'image', 'html_inline', 'text_special']);

// textOf junta o texto de um nó, sem a formatação. Com blocks, um espaço separa
// os blocos de dentro, como os parágrafos de um item.
export function textOf(node: Node, blocks = false): string {
  let out = '';
  walk([node], (child) => {
    if (blocks && child !== node && !inlineTypes.has(child.type)) out += ' ';
    if (child.type === 'text' || child.type === 'code_inline' || child.type === 'text_special') out += child.token.content;
    else if (child.type === 'softbreak' || (blocks && child.type === 'hardbreak')) out += ' ';
  });
  return out;
}

// ruleRe reconhece o código de uma regra no começo do texto: RN-03 em português,
// BR-03 em inglês.
export const ruleRe = /^(?:RN|BR)[-_ ]?(\d+)\b/i;
