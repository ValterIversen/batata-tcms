import type { Metadata } from 'next';

import { resetPassword } from '@/app/reset-password/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AuthLayout } from '@/components/layout.tsx';
import { page, t } from '@/lib/web/page.ts';

// O endereço desta tela tem o link secreto: ele não pode ir para outros sites.
export const metadata: Metadata = { referrer: 'no-referrer' };

// Define a senha nova a partir do link recebido.
export default page(({ org, flash, query }) => {
  return (
    <AuthLayout flash={flash} org={org} title={t('recover.new_title')}>
      <Form action={resetPassword} className="card p-6">
        <input type="hidden" name="token" value={query.get('token') ?? ''} />
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="new_password">{t('password.new')}</label>
            <input
              id="new_password" name="new_password" type="password" autoComplete="new-password" minLength={8} className="input"
              required autoFocus
            />
            <FieldError field="new_password" />
          </div>
          <div>
            <label className="label" htmlFor="confirm_password">{t('password.confirm')}</label>
            <input
              id="confirm_password" name="confirm_password" type="password" autoComplete="new-password" minLength={8}
              className="input" required
            />
            <FieldError field="confirm_password" />
          </div>
        </div>
        <button type="submit" className="btn-primary mt-6 w-full">{t('password.submit')}</button>
      </Form>
    </AuthLayout>
  );
}, { open: true });
