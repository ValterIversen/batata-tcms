import { SystemError } from '../errors.ts';

// TagInUseError impede tirar do registro uma tag que ainda marca alguma coisa.
export class TagInUseError extends SystemError {
  static kind = 'TagInUseError';

  constructor() {
    super('a tag ainda está em uso');
  }
}

// TagSuggestion é uma tag oferecida enquanto a pessoa digita. hint explica as
// que não se explicam sozinhas.
export interface TagSuggestion {
  name: string;
  hint?: string;
}

// suggestTags transforma tags em sugestões sem explicação.
export const suggestTags = (tags: string[]): TagSuggestion[] => tags.map((name) => ({ name }));

// TagUsage é uma tag do registro do projeto e onde ela aparece hoje. cases e
// docs contam só o que não está arquivado; inUse considera os arquivados
// também, que podem voltar.
export interface TagUsage {
  name: string;
  cases: number;
  bugs: number;
  docs: number;
  inUse: boolean;
}
