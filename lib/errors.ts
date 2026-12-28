// SystemError é a base dos erros que o sistema trata. O Next carrega o mesmo módulo mais de
// uma vez no processo, e cada cópia tem a sua classe: por isso o instanceof compara o tipo
// gravado no erro, e não a classe.
export class SystemError extends Error {
  // kind identifica o tipo do erro.
  static kind = 'SystemError';

  constructor(message: string) {
    super(message);
    this.name = new.target.kind;
  }

  static [Symbol.hasInstance](value: unknown): boolean {
    return value instanceof Error && value.name === this.kind;
  }
}
