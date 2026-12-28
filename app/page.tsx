import { ProgressBar, SeverityBadge } from '@/components/badges.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { ProfileBadge } from '@/components/ui.tsx';
import { bugKey, executedCount, type ProjectMembership } from '@/lib/domain/index.ts';
import { dashboard } from '@/lib/service/index.ts';
import type { OpenExecutionItem, PendingBugItem } from '@/lib/store/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { bugUrl, executionUrl, projectHome } from '@/lib/web/urls.ts';

// Início: por onde continuar, o que está aberto e os projetos.
export default page(({ app, user, canCreateProjects }) => {
  const { projects, executions, bugs } = dashboard(app, user);
  return (
    <AppLayout title={t('dashboard.title')}>
      <div className="mb-6">
        <h2 className="text-xl font-semibold">{t('dashboard.welcome', user.name.split(' ')[0])}</h2>
        <p className="mt-1 text-sm text-muted">{t('dashboard.subtitle')}</p>
      </div>
      {/* Sem nada aberto, as listas somem: quem está começando vê só os projetos. */}
      {(executions.length > 0 || bugs.length > 0) && (
        <div className="mb-8 grid gap-4 lg:grid-cols-2">
          {executions.length > 0 && <OpenExecutions items={executions} />}
          {bugs.length > 0 && <PendingBugs items={bugs} />}
        </div>
      )}
      <section>
        <div className="mb-3 flex items-center justify-between">
          <h3 className="text-sm font-semibold uppercase tracking-wide text-muted">{t('dashboard.your_projects')}</h3>
          {canCreateProjects && (
            <Link href="/projects/new" className="btn-secondary btn-sm">
              <IconPlus />
              {t('projects.new')}
            </Link>
          )}
        </div>
        {projects.length === 0 ? (
          <EmptyState title={t('dashboard.no_projects')} text={t('projects.empty_hint')}>
            {canCreateProjects && (
              <Link href="/projects/new" className="btn-primary mt-3">
                <IconPlus />
                {t('dashboard.step_project')}
              </Link>
            )}
          </EmptyState>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {projects.map((membership) => (
              <ProjectCard key={membership.project.id} membership={membership} />
            ))}
          </div>
        )}
      </section>
    </AppLayout>
  );
});

function ProjectCard({ membership }: { membership: ProjectMembership }) {
  const { project, access } = membership;
  return (
    <Link href={projectHome(membership)} className="card block p-4 transition-shadow hover:shadow-md">
      <div className="flex items-start justify-between gap-2">
        <span className="badge bg-surface-3 font-mono text-muted">{project.key}</span>
        <ProfileBadge access={access} />
      </div>
      <p className="mt-2.5 font-medium">{project.name}</p>
      {project.description && <p className="mt-1 line-clamp-2 text-sm text-muted">{project.description}</p>}
      {project.archived && <span className="badge mt-2 bg-surface-3 text-muted">{t('projects.archived')}</span>}
    </Link>
  );
}

function OpenExecutions({ items }: { items: OpenExecutionItem[] }) {
  return (
    <section className="card h-fit overflow-hidden">
      <h3 className="border-line border-b px-4 py-3 text-sm font-semibold">{t('dashboard.open_executions')}</h3>
      <ul className="divide-line divide-y">
        {items.map((item) => (
          <li key={item.execution.id}>
            <Link
              href={executionUrl(item.project.id, item.run.id, item.execution.id)} className="block px-4 py-3 hover:bg-surface-2"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-medium">{item.run.name}</span>
                {item.mine > 0 && (
                  <span className="badge shrink-0 bg-brand/15 text-brand-text">{t('dashboard.mine', item.mine)}</span>
                )}
              </div>
              <p className="mt-0.5 truncate text-xs text-muted">
                {item.project.name} · {t('runs.execution_number', item.execution.number)} · {executedCount(item.execution.progress)}/{item.execution.progress.total}
              </p>
              <ProgressBar progress={item.execution.progress} />
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

function PendingBugs({ items }: { items: PendingBugItem[] }) {
  return (
    <section className="card h-fit overflow-hidden">
      <h3 className="border-line border-b px-4 py-3 text-sm font-semibold">{t('dashboard.pending_bugs')}</h3>
      <ul className="divide-line divide-y">
        {items.map((item) => (
          <li key={item.bug.id}>
            <Link href={bugUrl(item.project.id, item.bug.id)} className="block px-4 py-3 hover:bg-surface-2">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-medium">{item.bug.title}</span>
                <SeverityBadge severity={item.bug.severity} />
              </div>
              <p className="mt-0.5 truncate text-xs text-muted">
                <span className="font-mono">{bugKey(item.project.key, item.bug.seq)}</span>
                {' '}
                · {item.project.name}
              </p>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
