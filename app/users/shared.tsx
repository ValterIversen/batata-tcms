import { createUser, updateUser } from '@/app/users/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink, LocaleSelect, ProfileSelect } from '@/components/ui.tsx';
import type { Profile, User } from '@/lib/domain/index.ts';
import { current, t } from '@/lib/web/page.ts';

// UserForm cadastra ou edita um usuário. Perfis só vêm no cadastro, para já pôr a pessoa
// num projeto.
export function UserForm({ user, profiles = [] }: { user?: User; profiles?: Profile[] }) {
  const { projects } = current();
  return (
    <AppLayout title={user ? t('users.edit') : t('users.new')}>
      <div className="max-w-lg">
        <BackLink href="/users" label={t('users.title')} />
        <Form action={user ? updateUser.bind(null, user.id) : createUser} className="card p-6">
          <div className="space-y-4">
            <div>
              <label className="label" htmlFor="name">{t('common.name')}</label>
              <input id="name" name="name" type="text" className="input" defaultValue={user?.name} required autoFocus />
              <FieldError field="name" />
            </div>
            <div>
              <label className="label" htmlFor="email">{t('common.email')}</label>
              <input id="email" name="email" type="email" className="input" defaultValue={user?.email} required />
              <FieldError field="email" />
            </div>
            <div>
              <label className="label" htmlFor="locale">{t('common.language')}</label>
              <LocaleSelect selected={user?.locale} />
            </div>
            {!user && (
              <>
                {projects.length > 0 && (
                  <div className="grid gap-4 sm:grid-cols-2">
                    <div>
                      <label className="label" htmlFor="project_id">
                        {t('projects.one')}{' '}
                        <span className="font-normal text-muted">({t('common.optional')})</span>
                      </label>
                      <select id="project_id" name="project_id" className="input">
                        <option value="0">{t('users.no_project')}</option>
                        {projects.map((m) => (
                          <option key={m.project.id} value={m.project.id}>{m.project.name}</option>
                        ))}
                      </select>
                    </div>
                    <div>
                      <label className="label" htmlFor="profile_id">{t('profiles.one')}</label>
                      <ProfileSelect id="profile_id" profiles={profiles} />
                      <FieldError field="profile_id" />
                    </div>
                  </div>
                )}
                <p className="rounded-lg bg-surface-2 px-3.5 py-3 text-xs text-muted">{t('users.new_hint')}</p>
              </>
            )}
          </div>
          <div className="mt-6 flex gap-2">
            <button type="submit" className="btn-primary">{t('common.save')}</button>
            <Link href="/users" className="btn-secondary">{t('common.cancel')}</Link>
          </div>
        </Form>
      </div>
    </AppLayout>
  );
}
