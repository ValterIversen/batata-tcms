import type { Assignee } from '../domain/index.ts';

// withCurrent inclui na lista quem já é responsável, mesmo que tenha saído do projeto, para
// salvar o formulário não trocar a pessoa.
export const withCurrent = (people: Assignee[], id?: number | null, name = ''): Assignee[] =>
  !id || people.some((person) => person.id === id) ? people : [...people, { id, name }];
