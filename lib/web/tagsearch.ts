import type { TagSuggestion } from '../domain/tags.ts';

const limit = 8;

// "cartao" acha "cartão": é justamente a grafia diferente que cria tag repetida.
const plain = (text: string): string => text.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().trim();

// tokenAt é o trecho entre vírgulas onde o cursor está.
export function tokenAt(value: string, caret: number): { start: number; end: number; text: string } {
  const start = caret === 0 ? 0 : value.lastIndexOf(',', caret - 1) + 1;
  const comma = value.indexOf(',', caret);
  const end = comma < 0 ? value.length : comma;
  return { start, end, text: value.slice(start, end).trim() };
}

// matchTags acha as sugestões para o que está sendo digitado, sem as que já estão no
// campo. Quem começa pelo texto vem antes de quem só contém.
export function matchTags(suggestions: TagSuggestion[], value: string, caret: number): TagSuggestion[] {
  const { start, end, text } = tokenAt(value, caret);
  const used = `${value.slice(0, start)},${value.slice(end)}`.split(',').map((tag) => tag.trim().toLowerCase());
  const query = plain(text);
  const free = suggestions.filter(({ name }) => !used.includes(name));
  const starts = ({ name }: TagSuggestion) => plain(name).startsWith(query);
  return [
    ...free.filter(starts),
    ...free.filter((tag) => !starts(tag) && plain(`${tag.name} ${tag.hint ?? ''}`).includes(query)),
  ].slice(0, limit);
}
