import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState, PageHeader } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { ProfileMatrix } from '@/components/profilematrix.tsx';
import { listProfiles } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';

export default page(({ app }) => {
  const profiles = listProfiles(app);
  return (
    <AppLayout title={t('profiles.title')}>
      <PageHeader subtitle={t('profiles.intro')}>
        <Link href="/profiles/new" className="btn-primary btn-sm">
          <IconPlus />
          {t('profiles.new')}
        </Link>
      </PageHeader>
      {profiles.length === 0 ? (
        <EmptyState title={t('profiles.empty')} text={t('profiles.empty_hint')} />
      ) : (
        <>
          <div className="card overflow-hidden"><ProfileMatrix profiles={profiles} /></div>
          <p className="mt-3 text-xs text-muted">{t('profiles.everyone')}</p>
        </>
      )}
    </AppLayout>
  );
}, { root: true });
