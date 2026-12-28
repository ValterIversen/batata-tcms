import { createToken, revokeToken } from '@/app/account/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink, TempPasswordCard } from '@/components/ui.tsx';
import { listApiTokens } from '@/lib/service/index.ts';
import { longDate } from '@/lib/web/format.ts';
import { takeSecret } from '@/lib/web/oneshot.ts';
import { page, t } from '@/lib/web/page.ts';

export default page(({ app, user, query }) => {
  // O valor do token só existe na volta da criação, guardado por segundos.
  const secret = takeSecret(query.get('tp'));
  const tokens = listApiTokens(app, user);
  return (
    <AppLayout title={t('tokens.title')}>
      <div className="max-w-2xl space-y-4">
        <BackLink href="/account" label={t('account.title')} />
        {secret && <TempPasswordCard secret={{ ...secret, label: t('tokens.value') }} />}
        <p className="text-sm text-muted">
          {t('api.intro')}{' '}
          <Link href="/api/docs" className="text-brand-text hover:underline">{t('api.docs')}</Link>
        </p>
        <Form action={createToken} className="card flex flex-wrap items-end gap-2 p-4">
          <div className="min-w-48 flex-1">
            <label className="label" htmlFor="name">{t('tokens.name')}</label>
            <input id="name" name="name" type="text" className="input" placeholder="Pipeline do CI" required />
            <FieldError field="name" />
            <p className="hint">{t('tokens.name_hint')}</p>
          </div>
          <button type="submit" className="btn-primary">{t('tokens.new')}</button>
        </Form>
        {tokens.length === 0 ? <EmptyState title={t('tokens.empty')} text={t('tokens.empty_hint')} /> : (
          <div className="card overflow-hidden">
            <table className="w-full">
              <tbody className="divide-line divide-y">
                {tokens.map((token) => (
                  <tr key={token.id} className="hover:bg-surface-2">
                    <td className="table-cell">
                      <p className="font-medium">{token.name}</p>
                      <p className="mt-0.5 font-mono text-xs text-muted">{token.prefix}…</p>
                    </td>
                    <td className="table-cell text-xs text-muted">
                      {token.lastUsedAt ? `${t('tokens.last_used')}: ${longDate(token.lastUsedAt)}` : t('tokens.never_used')}
                    </td>
                    <td className="table-cell text-right">
                      {token.revokedAt ? <span className="badge bg-surface-3 text-muted">{t('tokens.revoked_at')}</span> : (
                        <Form action={revokeToken.bind(null, token.id)} confirm={t('common.confirm_delete')}>
                          <button type="submit" className="btn-danger btn-sm">{t('tokens.revoke')}</button>
                        </Form>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </AppLayout>
  );
});
