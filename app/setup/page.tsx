import { setupOrganization } from '@/app/setup/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AuthLayout } from '@/components/layout.tsx';
import { ColorField, LocaleSelect } from '@/components/ui.tsx';
import { defaultColors } from '@/lib/web/format.ts';
import { page, t } from '@/lib/web/page.ts';

// Tela de boas-vindas: cria a organização e o usuário Root em um único passo.
export default page(({ locale }) => (
  <AuthLayout org={null} title={t('setup.welcome')}>
    <Form action={setupOrganization} className="card p-6">
      <p className="mb-6 text-sm text-muted">{t('setup.subtitle')}</p>
      <section className="space-y-4">
        <h2 className="text-sm font-semibold uppercase tracking-wide text-muted">{t('setup.org_section')}</h2>
        <div>
          <label className="label" htmlFor="org_name">{t('setup.org_name')}</label>
          <input id="org_name" name="org_name" type="text" className="input" required autoFocus />
          <FieldError field="org_name" />
        </div>
        <div>
          <label className="label" htmlFor="logo">
            {t('setup.logo')}{' '}
            <span className="font-normal text-muted">({t('common.optional')})</span>
          </label>
          <input id="logo" name="logo" type="file" accept="image/png,image/jpeg,image/svg+xml,image/webp" className="input-file" />
          <p className="hint">{t('setup.logo_hint')}</p>
          <FieldError field="logo" />
        </div>
        <div>
          <span className="label">{t('setup.colors')}</span>
          <div className="grid grid-cols-3 gap-3">
            <ColorField name="color_primary" label={t('setup.color_primary')} value={defaultColors.primary} />
            <ColorField name="color_secondary" label={t('setup.color_secondary')} value={defaultColors.secondary} />
            <ColorField name="color_accent" label={t('setup.color_accent')} value={defaultColors.accent} />
          </div>
        </div>
      </section>
      <section className="mt-8 space-y-4">
        <div>
          <h2 className="text-sm font-semibold uppercase tracking-wide text-muted">{t('setup.root_section')}</h2>
          <p className="mt-1 text-xs text-muted">{t('setup.root_hint')}</p>
        </div>
        <div>
          <label className="label" htmlFor="root_name">{t('common.name')}</label>
          <input id="root_name" name="root_name" type="text" className="input" required />
          <FieldError field="root_name" />
        </div>
        <div>
          <label className="label" htmlFor="root_email">{t('common.email')}</label>
          <input
            id="root_email" name="root_email" type="email" autoComplete="username" className="input"
            required
          />
          <FieldError field="root_email" />
        </div>
        <div>
          <label className="label" htmlFor="root_password">{t('setup.password')}</label>
          <input
            id="root_password" name="root_password" type="password" autoComplete="new-password" minLength={8} className="input"
            required
          />
          <FieldError field="root_password" />
        </div>
        <div>
          <label className="label" htmlFor="locale">{t('common.language')}</label>
          <LocaleSelect selected={locale} />
        </div>
      </section>
      <button type="submit" className="btn-primary mt-8 w-full">{t('setup.submit')}</button>
    </Form>
  </AuthLayout>
), { setup: true });
