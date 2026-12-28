import { AuthLayout } from './layout.tsx';
import { openErrorPage, t } from '@/lib/web/page.ts';

// errorScreen é a tela mostrada no lugar da que não abriu.
export const errorScreen = (status: 403 | 404) => async function ErrorScreen() {
  const { org } = await openErrorPage();
  const title = t(`error.${status}.title`);
  return (
    <AuthLayout title={title} org={org}>
      <div className="card p-8 text-center">
        <p className="text-4xl font-semibold text-muted">{status}</p>
        <p className="mt-3 font-medium">{title}</p>
        <p className="mt-1 text-sm text-muted">{t(`error.${status}.text`)}</p>
        <a href="/" className="btn-primary mt-6">{t('nav.dashboard')}</a>
      </div>
    </AuthLayout>
  );
};
