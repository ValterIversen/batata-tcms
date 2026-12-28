import type { DocPage, DocRule } from './docs.ts';

// ruleTagRe reconhece a tag de uma regra de negócio: o módulo, dois-pontos e o
// código da regra, como "cupom:rn-02".
const ruleTagRe = /^(.*[^\s:])\s*:\s*(rn|br)([-_ ]?)(\d+)$/;

// ruleTag monta a tag que liga um caso ou um bug a uma regra da documentação.
export const ruleTag = (module: string, ruleId: string): string => `${module}:${ruleId}`;

// parseRuleTag separa o módulo e a âncora da regra. O código vale escrito de
// qualquer jeito, como "RN 02", porque a âncora da página é sempre a mesma.
export function parseRuleTag(tag: string): { module: string; ruleId: string } | null {
  // Quase nenhuma tag tem dois-pontos, e o relatório passa por todas.
  if (!tag.includes(':')) return null;
  const match = ruleTagRe.exec(tag);
  if (!match) return null;
  return { module: match[1], ruleId: match[2] + (match[3] ? '-' : '') + match[4] };
}

// isRuleTag diz se a tag é de uma regra, e não de um módulo.
export const isRuleTag = (tag: string): boolean => parseRuleTag(tag) !== null;

// moduleTags devolve só as tags de módulo. As de regra detalham um módulo que já
// está na lista, então ficam fora dos filtros e das tabelas por módulo.
export const moduleTags = (tags: string[]): string[] => tags.filter((tag) => !isRuleTag(tag));

// ruleCodeRe acha o código no começo do texto de uma regra, com a pontuação que
// o separa do resto. O sinal de "-5%" não é pontuação.
const ruleCodeRe = /^(?:RN|BR)[-_ ]?\d+(?:[\s:.|)]|[–—-]\s)*/i;

// ruleStatement é o texto da regra sem o código, que a tela já mostra ao lado.
export const ruleStatement = (rule: Pick<DocRule, 'text'>): string => rule.text.replace(ruleCodeRe, '');

// PageRules são as regras de negócio do texto publicado de uma página.
export interface PageRules {
  page: DocPage;
  rules: DocRule[];
}

// CaseRef aponta para um caso em uma lista curta.
export interface CaseRef {
  id: number;
  seq: number;
  title: string;
}

// TagLinks são os casos ativos e os bugs em aberto que têm uma tag.
export interface TagLinks {
  cases: CaseRef[];
  bugs: number[];
}

// RuleCoverage é uma regra da documentação com os casos que a testam e os bugs
// em aberto que a contrariam.
export interface RuleCoverage extends DocRule {
  page: DocPage;
  // tags ligam um caso ou um bug à regra. A primeira é a que as telas sugerem.
  // Fica vazia quando a página não tem tag.
  tags: string[];
  // shared diz que a tag leva também à regra de outra página. O caso pode ser
  // daquela, então esta não conta como coberta.
  shared: boolean;
  cases: CaseRef[];
  openBugs: number;
}

// isCovered diz se ao menos um caso testa a regra.
export const isCovered = (rule: RuleCoverage): boolean => rule.cases.length > 0 && !rule.shared;

// suggestedTag é a tag que as telas sugerem para a regra, ou vazia quando não há.
export const suggestedTag = (rule: RuleCoverage): string => rule.tags[0] ?? '';

// tagRules dá a cada regra a tag que a identifica: a mais específica da página, a
// que menos páginas usam, com o código. Assim o cupom, que também é do checkout,
// fica com "cupom:rn-01", e "checkout:rn-01" é da página do checkout. As outras
// tags da página também valem, quando não levam a mais de uma regra.
export function tagRules(pages: PageRules[]): RuleCoverage[] {
  const usedBy = new Map<string, number>();
  for (const { page } of pages) {
    for (const module of page.tags) increment(usedBy, module);
  }

  const mains = new Map<string, number>();
  const owners = new Map<string, number>();
  const modules = pages.map(({ page, rules }) => {
    const sorted = page.tags.toSorted((a, b) => usedBy.get(a)! - usedBy.get(b)!);
    for (const rule of rules) {
      sorted.forEach((module, index) => {
        const tag = ruleTag(module, rule.id);
        increment(owners, tag);
        if (index === 0) increment(mains, tag);
      });
    }
    return sorted;
  });

  return pages.flatMap(({ page, rules }, i) =>
    rules.map((rule) => {
      const item: RuleCoverage = { ...rule, page, tags: [], shared: false, cases: [], openBugs: 0 };
      modules[i].forEach((module, index) => {
        const tag = ruleTag(module, rule.id);
        if (index === 0) {
          item.tags.push(tag);
          item.shared = (mains.get(tag) ?? 0) > 1;
        } else if (owners.get(tag) === 1) {
          item.tags.push(tag);
        }
      });
      return item;
    }),
  );
}

// linkRules preenche em cada regra os casos e os bugs das tags dela. O que tem
// duas das tags conta uma vez.
export function linkRules(rules: RuleCoverage[], links: Map<string, TagLinks>): void {
  for (const rule of rules) {
    const cases = new Map<number, CaseRef>();
    const bugs = new Set<number>();
    for (const tag of rule.tags) {
      for (const ref of links.get(tag)?.cases ?? []) cases.set(ref.id, ref);
      for (const id of links.get(tag)?.bugs ?? []) bugs.add(id);
    }
    rule.cases = [...cases.values()].sort((a, b) => a.seq - b.seq);
    rule.openBugs = bugs.size;
  }
}

// UnknownRule é uma tag de regra que não leva a nenhuma: a regra saiu do texto,
// mudou de número ou a tag foi escrita errada.
export interface UnknownRule {
  tag: string;
  cases: CaseRef[];
}

// unknownRules lista as tags de regra usadas em casos ativos que nenhuma regra
// reconhece, em ordem alfabética.
export function unknownRules(rules: RuleCoverage[], links: Map<string, TagLinks>): UnknownRule[] {
  const known = new Set(rules.flatMap((rule) => rule.tags));
  return [...links]
    .filter(([tag, link]) => !known.has(tag) && link.cases.length > 0)
    .map(([tag, link]) => ({ tag, cases: link.cases }))
    .sort((a, b) => (a.tag < b.tag ? -1 : a.tag > b.tag ? 1 : 0));
}

// countCovered conta as regras com caso de teste.
export const countCovered = (rules: RuleCoverage[]): number => rules.filter(isCovered).length;

// RelatedDocs é o que a documentação diz sobre um caso ou um bug: as páginas do
// módulo e as regras que ele cita.
export interface RelatedDocs {
  pages: DocPage[];
  rules: RuleCoverage[];
}

function increment(counts: Map<string, number>, key: string): void {
  counts.set(key, (counts.get(key) ?? 0) + 1);
}
