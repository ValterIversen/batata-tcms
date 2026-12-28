import { randomToken } from '../auth.ts';

// Segredos de leitura única, como a senha temporária mostrada logo após criar uma
// conta. Ficam na memória para não passar por cookies nem pelo endereço da página.

export interface Secret {
  label: string;
  value: string;
}

const ttl = 2 * 60 * 1000;

const shared = globalThis as { batataSecrets?: Map<string, Secret & { expiresAt: number }> };
const secrets = (shared.batataSecrets ??= new Map());

// putSecret devolve o token que identifica o segredo na próxima tela.
export function putSecret(label: string, value: string): string {
  for (const [token, secret] of secrets) if (Date.now() > secret.expiresAt) secrets.delete(token);
  const token = randomToken(16);
  secrets.set(token, { label, value, expiresAt: Date.now() + ttl });
  return token;
}

// takeSecret lê o segredo e o remove, para recarregar a página não o mostrar de novo.
export function takeSecret(token: string | null): Secret | null {
  const secret = secrets.get(token ?? '');
  secrets.delete(token ?? '');
  return secret && Date.now() <= secret.expiresAt ? secret : null;
}
