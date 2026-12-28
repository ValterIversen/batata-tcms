import { argon2, createHash, randomBytes, randomInt, timingSafeEqual, type Argon2Parameters } from 'node:crypto';
import { promisify } from 'node:util';

const argon2id = promisify((parameters: Argon2Parameters, done: (error: Error | null, key: Buffer) => void) =>
  argon2('argon2id', parameters, done));

// Custo do argon2id. São os valores recomendados pelo OWASP para uso interativo:
// 19 MiB de memória e 2 iterações.
let cost = { memory: 19 * 1024, passes: 2 };
const parallelism = 1;
const keyLength = 32;
const saltLength = 16;

// lowerCostForTests troca o custo do hash pelo mínimo. Quase todo teste cria
// contas e entra com elas, e o hash de verdade tomava a maior parte do tempo. Só
// os testes devem chamar: no sistema, deixaria as senhas fáceis de quebrar.
export function lowerCostForTests(): void {
  cost = { memory: 64, passes: 1 };
}

const encode = (bytes: Uint8Array): string => Buffer.from(bytes).toString('base64').replace(/=+$/, '');

// hashPassword gera um hash argon2id no formato PHC, que já carrega os
// parâmetros usados e permite migrá-los no futuro.
export async function hashPassword(password: string): Promise<string> {
  const { memory, passes } = cost;
  const nonce = randomBytes(saltLength);
  const key = await argon2id({ message: password, nonce, memory, passes, parallelism, tagLength: keyLength });
  return `$argon2id$v=19$m=${memory},t=${passes},p=${parallelism}$${encode(nonce)}$${encode(key)}`;
}

const phcRe = /^\$argon2id\$v=19\$m=(\d+),t=(\d+),p=(\d+)\$([A-Za-z0-9+/]+)\$([A-Za-z0-9+/]+)$/;

// verifyPassword compara a senha com o hash em tempo constante. Um hash que não
// dá para ler nunca confere.
export async function verifyPassword(password: string, encoded: string): Promise<boolean> {
  const match = phcRe.exec(encoded);
  if (!match) return false;
  const [memory, passes, lanes] = match.slice(1, 4).map(Number);
  const nonce = Buffer.from(match[4], 'base64');
  const want = Buffer.from(match[5], 'base64');
  try {
    const got = await argon2id({ message: password, nonce, memory, passes, parallelism: lanes, tagLength: want.length });
    return timingSafeEqual(got, want);
  } catch {
    return false;
  }
}

// Alfabeto sem caracteres ambíguos (0/O, 1/l/I), já que a senha temporária é
// lida na tela e repassada manualmente.
const tempPasswordAlphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789';

// temporaryPassword cria a senha exibida ao admin quando ele cadastra um usuário.
export const temporaryPassword = (): string =>
  Array.from({ length: 12 }, () => tempPasswordAlphabet[randomInt(tempPasswordAlphabet.length)]).join('');

// randomCode devolve um código de 6 números, para a confirmação em duas etapas.
export const randomCode = (): string => String(randomInt(1_000_000)).padStart(6, '0');

// hashToken resume um token para guardar no banco: quem lê o banco ou um backup
// não consegue usá-lo. Como o valor é aleatório e longo, SHA-256 sem salt basta:
// não há o que adivinhar por força bruta.
export const hashToken = (token: string): string => createHash('sha256').update(token).digest('hex');

// randomToken devolve um token aleatório seguro para URLs.
export const randomToken = (bytes = 32): string => randomBytes(bytes).toString('base64url');

// sameSecret compara dois textos sem revelar, pelo tempo, onde eles diferem.
export const sameSecret = (a: string, b: string): boolean =>
  timingSafeEqual(createHash('sha256').update(a).digest(), createHash('sha256').update(b).digest());
