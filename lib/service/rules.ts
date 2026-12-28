import { findRules } from '../docs/index.ts';
import {
  buildDocTree, flattenDocs, isPublished, isRuleTag, linkRules, tagRules, unknownRules,
  type DocPage, type RelatedDocs, type RuleCoverage, type UnknownRule, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requireView, type App } from './app.ts';

// projectRules são as regras do texto publicado de toda a documentação, na ordem das
// páginas, com a tag que liga um caso a cada uma.
export function projectRules(app: App, projectId: number): RuleCoverage[] {
  const pages = flattenDocs(buildDocTree(store.listDocs(app.db, projectId, { withBody: true })))
    .map(({ page }) => page)
    .filter(isPublished);
  return tagRules(pages.map((page) => ({ page: { ...page, body: '' }, rules: findRules(page.body) })));
}

// ruleCoverage diz quais regras da documentação têm caso de teste. Devolve também as
// tags de regra que os casos usam e que não levam a regra nenhuma.
export function ruleCoverage(app: App, actor: User, projectId: number): { rules: RuleCoverage[]; unknown: UnknownRule[] } {
  requireView(app, actor, projectId);
  const rules = projectRules(app, projectId);
  const links = store.listTagLinks(app.db, projectId, store.listTags(app.db, projectId).filter(isRuleTag));
  linkRules(rules, links);
  return { rules, unknown: unknownRules(rules, links) };
}

// docRules são as regras de uma página com os casos que testam cada uma.
export function docRules(app: App, actor: User, page: DocPage): RuleCoverage[] {
  requireView(app, actor, page.projectId);
  if (findRules(page.body).length === 0) return [];
  // As outras páginas entram na conta para achar a tag e os códigos repetidos.
  const rules = projectRules(app, page.projectId).filter((rule) => rule.page.id === page.id);
  linkRules(rules, store.listTagLinks(app.db, page.projectId, rules.flatMap((rule) => rule.tags)));
  return rules;
}

// docsForTags acha o que a documentação diz sobre um caso ou um bug: as páginas do
// módulo dele e as regras que ele cita.
export function docsForTags(app: App, actor: User, projectId: number, tags: string[]): RelatedDocs {
  requireView(app, actor, projectId);
  const pages = store.listDocsByTags(app.db, projectId, tags);
  // Os textos só fazem falta para achar uma regra.
  if (pages.length === 0 || !tags.some(isRuleTag)) return { pages, rules: [] };
  return { pages, rules: projectRules(app, projectId).filter((rule) => rule.tags.some((tag) => tags.includes(tag))) };
}
