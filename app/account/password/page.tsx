import { changeOwnPassword } from '@/app/account/actions.ts';
import { logout } from '@/app/login/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout, AuthLayout } from '@/components/layout.tsx';
import { page, t } from '@/lib/web/page.ts';

// Atende tanto a troca voluntária quanto a obrigatória de quem recebeu senha temporária.
export default page(({ user, org, flash }) => user.mustChangePassword ? (
  <AuthLayout title={t('password.title')} flash={flash} org={org}><PasswordForm forced /></AuthLayout>
) : (
  <AppLayout title={t('password.title')}>
    <div className="max-w-lg"><PasswordForm forced={false} /></div>
  </AppLayout>
), { temporary: true });

function PasswordForm({ forced }: { forced: boolean }) {
  return (
    <>
      <Form action={changeOwnPassword} className="card p-6">
        {forced && (
          <p className="mb-5 rounded-lg border border-danger/30 bg-danger/10 px-3.5 py-3 text-sm">{t('password.forced')}</p>
        )}
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="current_password">{t('password.current')}</label>
            <input
              id="current_password" name="current_password" type="password" autoComplete="current-password" className="input"
              required autoFocus
            />
            <FieldError field="current_password" />
          </div>
          <div>
            <label className="label" htmlFor="new_password">{t('password.new')}</label>
            <input
              id="new_password" name="new_password" type="password" autoComplete="new-password" minLength={8} className="input"
              required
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
        <div className="mt-6 flex gap-2">
          <button type="submit" className="btn-primary">{t('password.submit')}</button>
          {forced && (
            <>
              {/* O botão fica ligado ao formulário de logout que vem depois, já que um form não */}
              {/* pode conter outro. */}
              <button type="submit" form="logout-form" className="btn-secondary">{t('login.logout')}</button>
            </>
          )}
        </div>
      </Form>
      {forced && <Form id="logout-form" action={logout} className="hidden" />}
    </>
  );
}
