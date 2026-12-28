import { Form, type FormAction } from '@/components/client/form.tsx';
import { t } from '@/lib/web/page.ts';

// CodeForm pede o código enviado por e-mail.
export function CodeForm({ email, action, resend, submit }: { email: string; action: FormAction; resend: FormAction; submit: string }) {
  return (
    <>
      <Form action={action}>
        <p className="mb-5 text-sm text-muted">{t('twofactor.sent', email)}</p>
        <label className="label" htmlFor="code">{t('twofactor.code')}</label>
        <input
          id="code" name="code" type="text" inputMode="numeric" autoComplete="one-time-code" maxLength={12}
          className="input text-center font-mono text-xl tracking-widest" required autoFocus
        />
        <button type="submit" className="btn-primary mt-6 w-full">{submit}</button>
      </Form>
      <Form action={resend} className="mt-4 text-center text-sm text-muted">
        {t('twofactor.missing')}{' '}
        <button type="submit" className="underline hover:text-body">{t('twofactor.resend')}</button>
      </Form>
    </>
  );
}
