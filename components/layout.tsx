import { randomUUID } from 'node:crypto';

import { headers } from 'next/headers';
import type { ReactNode } from 'react';

import { ForgetFlash } from './client/effects.tsx';
import { Form } from './client/form.tsx';
import { MenuButton, NavLink, ProjectOption, RememberProject } from './client/nav.tsx';
import {
  IconAlert, IconBook, IconBug, IconBuilding, IconChart, IconCheck, IconClipboard, IconFolder, IconGrid, IconHome, IconInbox,
  IconKey, IconMenu, IconPlay, IconShield, IconSliders, IconSparkles, IconTag, IconUser, IconUsers,
} from './icons.tsx';
import { Link } from './link.tsx';
import { ProfileBadge } from './ui.tsx';
import { logout } from '@/app/login/actions.ts';
import { can, type Organization } from '@/lib/domain/index.ts';
import { partialHeader } from '@/lib/http.ts';
import type { Flash } from '@/lib/web/flash.ts';
import { initials } from '@/lib/web/format.ts';
import { current, t } from '@/lib/web/page.ts';
import { projectHome, projectUrl } from '@/lib/web/urls.ts';

const Title = ({ children }: { children: string }) => <title>{`${children} · ${t('app.name')}`}</title>;

// Fresh troca o conteúdo inteiro a cada vez que o servidor monta a tela. Sem isso, o
// React manteria o que foi digitado nos campos depois de salvar ou de limpar um filtro. A
// página carregada inteira não precisa disso, e a chave fixa deixa o erro de um formulário
// aparecer mesmo sem JavaScript.
async function Fresh({ className, children }: { className: string; children: ReactNode }) {
  const partial = (await headers()).has(partialHeader);
  return <div key={partial ? randomUUID() : 'page'} className={className}>{children}</div>;
}

// AuthLayout é usado nas telas sem sessão: configuração inicial e login.
export function AuthLayout({ title, flash, org, children }: { title: string; flash?: Flash | null; org: Organization | null; children: ReactNode }) {
  return (
    <Fresh className="min-h-screen">
      <Title>{title}</Title>
      <main className="mx-auto flex min-h-screen w-full max-w-lg flex-col justify-center px-4 py-10">
        <div className="mb-8 flex flex-col items-center gap-3 text-center">
          <Logo size={48} org={org} />
          <h1 className="text-xl font-semibold">{title}</h1>
        </div>
        {flash && <div className="mb-4"><FlashMessage flash={flash} /></div>}
        {children}
        <p className="mt-8 text-center text-xs text-muted">{t('app.name')} · {t('app.tagline')}</p>
      </main>
    </Fresh>
  );
}

// AppLayout é a moldura das telas internas: barra lateral, topo e conteúdo.
export function AppLayout({ title, children }: { title: string; children: ReactNode }) {
  const { flash, project } = current();
  return (
    <Fresh className="flex min-h-screen flex-col lg:flex-row">
      <Title>{title}</Title>
      {project && <RememberProject id={project.id} />}
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar title={title} />
        <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6 lg:px-8">
          {flash && <div className="mb-5"><FlashMessage flash={flash} /></div>}
          {children}
        </main>
      </div>
    </Fresh>
  );
}

function Sidebar() {
  const { org, user, project, access } = current();
  return (
    <aside
      id="menu"
      className="border-line bg-surface hidden border-b lg:sticky lg:top-0 lg:block lg:h-screen lg:w-60 lg:shrink-0 lg:overflow-y-auto lg:border-r"
    >
      <div className="flex items-center gap-2.5 px-4 py-4 lg:px-5">
        <Logo size={32} org={org} />
        <span className="truncate text-sm font-semibold">{org.name}</span>
      </div>
      {project && (
        <>
          <nav className="flex flex-col gap-0.5 px-2 pb-2 lg:px-3">
            <NavLink href={projectUrl(project.id, 'cases')} label={t('cases.title')} icon={<IconFolder />} />
            <NavLink href={projectUrl(project.id, 'plans')} label={t('plans.title')} icon={<IconClipboard />} />
            <NavLink href={projectUrl(project.id, 'runs')} label={t('runs.title')} icon={<IconPlay />} />
            <NavLink href={projectUrl(project.id, 'bugs')} label={t('bugs.title')} icon={<IconBug />} />
            <NavLink href={projectUrl(project.id, 'docs')} label={t('docs.title')} icon={<IconBook />} />
            <NavLink href={projectUrl(project.id, 'accounts')} label={t('accounts.title')} icon={<IconKey />} />
            <NavLink href={projectUrl(project.id, 'agent')} label={t('agent.title')} icon={<IconSparkles />} />
            {can(access, 'reports.view') && (
              <NavLink href={projectUrl(project.id, 'reports')} label={t('reports.title')} icon={<IconChart />} />
            )}
            {can(access, 'project.manage') && (
              <NavLink href={projectUrl(project.id)} label={t('nav.project_settings')} icon={<IconSliders />} />
            )}
          </nav>
          <div className="border-line mx-3 my-2 border-t" />
        </>
      )}
      <nav className="flex flex-col gap-0.5 px-2 pb-4 lg:px-3">
        <NavLink href="/" label={t('nav.dashboard')} icon={<IconHome />} />
        <NavLink href="/projects" label={t('nav.projects')} icon={<IconGrid />} />
        {user.isRoot && (
          <>
            <NavLink href="/users" label={t('nav.users')} icon={<IconUsers />} />
            <NavLink href="/profiles" label={t('profiles.title')} icon={<IconShield />} />
            <NavLink href="/case-types" label={t('casetypes.title')} icon={<IconTag />} />
            <NavLink href="/organization" label={t('nav.organization')} icon={<IconBuilding />} />
          </>
        )}
        <NavLink href="/account" label={t('nav.account')} icon={<IconUser />} />
      </nav>
    </aside>
  );
}

