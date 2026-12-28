import { SystemError } from '../errors.ts';
import { BodyTooLargeError, limitBody } from '../http.ts';

// maxJsonBody limita o corpo dos envios que não são arquivos.
const maxJsonBody = 5 << 20;

// BadBodyError é um corpo que não dá para entender, com o motivo para quem enviou.
export class BadBodyError extends SystemError {
  static kind = 'BadBodyError';

  constructor(reason: string) {
    super(`JSON inválido: ${reason}`);
  }
}

// Shape descreve o que um corpo aceita. Um campo desconhecido é recusado, para o
// pipeline perceber um erro de digitação em vez de perdê-lo em silêncio.
export type Shape<T> = (value: unknown, where: string) => T;

const primitive = <T>(type: 'string' | 'number' | 'boolean', name: string): Shape<T> => (value, where) => {
  if (typeof value !== type) throw new BadBodyError(`${where} precisa ser ${name}`);
  return value as T;
};

export const text = primitive<string>('string', 'um texto');
export const flag = primitive<boolean>('boolean', 'true ou false');
export const integer: Shape<number> = (value, where) => {
  if (!Number.isSafeInteger(value)) throw new BadBodyError(`${where} precisa ser um número inteiro`);
  return value as number;
};

export const list = <T>(item: Shape<T>): Shape<T[]> => (value, where) => {
  if (!Array.isArray(value)) throw new BadBodyError(`${where} precisa ser uma lista`);
  return value.map((entry, i) => item(entry, `${where}[${i}]`));
};

type Fields = Record<string, Shape<any>>;
export type Body<F extends Fields> = { [K in keyof F]?: ReturnType<F[K]> };

// object aceita os campos dados, todos opcionais: o que é obrigatório, o serviço
// confere e responde com o nome do campo. null vale como ausente.
export const object = <F extends Fields>(fields: F): Shape<Body<F>> => (value, where) => {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new BadBodyError(`${where} precisa ser um objeto`);
  const out: Record<string, unknown> = {};
  for (const [name, entry] of Object.entries(value)) {
    if (!Object.hasOwn(fields, name)) throw new BadBodyError(`campo desconhecido "${name}"`);
    if (entry !== null) out[name] = fields[name](entry, name);
  }
  return out as Body<F>;
};

// readBody lê o corpo JSON de uma requisição.
export async function readBody<T>(request: Request, shape: Shape<T>): Promise<T> {
  let value: unknown;
  try {
    value = JSON.parse(await limitBody(request, maxJsonBody).text());
  } catch (error) {
    if (error instanceof BodyTooLargeError) throw error;
    throw new BadBodyError(error instanceof Error ? error.message : String(error));
  }
  return shape(value, 'o corpo');
}

// oneOrMany lê um corpo que traz um item só ou uma lista no campo dado, para o pipeline
// não precisar montar um vetor quando tem apenas um.
export async function oneOrMany<F extends Fields>(request: Request, name: string, fields: F): Promise<Body<F>[]> {
  const { [name]: many, ...single } = await readBody(request, object<Fields>({ ...fields, [name]: list(object(fields)) }));
  return many?.length ? many : [single as Body<F>];
}
