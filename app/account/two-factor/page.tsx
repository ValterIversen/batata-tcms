import { redirect } from 'next/navigation';

import { disableTwoFactor, enableTwoFactor, resendTwoFactorCode } from '@/app/account/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { CodeForm } from '@/components/codeform.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { BackLink } from '@/components/ui.tsx';
import { page, t } from '@/lib/web/page.ts';
import { readCode } from '@/lib/web/session.ts';

// Liga a segunda etapa da própria conta, com o código, ou a desliga, com a senha.
export default page(async ({ user }) => {
  if (!user.twoFactor && !(await readCode())) redirect('/account');
  return (
    <AppLayout title={t('twofactor.title')}>
      <div className="max-w-lg">
        <BackLink href="/account" label={t('account.title')} />
        <div className="card p-6">
          {user.twoFactor ? (
            <Form action={disableTwoFactor}>
              <p className="mb-5 text-sm text-muted">{t('twofactor.disable_hint')}</p>
              <label className="label" htmlFor="current_password">{t('password.current')}</label>
              <input
                id="current_password" name="current_password" type="password" autoComplete="current-password" className="input"
                required autoFocus
              />
              <FieldError field="current_password" />
              <button type="submit" className="btn-primary mt-6 w-full">{t('twofactor.turn_off')}</button>
            </Form>
          ) : (
            <CodeForm
              email={user.email} action={enableTwoFactor} resend={resendTwoFactorCode}
              submit={t('twofactor.turn_on')}
            />
          )}
        </div>
      </div>
    </AppLayout>
  );
});
