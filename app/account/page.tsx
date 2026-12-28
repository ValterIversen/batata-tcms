import { saveAccount, startTwoFactor } from '@/app/account/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { EmailFields } from '@/components/client/inputs.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { LocaleSelect } from '@/components/ui.tsx';
import { canSendCodes } from '@/lib/service/index.ts';
import { current, page, t } from '@/lib/web/page.ts';

export default page(({ app, user }) => (
  <AppLayout title={t('account.title')}>
    <div className="max-w-lg space-y-5">
      <Form action={saveAccount} className="card p-6">
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="name">{t('common.name')}</label>
            <input id="name" name="name" type="text" className="input" defaultValue={user.name} required />
            <FieldError field="name" />
          </div>
          <EmailFields
            saved={user.email} label={t('common.email')} passwordLabel={t('password.current')} passwordHint={t('account.email_password')}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="locale">{t('common.language')}</label>
              <LocaleSelect selected={user.locale} />
            </div>
            <div>
              <label className="label" htmlFor="theme">{t('common.theme')}</label>
              <select id="theme" name="theme" className="input" defaultValue={user.theme}>
                {['system', 'light', 'dark'].map((theme) => <option key={theme} value={theme}>{t(`common.theme.${theme}`)}</option>)}
              </select>
            </div>
          </div>
        </div>
        <button type="submit" className="btn-primary mt-6">{t('common.save')}</button>
      </Form>
      <div className="card flex items-center justify-between gap-4 p-6">
        <div className="min-w-0">
          <p className="font-medium">{t('password.title')}</p>
          <p className="mt-0.5 truncate text-sm text-muted">{user.email}</p>
        </div>
        <Link href="/account/password" className="btn-secondary shrink-0">{t('password.submit')}</Link>
      </div>
      {(canSendCodes(app) || user.twoFactor) && <TwoFactorCard paused={!canSendCodes(app)} />}
      <div className="card flex items-center justify-between gap-4 p-6">
        <div>
          <p className="font-medium">{t('tokens.title')}</p>
          <p className="mt-0.5 text-sm text-muted">{t('api.intro')}</p>
        </div>
        <Link href="/account/tokens" className="btn-secondary shrink-0">{t('common.edit')}</Link>
      </div>
    </div>
  </AppLayout>
));

// TwoFactorCard mostra se a segunda etapa está ligada.
function TwoFactorCard({ paused }: { paused: boolean }) {
  const { user, org } = current();
  return (
    <div className="card flex items-center justify-between gap-4 p-6">
      <div className="min-w-0">
        <p className="flex flex-wrap items-center gap-2 font-medium">
          {t('twofactor.title')}
          {(user.twoFactor || org.requireTwoFactor) && (
            <span className="badge bg-accent/15 text-accent-text">{t('twofactor.on')}</span>
          )}
        </p>
        <p className="mt-0.5 text-sm text-muted">
          {paused ? (
            t('twofactor.paused')
          ) : org.requireTwoFactor ? (
            t('twofactor.required')
          ) : (
            t('twofactor.intro')
          )}
        </p>
      </div>
      {!org.requireTwoFactor && (
        user.twoFactor ? (
          <Link href="/account/two-factor" className="btn-secondary shrink-0">{t('twofactor.turn_off')}</Link>
        ) : (
          <Form action={startTwoFactor} className="shrink-0">
            <button type="submit" className="btn-secondary">{t('twofactor.turn_on')}</button>
          </Form>
        )
      )}
    </div>
  );
}
