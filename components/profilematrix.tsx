import { IconCheck } from '@/components/icons.tsx';
import { Link } from '@/components/link.tsx';
import { permissions, type Profile } from '@/lib/domain/index.ts';
import { current, plural, t } from '@/lib/web/page.ts';

// ProfileMatrix põe os perfis lado a lado: o que cada um deixa fazer. Para o
// Root, o nome do perfil leva à edição. O "relative" prende os textos só para
// leitor de tela na área que rola; soltos, eles alargariam a página no celular.
export function ProfileMatrix({ profiles }: { profiles: Profile[] }) {
  const { user } = current();
  return (
    <div className="relative overflow-x-auto">
      <table className="w-full text-sm">
        <thead className="border-line border-b bg-surface-2">
          <tr>
            <th scope="col" className="table-header sticky left-0 z-[1] bg-surface-2">{t('profiles.permission')}</th>
            {profiles.map((profile) => (
              <th key={profile.id} scope="col" className="px-3 py-2.5 text-center align-top text-sm font-semibold">
                {user.isRoot ? (
                  <Link href={`/profiles/${profile.id}/edit`} className="text-brand-text hover:underline">{profile.name}</Link>
                ) : (
                  profile.name
                )}
                <span className="block text-xs font-normal whitespace-nowrap text-muted">{plural('count.people', profile.people)}</span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-line divide-y">
          {permissions.map((permission) => (
            <tr key={permission}>
              <th scope="row" className="sticky left-0 z-[1] min-w-44 bg-surface px-4 py-2.5 text-left font-normal">
                <span className="font-medium">{t(`perm.${permission}`)}</span>
                <span className="block text-xs text-muted">{t(`perm.${permission}_hint`)}</span>
              </th>
              {profiles.map((profile) => (
                <td key={profile.id} className="px-3 py-2.5 text-center">
                  {profile.permissions.includes(permission) ? (
                    <>
                      <span className="inline-flex text-accent-text"><IconCheck /></span>
                      <span className="sr-only">{t('common.yes')}</span>
                    </>
                  ) : (
                    <>
                      <span className="text-muted" aria-hidden="true">–</span>
                      <span className="sr-only">{t('common.no')}</span>
                    </>
                  )}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
