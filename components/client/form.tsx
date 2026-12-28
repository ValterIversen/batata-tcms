'use client';

import {
  createContext, startTransition, useActionState, useContext, useEffect, useRef,
  type ComponentProps, type FormEvent,
} from 'react';

import type { FormState } from '@/lib/web/action.ts';

const State = createContext<FormState>({});

export type FormAction = (state: FormState, form: FormData) => Promise<FormState>;

interface Props extends Omit<ComponentProps<'form'>, 'action' | 'onSubmit'> {
  action: FormAction;
  // confirm é a pergunta feita antes de enviar.
  confirm?: string;
}

// Form envia uma Server Action. Quando ela recusa algo, os campos continuam com o que a
// pessoa digitou e cada FieldError mostra o seu motivo.
export function Form({ action, confirm: question, children, ...props }: Props) {
  const [state, dispatch, pending] = useActionState(action, {});
  const form = useRef<HTMLFormElement>(null);

  useEffect(() => {
    form.current?.querySelector('.field-error')?.scrollIntoView({ block: 'center' });
  }, [state]);

  // Enviar pelo onSubmit, e não só pelo action, impede o React de limpar o formulário
  // depois do envio. Um segundo clique durante o envio não faz nada.
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending || (question && !window.confirm(question))) return;
    const data = new FormData(event.currentTarget, (event.nativeEvent as SubmitEvent).submitter);
    startTransition(() => dispatch(data));
  }

  return (
    <>
      {state.view}
      <form ref={form} action={dispatch} onSubmit={submit} aria-busy={pending} {...props}>
        <State value={state}>{children}</State>
      </form>
    </>
  );
}

// FieldError mostra a mensagem de erro logo abaixo do campo. O CSS marca o campo que vem
// antes dela.
export function FieldError({ field }: { field: string }) {
  const message = useContext(State).errors?.[field];
  return message ? <p className="field-error" role="alert">{message}</p> : null;
}

// FormMessage mostra o que não pertence a um campo.
export function FormMessage() {
  const { message } = useContext(State);
  return message ? (
    <p className="mb-4 rounded-lg border border-danger/30 bg-danger/10 px-3.5 py-3 text-sm text-danger" role="alert">{message}</p>
  ) : null;
}
