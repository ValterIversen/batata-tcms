import { deleteProfile, saveProfile } from '@/app/profiles/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { PermissionChoices } from '@/components/client/permissions.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink } from '@/components/ui.tsx';
import { implied, permissions, type Profile } from '@/lib/domain/index.ts';
import { plural, t } from '@/lib/web/page.ts';

// ProfileForm cria um perfil ou edita um que já existe.
export function ProfileForm({ profile }: { profile?: Profile }) {
  return (
    <AppLayout title={profile ? t('profiles.edit') : t('profiles.new')}>
      <div className="max-w-2xl">
        <BackLink href="/profiles" label={t('profiles.title')} />
        <Form action={saveProfile.bind(null, profile?.id ?? 0)} className="card space-y-5 p-6">
          <div>
            <label className="label" htmlFor="name">{t('common.name')}</label>
            <input
              id="name" name="name" type="text" className="input max-w-sm" defaultValue={profile?.name} maxLength={40} required
              autoFocus
            />
            <FieldError field="name" />
          </div>
          <fieldset>
            <legend className="label">{t('profiles.can')}</legend>
            <PermissionChoices
              selected={profile?.permissions ?? []}
              choices={permissions.map((permission) => ({
                permission, label: t(`perm.${permission}`), hint: t(`perm.${permission}_hint`), implies: implied[permission],
              }))}
            />
            <p className="hint">{t('profiles.everyone')}</p>
          </fieldset>
          {profile && profile.people > 0 && (
            <p className="rounded-lg bg-surface-2 px-3.5 py-3 text-xs text-muted">
              {t('profiles.affects', plural('count.people', profile.people))}
            </p>
          )}
          <div className="flex gap-2">
            <button type="submit" className="btn-primary">{t('common.save')}</button>
            <Link href="/profiles" className="btn-secondary">{t('common.cancel')}</Link>
          </div>
        </Form>
        {profile?.people === 0 && (
          <Form action={deleteProfile.bind(null, profile.id)} confirm={t('common.confirm_delete')} className="mt-4">
            <button type="submit" className="btn-danger btn-sm">{t('profiles.delete')}</button>
          </Form>
        )}
      </div>
    </AppLayout>
  );
}
