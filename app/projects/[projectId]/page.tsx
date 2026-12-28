import { archiveProject, createPerson, deleteProject, removeMember, setMember } from '@/app/projects/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { ProfileMatrix } from '@/components/profilematrix.tsx';
import { BackLink, ProfileBadge, ProfileSelect, TempPasswordCard } from '@/components/ui.tsx';
import { can, memberAccess, type Access, type Member, type Profile, type Project, type User } from '@/lib/domain/index.ts';
import { getProject, listAssignableUsers, listProfiles, listProjectMembers } from '@/lib/service/index.ts';
import { takeSecret } from '@/lib/web/oneshot.ts';
import { current, page, t } from '@/lib/web/page.ts';
import { projectUrl } from '@/lib/web/urls.ts';

// Team é o que os formulários de quem participa precisam.
interface Team {
  project: Project;
  access: Access;
  profiles: Profile[];
  // candidates são as contas que ainda não participam.
  candidates: User[];
}

// A tela do projeto: os dados dele e quem participa.
export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const members = listProjectMembers(app, user, project.id);
  const profiles = listProfiles(app);
  const manages = can(access, 'project.manage');
  // A lista de quem pode ser adicionado só é montada para quem gerencia o projeto.
  const candidates = manages
    ? listAssignableUsers(app, user, project.id).filter((person) => person.active && !members.some(({ userId }) => userId === person.id))
    : [];
  const team = { project, access, profiles, candidates };
  const secret = takeSecret(query.get('tp'));
  return (
    <AppLayout title={project.name}>
      <BackLink href="/projects" label={t('projects.title')} />
      {secret && <TempPasswordCard secret={secret} />}
      <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <span className="badge bg-surface-3 font-mono text-muted">{project.key}</span>
            {project.archived && <span className="badge bg-surface-3 text-muted">{t('projects.archived')}</span>}
          </div>
          <h2 className="mt-2 text-lg font-semibold">{project.name}</h2>
          {project.description && <p className="mt-1 max-w-2xl text-sm text-muted">{project.description}</p>}
        </div>
        <div className="flex flex-wrap gap-2">
          <Link href={projectUrl(project.id, 'tags')} className="btn-secondary btn-sm">{t('tags.title')}</Link>
          {manages && (
            <>
              <Link href={projectUrl(project.id, 'webhooks')} className="btn-secondary btn-sm">{t('webhooks.title')}</Link>
              <Link href={projectUrl(project.id, 'edit')} className="btn-secondary btn-sm">{t('common.edit')}</Link>
              <ArchiveButtons project={project} />
            </>
          )}
        </div>
      </div>
      <section className="card overflow-hidden">
        <h3 className="border-line border-b px-4 py-3 text-sm font-semibold">{t('projects.members')}</h3>
        {members.length === 0 ? (
          <p className="px-4 py-6 text-center text-sm text-muted">{t('projects.no_members')}</p>
        ) : (
          <ul className="divide-line divide-y">
            {members.map((member) => (
              <MemberRow key={member.userId} team={team} member={member} />
            ))}
          </ul>
        )}
        {manages && (
          <div className="border-line space-y-3 border-t bg-surface-2 px-4 py-4">
            <AddMemberForm team={team} />
            <NewPersonForm team={team} />
          </div>
        )}
      </section>
      <details className="card mt-4 overflow-hidden">
        <summary className="cursor-pointer px-4 py-3 text-sm font-semibold">{t('profiles.explain')}</summary>
        <div className="border-line border-t"><ProfileMatrix profiles={profiles} /></div>
      </details>
    </AppLayout>
  );
});

