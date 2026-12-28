import { requireTwoFactor, saveOrganization } from '@/app/organization/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout, Logo } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { ColorField, LocaleSelect } from '@/components/ui.tsx';
import { canSendCodes } from '@/lib/service/index.ts';
import { current, page, t } from '@/lib/web/page.ts';

export default page(({ app, org }) => (
  <AppLayout title={t('org.title')}>
    <div className="max-w-lg space-y-5">
      <Form action={saveOrganization} className="card p-6">
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="name">{t('setup.org_name')}</label>
            <input id="name" name="name" type="text" className="input" defaultValue={org.name} required />
            <FieldError field="name" />
          </div>
          <div>
            <span className="label">{t('org.logo_current')}</span>
            <div className="flex items-center gap-3">
              <Logo size={45} org={org} />
              <input
                id="logo" name="logo" type="file" accept="image/png,image/jpeg,image/svg+xml,image/webp" className="input-file"
                aria-label={t('org.logo_replace')}
              />
            </div>
            <p className="hint">{t('setup.logo_hint')}</p>
            <FieldError field="logo" />
          </div>
          <div>
            <span className="label">{t('setup.colors')}</span>
            <div className="grid grid-cols-3 gap-3">
              <ColorField name="color_primary" label={t('setup.color_primary')} value={org.colorPrimary} />
              <ColorField name="color_secondary" label={t('setup.color_secondary')} value={org.colorSecondary} />
              <ColorField name="color_accent" label={t('setup.color_accent')} value={org.colorAccent} />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="locale">{t('org.default_language')}</label>
            <LocaleSelect selected={org.defaultLocale} />
          </div>
        </div>
        <button type="submit" className="btn-primary mt-6">{t('common.save')}</button>
      </Form>
      <RequireTwoFactorCard available={canSendCodes(app)} />
    </div>
  </AppLayout>
), { root: true });

// RequireTwoFactorCard deixa o Root exigir a segunda etapa de todas as contas.
function RequireTwoFactorCard({ available }: { available: boolean }) {
  const { user, org } = current();
  return (
    <Form action={requireTwoFactor} className="card p-6">
      <p className="flex flex-wrap items-center gap-2 font-medium">
        {t('twofactor.title')}
        {org.requireTwoFactor && <span className="badge bg-accent/15 text-accent-text">{t('twofactor.org_on')}</span>}
      </p>
      <p className="mt-0.5 text-sm text-muted">{t('twofactor.org_intro')}</p>
      {!available && <p className="mt-3 text-sm">{t('twofactor.org_offline')}</p>}
      {org.requireTwoFactor ? (
        <>
          <input type="hidden" name="require" value="0" />
          <button type="submit" className="btn-secondary mt-4">{t('twofactor.org_release')}</button>
        </>
      ) : available && !user.twoFactor ? (
        <>
          <p className="mt-3 text-sm">{t('twofactor.org_first')}</p>
          <Link href="/account" className="btn-secondary mt-4">{t('account.title')}</Link>
        </>
      ) : available ? (
        <>
          <p className="mt-3 text-sm">{t('twofactor.org_check')}</p>
          <input type="hidden" name="require" value="1" />
          <button type="submit" className="btn-secondary mt-4">{t('twofactor.org_require')}</button>
        </>
      ) : null}
    </Form>
  );
}
