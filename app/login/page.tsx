import { redirect } from 'next/navigation';

import { login } from '@/app/login/actions.ts';
import { FieldError, Form, FormMessage } from '@/components/client/form.tsx';
import { AuthLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import type { Flash } from '@/lib/web/flash.ts';
import { page, t } from '@/lib/web/page.ts';

export default page(({ user, org, flash, query }) => {
  if (user) redirect('/');
  const expired: Flash | null = query.has('expired') ? { kind: 'error', message: t('twofactor.expired') } : null;
  return (
    <AuthLayout flash={flash ?? expired} org={org} title={t('login.title')}>
      <Form action={login} className="card p-6">
        <p className="mb-5 text-sm text-muted">{t('login.subtitle')}</p>
        <FormMessage />
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="email">{t('common.email')}</label>
            <input
              id="email" name="email" type="email" autoComplete="username" className="input" required
              autoFocus
            />
            <FieldError field="email" />
          </div>
          <div>
            <label className="label" htmlFor="password">{t('login.password')}</label>
            <input id="password" name="password" type="password" autoComplete="current-password" className="input" required />
            <FieldError field="password" />
          </div>
        </div>
        <button type="submit" className="btn-primary mt-6 w-full">{t('login.submit')}</button>
        <p className="mt-4 text-center text-sm">
          <Link href="/forgot-password" className="text-muted hover:text-body hover:underline">{t('recover.link')}</Link>
        </p>
      </Form>
    </AuthLayout>
  );
}, { open: true });
