import { SystemError } from '../errors.ts';

// ValidationError lista os campos inválidos de um formulário. A chave é o nome
// do campo e o valor é a chave de tradução da mensagem.
export class ValidationError extends SystemError {
  static kind = 'ValidationError';

  fields: Record<string, string>;

  constructor(fields: Record<string, string> = {}) {
    super('validação falhou');
    this.fields = fields;
  }

  add(field: string, msgKey: string): this {
    this.fields[field] ??= msgKey;
    this.message = `validação falhou — ${Object.entries(this.fields).map(([name, msg]) => `${name}: ${msg}`).join(', ')}`;
    return this;
  }

  get any(): boolean {
    return Object.keys(this.fields).length > 0;
  }

  // throwIfAny lança a si mesmo quando algum campo falhou.
  throwIfAny(): void {
    if (this.any) throw this;
  }
}

export function invalid(field: string, msgKey: string): ValidationError {
  return new ValidationError().add(field, msgKey);
}

export class NotFoundError extends SystemError {
  static kind = 'NotFoundError';

  constructor(message = 'registro não encontrado') {
    super(message);
  }
}

export class ConflictError extends SystemError {
  static kind = 'ConflictError';

  constructor(message = 'registro já existe') {
    super(message);
  }
}

export class UnauthorizedError extends SystemError {
  static kind = 'UnauthorizedError';

  constructor(message = 'não autenticado') {
    super(message);
  }
}

export class ForbiddenError extends SystemError {
  static kind = 'ForbiddenError';

  constructor(message = 'sem permissão') {
    super(message);
  }
}

const emailRe = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;
const projectKeyRe = /^[A-Z][A-Z0-9]{1,9}$/;
const hexColorRe = /^#[0-9a-fA-F]{6}$/;

// minPasswordLength é o tamanho mínimo aceito para uma senha.
export const minPasswordLength = 8;

export const validEmail = (value: string): boolean => emailRe.test(value.trim());

// validProjectKey aceita de 2 a 10 caracteres maiúsculos, começando por letra
// (ex.: APP, PORTAL2).
export const validProjectKey = (value: string): boolean => projectKeyRe.test(value);

export const validHexColor = (value: string): boolean => hexColorRe.test(value);

export const validPassword = (value: string): boolean => runeCount(value) >= minPasswordLength;

// validLocale restringe aos idiomas suportados pela interface.
export const validLocale = (value: string): boolean => value === 'pt-BR' || value === 'en';

// validTheme aceita os temas da interface.
export const validTheme = (value: string): boolean => value === 'system' || value === 'light' || value === 'dark';

// runeCount conta caracteres, e não unidades UTF-16: um emoji vale um.
export function runeCount(value: string): number {
  let count = 0;
  for (const _ of value) count++;
  return count;
}
