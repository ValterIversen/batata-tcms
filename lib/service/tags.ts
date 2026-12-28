import { moduleTags, ruleStatement, suggestedTag, suggestTags, type TagSuggestion, type TagUsage, type User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requirePermission, requireView, type App } from './app.ts';
import { projectRules } from './rules.ts';

// listTags é o registro de tags do projeto, em ordem alfabética.
export function listTags(app: App, actor: User, projectId: number): string[] {
  requireView(app, actor, projectId);
  return store.listTags(app.db, projectId);
}

// listCaseTags são as tags que os casos usam, para o filtro da tela.
export function listCaseTags(app: App, actor: User, projectId: number): string[] {
  requireView(app, actor, projectId);
  return store.listCaseTags(app.db, projectId);
}

// ruleHintLength é quanto do texto da regra acompanha a sugestão da tag dela.
const ruleHintLength = 120;

// tagSuggestions são as tags oferecidas em casos e bugs: primeiro as do registro do
// projeto, para todos usarem o mesmo nome, e depois as das regras de negócio da
// documentação, que se acham pelo código ou pelo texto.
export function tagSuggestions(app: App, actor: User, projectId: number): TagSuggestion[] {
  const suggestions = suggestTags(moduleTags(listTags(app, actor, projectId)));
  for (const rule of projectRules(app, projectId)) {
    const name = suggestedTag(rule);
    if (name) suggestions.push({ name, hint: shorten(ruleStatement(rule), ruleHintLength) });
  }
  return suggestions;
}

// shorten corta um texto longo e marca o corte com reticências.
export function shorten(text: string, limit: number): string {
  const chars = [...text];
  return chars.length > limit ? `${chars.slice(0, limit).join('').trim()}…` : text;
}

// tagUsage lista o registro de tags do projeto com o uso de cada uma.
export function tagUsage(app: App, actor: User, projectId: number): TagUsage[] {
  requireView(app, actor, projectId);
  return store.listTagUsage(app.db, projectId);
}

// deleteTag tira do registro uma tag que nada usa mais, como a que nasceu de um
// erro de digitação.
export function deleteTag(app: App, actor: User, projectId: number, name: string): void {
  requirePermission(app, actor, projectId, 'cases.manage');
  store.deleteTag(app.db, projectId, name);
}
