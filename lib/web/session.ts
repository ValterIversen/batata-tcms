import { cookies, headers } from 'next/headers';

import { hashToken, randomToken } from '../auth.ts';
import type { User } from '../domain/index.ts';
import { getRuntime } from '../runtime.ts';
import * as store from '../store/index.ts';

export const sessionCookie = 'batata_session';
// codeCookie guarda o pedido de código de quem está confirmando o e-mail.
const codeCookie = 'batata_code';
// O prazo passa da validade do código de propósito: quem demora precisa ler que ele
// venceu, e não voltar ao começo sem explicação.
const codeCookieTtl = 60 * 60 * 1000;

async function setCookie(name: string, value: string, ttl: number): Promise<void> {
  (await cookies()).set(name, value, {
    path: '/', expires: new Date(Date.now() + ttl), httpOnly: true, sameSite: 'lax', secure: getRuntime().config.secureCookie,
  });
}

const readCookie = async (name: string): Promise<string> => (await cookies()).get(name)?.value ?? '';

// clientIp é o endereço de quem fez a requisição. O proxy na frente informa o original.
export async function clientIp(): Promise<string> {
  const sent = await headers();
  return sent.get('x-forwarded-for')?.split(',')[0].trim() || sent.get('x-real-ip') || '';
}

// startSession cria a sessão da pessoa e grava o cookie na resposta.
export async function startSession(user: User): Promise<void> {
  const { app: { db }, config } = getRuntime();
  const id = randomToken();
  const now = new Date();
  store.createSession(db, {
    id: hashToken(id), userId: user.id, expiresAt: new Date(now.getTime() + config.sessionTtl),
    ip: await clientIp(), userAgent: (await headers()).get('user-agent') ?? '',
  }, now);
  await setCookie(sessionCookie, id, config.sessionTtl);
}

// endSession encerra a sessão atual.
export async function endSession(): Promise<void> {
  const id = await readCookie(sessionCookie);
  if (id) store.deleteSession(getRuntime().app.db, hashToken(id));
  (await cookies()).delete(sessionCookie);
}

// sessionUser devolve quem está na sessão. A conta desativada perde a sessão na hora.
export async function sessionUser(): Promise<User | null> {
  const id = await readCookie(sessionCookie);
  if (!id) return null;
  const { db } = getRuntime().app;
  const user = store.sessionUser(db, hashToken(id), new Date());
  if (user && !user.active) store.deleteSession(db, hashToken(id));
  return user?.active ? user : null;
}

export const readCode = (): Promise<string> => readCookie(codeCookie);
export const saveCode = (token: string): Promise<void> => setCookie(codeCookie, token, codeCookieTtl);
export const clearCode = async (): Promise<void> => void (await cookies()).delete(codeCookie);