// MemberRow mostra uma pessoa e o perfil dela. Quem gerencia o projeto troca o
// perfil dos outros; o próprio, só o Root muda.
function MemberRow({ team: { project, access, profiles }, member }: { team: Team; member: Member }) {
  const { user } = current();
  const editable = can(access, 'project.manage') && (access.isRoot || member.userId !== user.id);
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-3">
      <div className="min-w-0">
        <p className="truncate font-medium">{member.userName}</p>
        <p className="truncate text-xs text-muted">{member.userEmail}</p>
      </div>
      {editable ? (
        <div className="flex flex-wrap items-center gap-2">
          <Form action={setMember.bind(null, project.id)} className="flex items-center gap-2">
            <input type="hidden" name="user_id" value={member.userId} />
            <ProfileSelect id={`profile-${member.userId}`} className="w-36 py-1.5 text-xs" profiles={profiles} selected={member.profile.id} />
            <button type="submit" className="btn-secondary btn-sm">{t('common.save')}</button>
          </Form>
          <Form action={removeMember.bind(null, project.id)} confirm={t('projects.confirm_remove', member.userName)}>
            <input type="hidden" name="user_id" value={member.userId} />
            <button type="submit" className="btn-secondary btn-sm">{t('common.remove')}</button>
          </Form>
        </div>
      ) : (
        <ProfileBadge access={memberAccess(member.profile)} />
      )}
    </li>
  );
}

// AddMemberForm põe no projeto alguém que já tem conta.
function AddMemberForm({ team: { project, profiles, candidates } }: { team: Team }) {
  return (
    candidates.length === 0 ? (
      <p className="text-sm text-muted">{t('projects.all_users_added')}</p>
    ) : (
      <Form action={setMember.bind(null, project.id)} className="flex flex-wrap items-end gap-2">
        <div className="min-w-48 flex-1">
          <label className="label text-xs" htmlFor="user_id">{t('projects.add_member')}</label>
          <select id="user_id" name="user_id" className="input" required>
            <option value="">{t('projects.select_user')}</option>
            {candidates.map((u) => (
              <option key={u.id} value={u.id}>{u.name} — {u.email}</option>
            ))}
          </select>
        </div>
        <div className="w-40">
          <label className="label text-xs" htmlFor="profile_id">{t('profiles.one')}</label>
          <ProfileSelect id="profile_id" profiles={profiles} />
        </div>
        <button type="submit" className="btn-primary">{t('common.add')}</button>
      </Form>
    )
  );
}

// NewPersonForm cadastra quem ainda não tem conta e já põe no projeto. Assim quem
// gerencia monta o time sem depender do Root.
function NewPersonForm({ team: { project, profiles } }: { team: Team }) {
  return (
    <details>
      <summary className="w-fit cursor-pointer text-sm text-muted hover:text-body">{t('projects.new_person')}</summary>
      <Form action={createPerson.bind(null, project.id)} className="mt-3 flex flex-wrap items-start gap-2">
        <div className="min-w-48 flex-1">
          <label className="label text-xs" htmlFor="person_name">{t('common.name')}</label>
          <input
            id="person_name" name="name" type="text" className="input"
            autoComplete="off" required
          />
          <FieldError field="name" />
        </div>
        <div className="min-w-48 flex-1">
          <label className="label text-xs" htmlFor="person_email">{t('common.email')}</label>
          <input
            id="person_email" name="email" type="email" className="input"
            autoComplete="off" required
          />
          <FieldError field="email" />
        </div>
        <div className="w-40">
          <label className="label text-xs" htmlFor="person_profile">{t('profiles.one')}</label>
          <ProfileSelect id="person_profile" profiles={profiles} />
          <FieldError field="profile_id" />
        </div>
        <button type="submit" className="btn-primary self-end">{t('common.create')}</button>
        <p className="hint w-full">{t('projects.new_person_hint')}</p>
      </Form>
    </details>
  );
}

function ArchiveButtons({ project }: { project: Project }) {
  const { user } = current();
  return (
    project.archived ? (
      <>
        <Form action={archiveProject.bind(null, project.id, 0)}>
          <button type="submit" className="btn-secondary btn-sm">{t('common.restore')}</button>
        </Form>
        {/* Excluir de vez leva tudo do projeto junto: só o Root. */}
        {user.isRoot && (
          <Form action={deleteProject.bind(null, project.id)} confirm={t('common.confirm_delete')}>
            <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
          </Form>
        )}
      </>
    ) : (
      <Form action={archiveProject.bind(null, project.id, 1)}>
        <button type="submit" className="btn-secondary btn-sm">{t('common.archive')}</button>
      </Form>
    )
  );
}
