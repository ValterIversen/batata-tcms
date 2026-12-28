import { deleteUser, resetUserPassword, setActive } from '@/app/users/actions.ts';
import { Form } from '@/components/client/form.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, PageHeader } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { TempPasswordCard } from '@/components/ui.tsx';
import type { User } from '@/lib/domain/index.ts';
import { listUsers } from '@/lib/service/index.ts';
import { takeSecret } from '@/lib/web/oneshot.ts';
import { page, t } from '@/lib/web/page.ts';
import { userUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, query }) => {
  const users = listUsers(app, user);
  const secret = takeSecret(query.get('tp'));
  return (
    <AppLayout title={t('users.title')}>
      {secret && <TempPasswordCard secret={secret} />}
      <PageHeader title={t('users.title')}>
        <Link href="/users/new" className="btn-primary btn-sm">
          <IconPlus />
          {t('users.new')}
        </Link>
      </PageHeader>
      <div className="card overflow-hidden">
        <table className="w-full">
          <thead className="border-line border-b bg-surface-2">
            <tr>
              <th className="table-header">{t('common.name')}</th>
              <th className="table-header max-sm:hidden">{t('common.status')}</th>
              <th className="table-header" />
            </tr>
          </thead>
          <tbody className="divide-line divide-y">
            {users.map((u) => (
              <tr key={u.id} className="hover:bg-surface-2">
                <td className="table-cell">
                  <div className="flex items-center gap-2">
                    <p className="font-medium">{u.name}</p>
                    {u.isRoot && <span className="badge bg-brand/15 text-brand-text">{t('role.root')}</span>}
                  </div>
                  <p className="text-xs text-muted">{u.email}</p>
                </td>
                <td className="table-cell hidden sm:table-cell">
                  {u.active ? (
                    <span className="badge bg-accent/15 text-accent-text">{t('common.active')}</span>
                  ) : (
                    <span className="badge bg-surface-3 text-muted">{t('common.inactive')}</span>
                  )}
                  {u.mustChangePassword && <span className="badge ml-1 bg-surface-3 text-muted">{t('users.must_change')}</span>}
                </td>
                <td className="table-cell">
                  <div className="flex flex-wrap items-center justify-end gap-2">
                    <Link href={userUrl(u.id, 'edit')} className="text-sm text-muted hover:text-body">{t('common.edit')}</Link>
                    {!u.isRoot && <UserActions user={u} />}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </AppLayout>
  );
}, { root: true });

function UserActions({ user }: { user: User }) {
  return (
    <>
      <Form action={resetUserPassword.bind(null, user.id)}>
        <button type="submit" className="btn-secondary btn-sm">{t('users.reset_password')}</button>
      </Form>
      <Form action={setActive.bind(null, user.id)}>
        <input type="hidden" name="active" value={String(!user.active)} />
        <button type="submit" className="btn-secondary btn-sm">{user.active ? t('users.deactivate') : t('users.activate')}</button>
      </Form>
      <Form action={deleteUser.bind(null, user.id)} confirm={t('common.confirm_delete')}>
        <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
      </Form>
    </>
  );
}
