import { Link } from '@/components/link.tsx';
import { t } from '@/lib/web/page.ts';
import type { Pager } from '@/lib/web/pager.ts';

// PagerNav só aparece quando a lista não cabe em uma página.
export function PagerNav({ pager }: { pager: Pager }) {
  return (
    pager.pages > 1 && (
      <nav className="mt-3 flex items-center justify-between text-sm text-muted">
        <span>{t('pager.range', pager.first, pager.last, pager.total)}</span>
        <div className="flex gap-2">
          {pager.page > 1 && (
            <Link href={pager.url(pager.page - 1)} className="btn-secondary btn-sm" rel="prev">{t('pager.prev')}</Link>
          )}
          {pager.page < pager.pages && (
            <Link href={pager.url(pager.page + 1)} className="btn-secondary btn-sm" rel="next">{t('pager.next')}</Link>
          )}
        </div>
      </nav>
    )
  );
}
