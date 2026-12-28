import type { DocRule, DocRuleChange, DocRuleStep, DocVersion } from '../domain/index.ts';
import { parseTree, ruleRe, textOf, walk, type Node } from './markdown.ts';
import { slug } from './render.ts';

// findRules acha as regras de negócio do texto, na ordem em que aparecem. Vale o
// que a âncora da página também reconhece: um item de lista, uma linha de tabela,
// um parágrafo ou um título que começa pelo código, como "RN-03". Na regra escrita
// como título, o texto vai até o próximo título do mesmo nível. Um código repetido
// fica com a primeira regra, como a âncora.
export function findRules(source: string): DocRule[] {
  // Sem nenhum código no texto, não há por que ler o Markdown.
  if (!/(?:RN|BR)[-_ ]?\d/i.test(source)) return [];
  const { nodes } = parseTree(source);
  const rules = new Map<string, DocRule>();
  const add = (value: string): boolean => {
    const text = value.split(/\s+/).filter(Boolean).join(' ');
    const match = ruleRe.exec(text);
    if (!match) return false;
    const id = slug(match[0]);
    if (!rules.has(id)) rules.set(id, { id, code: id.toUpperCase(), number: Number(match[1]), text });
    return true;
  };
  walk(nodes, (node, parent) => {
    switch (node.type) {
      case 'list_item':
        // Os itens de dentro de uma regra são detalhes dela.
        return !add(textOf(node, true));
      case 'tr':
        // A linha inteira, como em "RN-04 | Frete grátis | Acima de R$ 200".
        if (ruleRe.test(textOf(node.children[0]).trim())) add(node.children.map((cell) => textOf(cell).trim()).join(' | '));
        return false;
      case 'paragraph':
        if (parent?.type !== 'list_item') add(textOf(node));
        return true;
      case 'heading':
        if (ruleRe.test(textOf(node).trim())) add(sectionText(node, parent?.children ?? nodes));
        return true;
      default:
        return true;
    }
  });
  return [...rules.values()];
}

// sectionText é o título com o que vem embaixo dele, até o próximo título do
// mesmo nível ou de um nível acima.
function sectionText(heading: Node, siblings: Node[]): string {
  const parts = [textOf(heading)];
  for (const next of siblings.slice(siblings.indexOf(heading) + 1)) {
    if (next.type === 'heading' && next.level <= heading.level) break;
    parts.push(textOf(next, true));
  }
  return parts.join(' ');
}

// ruleChanges compara as regras de dois textos: as que entraram e as que mudaram,
// na ordem do texto novo, e depois as que saíram.
export function ruleChanges(before: string, after: string): DocRuleChange[] {
  const old = new Map(findRules(before).map((rule) => [rule.id, rule]));
  const changes: DocRuleChange[] = [];
  for (const { id, code, text } of findRules(after)) {
    const previous = old.get(id);
    old.delete(id);
    if (!previous) changes.push({ id, code, kind: 'added', before: '', after: text });
    else if (previous.text !== text) changes.push({ id, code, kind: 'changed', before: previous.text, after: text });
  }
  for (const { id, code, text } of old.values()) changes.push({ id, code, kind: 'removed', before: text, after: '' });
  return changes;
}

// ruleHistory conta a história de uma regra: as versões em que ela entrou, mudou
// ou saiu, da mais nova para a mais antiga. As versões vêm como no histórico, da
// mais nova para a mais antiga.
export const ruleHistory = (versions: DocVersion[], id: string): DocRuleStep[] =>
  versions.flatMap((version, i) =>
    ruleChanges(versions[i + 1]?.body ?? '', version.body)
      .filter((change) => change.id === id)
      .map((change) => ({ version, change })));

// allRules junta as regras que já existiram na página, em qualquer versão, pela
// ordem do número. O texto é o da versão mais nova em que cada uma aparece.
export function allRules(versions: Pick<DocVersion, 'body'>[]): DocRule[] {
  const rules = new Map<string, DocRule>();
  for (const { body } of versions) {
    for (const rule of findRules(body)) if (!rules.has(rule.id)) rules.set(rule.id, rule);
  }
  return [...rules.values()].sort((a, b) => a.number - b.number || (a.id < b.id ? -1 : 1));
}