function Topbar({ title }: { title: string }) {
  const { user } = current();
  return (
    <header className="border-line bg-surface sticky top-0 z-10 border-b print:hidden">
      <div className="mx-auto flex w-full max-w-6xl items-center gap-3 px-4 py-3 sm:px-6 lg:px-8">
        <MenuButton menu="menu"><IconMenu /></MenuButton>
        <ProjectPicker />
        <h1 className="hidden min-w-0 flex-1 truncate text-base font-semibold sm:block">{title}</h1>
        <div className="flex items-center gap-3">
          <span className="hidden text-sm text-muted sm:inline">{user.name}</span>
          <div
            className="flex size-8 items-center justify-center rounded-full bg-brand text-xs font-semibold text-(--on-primary)"
            title={user.email}
          >
            {initials(user.name)}
          </div>
          <Form action={logout}>
            <button type="submit" className="btn-secondary btn-sm">{t('login.logout')}</button>
          </Form>
        </div>
      </div>
    </header>
  );
}

// ProjectPicker é o seletor do topo: mostra o projeto em foco e troca para qualquer outro
// sem sair da seção atual.
function ProjectPicker() {
  const { project, projects } = current();
  if (projects.length === 0) return null;
  return (
    <details className="relative" name="topbar">
      <summary className="btn-secondary btn-sm cursor-pointer list-none gap-2">
        <IconGrid />
        <span className="max-w-40 truncate">{project ? project.name : t('nav.select_project')}</span>
        <span className="text-muted">▾</span>
      </summary>
      <div className="card absolute left-0 z-30 mt-1 max-h-80 w-64 overflow-y-auto p-1.5">
        {projects.map((membership) => {
          const { project: { id, name, key }, access } = membership;
          const choice = {
            id, name, key, home: projectHome(membership), canReports: can(access, 'reports.view'), canManage: can(access, 'project.manage'),
          };
          return (
            <ProjectOption key={id} choice={choice} selected={project?.id === id}><ProfileBadge access={access} /></ProjectOption>
          );
        })}
        <Link href="/projects" className="border-line mt-1.5 block border-t px-2.5 pt-2 text-xs text-muted hover:text-body">
          {t('nav.all_projects')}
        </Link>
      </div>
    </details>
  );
}

// Logo mostra a imagem da organização ou, na falta dela, as iniciais do nome.
export function Logo({ size, org }: { size: number; org: Organization | null }) {
  const box = { width: size, height: size };
  return org?.hasLogo ? (
    <img src="/logo" alt={org.name} {...box} className="rounded-lg object-contain" style={box} />
  ) : (
    <div
      className="flex items-center justify-center rounded-lg bg-brand font-semibold text-(--on-primary)" style={{ ...box, fontSize: size / 2 }}
    >
      {initials(org?.name || 'Batata')}
    </div>
  );
}

export function FlashMessage({ flash: { kind, message } }: { flash: Flash }) {
  const color = kind === 'success' ? 'border-accent/30 bg-accent/10 text-body' : 'border-danger/30 bg-danger/10 text-danger';
  return (
    <div className={`flex items-start gap-2.5 rounded-lg border px-3.5 py-3 text-sm ${color}`} role="status">
      <span className="mt-0.5">{kind === 'success' ? <IconCheck /> : <IconAlert />}</span>
      <span>{message}</span>
      <ForgetFlash />
    </div>
  );
}

// PageHeader traz o que acompanha o título: subtítulo e ações. O título em si fica na
// barra de cima, então aqui ele só aparece quando é diferente dela.
export function PageHeader({ title, subtitle, children }: { title?: string; subtitle?: string; children?: ReactNode }) {
  return (
    <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
      <div>
        {title && <h2 className="text-lg font-semibold">{title}</h2>}
        {subtitle && <p className="mt-0.5 text-sm text-muted">{subtitle}</p>}
      </div>
      {children}
    </div>
  );
}

export function EmptyState({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  return (
    <div className="card flex flex-col items-center gap-2 px-6 py-12 text-center">
      <span className="text-muted"><IconInbox /></span>
      <p className="font-medium">{title}</p>
      <p className="max-w-sm text-sm text-muted">{text}</p>
      {children}
    </div>
  );
}
