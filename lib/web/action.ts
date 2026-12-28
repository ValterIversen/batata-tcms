import { revalidatePath } from 'next/cache';
import { cookies, headers } from 'next/headers';
import { notFound, redirect } from 'next/navigation';
import type { ReactNode } from 'react';

import { ValidationError } from '../domain/index.ts';
import type { Translate } from '../i18n/index.ts';
import { RuleError } from '../service/index.ts';
import { getRuntime } from '../runtime.ts';
import { Fields } from './fields.ts';
import { flashCookie } from './flash.ts';
import { admit, guarded, loadViewer, type Options, type Page } from './page.ts';

// FormState é o que volta para o formulário quando a ação não passou.
export interface FormState {
  // errors traz a mensagem de cada campo, já traduzida.
  errors?: Record<string, string>;
  // message é o que não pertence a um campo.
  message?: string;
  // view é o que a ação montou para mostrar acima do formulário, como a prévia de uma
  // importação.
  view?: ReactNode;
}

export interface ActionContext extends Pick<Page, 'app' | 'org' | 'user' | 't' | 'locale'> {
  form: Fields;
}

// Done é para onde a pessoa vai depois da ação, com a mensagem que ela lê lá: flash
// quando deu certo, error quando não deu.
export interface Done {
  to: string;
  flash?: string;
  count?: number;
  error?: string;
}

// orFlash troca uma recusa por uma mensagem na tela de destino, para as ações que não têm
// um formulário onde mostrá-la.
export async function orFlash(to: string, run: () => Done | Promise<Done>): Promise<Done> {
  try {
    return await run();
  } catch (error) {
    if (error instanceof ValidationError) return { to, error: Object.values(error.fields)[0] ?? 'err.generic' };
    if (error instanceof RuleError) return { to, error: `err.${error.code}` };
    throw error;
  }
}

// previousPath é a tela de onde a pessoa enviou o formulário, para voltar a ela com os
// mesmos filtros.
export async function previousPath(fallback = '/'): Promise<string> {
  const sent = await headers();
  const from = URL.parse(sent.get('referer') ?? '');
  return from && from.host === (sent.get('x-forwarded-host') ?? sent.get('host')) ? from.pathname + from.search : fallback;
}

type Arg = string | number;

const plain = (arg: unknown): boolean => typeof arg === 'string' || Number.isSafeInteger(arg);

// enter confere quem está pedindo. Os argumentos vêm do navegador, que pode mandar
// qualquer coisa.
async function enter(args: unknown[], options: Options): Promise<Omit<ActionContext, 'form'>> {
  if (!args.every(plain)) notFound();
  const viewer = await loadViewer();
  admit(viewer, options);
  const { app, t, locale, org, user } = viewer;
  return { app, t, locale, org: org!, user: user! };
}

// action monta uma Server Action: confere quem está pedindo, roda e leva para a tela
// seguinte. O que não passa na validação volta para o formulário, com o que foi digitado.
export const action = <A extends Arg[]>(
  run: (context: ActionContext, ...args: A) => Done | FormState | Promise<Done | FormState>, options: Options = {},
) => async (...input: [...A, FormState, FormData]): Promise<FormState> => {
  const args = input.slice(0, -2) as A;
  const form = input.at(-1);
  if (!(form instanceof FormData)) notFound();
  const context = await enter(args, options);

  let result;
  try {
    result = await guarded(() => run({ ...context, form: new Fields(form) }, ...args));
  } catch (error) {
    if (!(error instanceof ValidationError)) throw error;
    return { errors: fieldErrors(error, context.t) };
  }
  if (!('to' in result)) return result;
  await finish(result);
  return {};
};

// fieldErrors traduz a mensagem de cada campo recusado.
export const fieldErrors = ({ fields }: ValidationError, t: Translate): Record<string, string> =>
  Object.fromEntries(Object.entries(fields).map(([field, key]) => [field, t(key)]));

// reply monta uma Server Action que responde ao componente que a chamou, sem trocar de
// tela.
export const reply = <A extends (Arg | FormData)[], T>(
  run: (context: Omit<ActionContext, 'form'>, ...args: A) => T | Promise<T>, options: Options = {},
) => async (...args: A): Promise<T> => {
  const context = await enter(args.filter((arg) => !(arg instanceof FormData)), options);
  return guarded(() => run(context, ...args));
};

// finish guarda a mensagem e abre a tela de destino. O que o navegador tinha guardado
// das outras telas deixa de valer.
export async function finish({ to, flash, count, error }: Done): Promise<void> {
  if (flash || error) {
    (await cookies()).set(flashCookie, [error ? 'error' : 'success', error ?? flash, ...(count === undefined ? [] : [count])].join('|'), {
      path: '/', maxAge: 60, sameSite: 'lax', secure: getRuntime().config.secureCookie,
    });
  }
  revalidatePath('/', 'layout');
  redirect(to);
}

