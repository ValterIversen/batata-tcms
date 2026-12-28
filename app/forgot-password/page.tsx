import { requestReset } from '@/app/reset-password/actions.ts';
import { Form } from '@/components/client/form.tsx';
import { AuthLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { canRecoverByEmail } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';

// Pede o e-mail da conta. Sem envio de e-mail configurado, explica quem pode redefinir a
// senha.
export default page(({ app, org, flash }) => {
  return (
    <AuthLayout flash={flash} org={org} title={t('recover.title')}>
      <div className="card p-6">
        {canRecoverByEmail(app) ? (
          <Form action={requestReset}>
            <p className="mb-5 text-sm text-muted">{t('recover.subtitle')}</p>
            <label className="label" htmlFor="email">{t('common.email')}</label>
            <input id="email" name="email" type="email" autoComplete="username" className="input" required autoFocus />
            <button type="submit" className="btn-primary mt-6 w-full">{t('recover.submit')}</button>
          </Form>
        ) : (
          <>
            <p className="text-sm">{t('recover.offline')}</p>
            <p className="mt-4 text-sm text-muted">{t('recover.offline_root')}</p>
            <code className="border-line mt-2 block rounded-lg border bg-surface-2 px-3 py-2 font-mono text-sm">
              batata reset-password
            </code>
          </>
        )}
        <p className="mt-5 text-center text-sm">
          <Link href="/login" className="text-muted hover:text-body hover:underline">{t('recover.back')}</Link>
        </p>
      </div>
    </AuthLayout>
  );
}, { open: true });
