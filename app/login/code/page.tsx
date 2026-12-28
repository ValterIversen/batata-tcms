import { redirect } from 'next/navigation';

import { confirmLoginCode, resendLoginCode } from '@/app/login/actions.ts';
import { CodeForm } from '@/components/codeform.tsx';
import { AuthLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { isRule, pendingLogin } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { readCode } from '@/lib/web/session.ts';

// Segunda etapa do login.
export default page(async ({ app, user, org, flash }) => {
  if (user) redirect('/');
  const code = await readCode();
  let email;
  try {
    ({ email } = pendingLogin(app, code));
  } catch (error) {
    // O pedido de código já não vale: a pessoa recomeça pela senha.
    if (isRule(error, 'code_expired') || isRule(error, 'account_inactive')) redirect('/login?expired=1');
    throw error;
  }
  return (
    <AuthLayout title={t('twofactor.title')} flash={flash} org={org}>
      <div className="card p-6">
        <CodeForm email={email} action={confirmLoginCode} resend={resendLoginCode} submit={t('login.submit')} />
      </div>
      <p className="mt-4 text-center text-sm">
        <Link href="/login" className="text-muted hover:text-body hover:underline">{t('recover.back')}</Link>
      </p>
    </AuthLayout>
  );
}, { open: true });
