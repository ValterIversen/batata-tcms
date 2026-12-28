import { NotFoundError, ValidationError } from '../domain/index.ts';

// collectErrors roda check e junta em errors os problemas de validação, com o
// começo do nome dizendo em que item da lista cada um está. Os outros erros
// interrompem.
export function collectErrors<T>(errors: ValidationError, prefix: string, check: () => T): T | undefined {
  try {
    return check();
  } catch (error) {
    if (!(error instanceof ValidationError)) throw error;
    for (const [field, message] of Object.entries(error.fields)) errors.add(prefix + field, message);
    return undefined;
  }
}

// itemPrefix diz em que item da lista o erro está, como em "bugs[2].title". Com um
// item só, o nome do campo vai sozinho.
export const itemPrefix = (list: string, index: number, total: number): string => (total > 1 ? `${list}[${index}].` : '');

// orNull devolve null no lugar de um registro que não existe.
export function orNull<T>(load: () => T): T | null {
  try {
    return load();
  } catch (error) {
    if (error instanceof NotFoundError) return null;
    throw error;
  }
}
