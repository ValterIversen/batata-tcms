import { notFound } from 'next/navigation';

import { attachToBug, changeStatus, deleteBug } from '@/app/projects/[projectId]/bugs/actions.ts';
import { BugStatusBadge, SeverityBadge } from '@/components/badges.tsx';
import { Form } from '@/components/client/form.tsx';
import { DocsFor } from '@/components/docs/parts.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { AttachForm, AttachmentList, TagBadges, VersionInput, ViaBadge } from '@/components/ui.tsx';
import {
  bugKey, bugMoves, can, canEditBug, caseKey, isCreation, isPending, isReopening,
  type Bug, type BugEvent, type BugStatus, type Project,
} from '@/lib/domain/index.ts';
import { bugHistory, docsForTags, getBug, getExecution, getProject, listVersions } from '@/lib/service/index.ts';
import { longDate } from '@/lib/web/format.ts';
import { current, page, t } from '@/lib/web/page.ts';
import { bugUrl, caseUrl, executionCaseUrl, executionUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id }) => {
  const { project } = getProject(app, user, id('projectId'));
  const { bug, access } = getBug(app, user, id('bugId'));
  if (bug.projectId !== project.id) notFound();
  const canEdit = canEditBug(access, bug, user.id);
  return (
    <AppLayout title={bug.title}>
      <div className="grid gap-4 lg:grid-cols-[1fr_18rem]">
        <div className="min-w-0 space-y-4">
          <div className="card p-5">
            <div className="flex flex-wrap items-center gap-2">
              <span className="badge bg-surface-3 font-mono text-muted">{bugKey(project.key, bug.seq)}</span>
              <SeverityBadge severity={bug.severity} />
              <BugStatusBadge status={bug.status} />
              {bug.environment && <span className="badge bg-surface-3 text-muted">{bug.environment}</span>}
              <TagBadges tags={bug.tags} />
            </div>
            <h2 className="mt-3 text-lg font-semibold">{bug.title}</h2>
            {bug.description && <p className="mt-2 whitespace-pre-wrap text-sm">{bug.description}</p>}
            <DocsFor projectId={project.id} related={docsForTags(app, user, project.id, bug.tags)} />
          </div>
          <BugSection title={t('bugs.steps')} content={bug.steps} />
          <div className="grid gap-4 sm:grid-cols-2">
            <BugSection title={t('bugs.actual')} content={bug.actual} />
            <BugSection title={t('bugs.expected')} content={bug.expected} />
          </div>
          <BugAttachments bug={bug} canEdit={canEdit} />
          <BugHistory events={bugHistory(app, user, bug.id)} />
        </div>
        <div className="space-y-4">
          <BugStatusForm bug={bug} moves={bugMoves(access, bug, user.id)} />
          <BugMeta project={project} bug={bug} />
          {canEdit && (
            <div className="card flex flex-col gap-2 p-4">
              <Link href={bugUrl(project.id, bug.id, 'edit')} className="btn-secondary">{t('common.edit')}</Link>
              {can(access, 'project.manage') && (
                <Form action={deleteBug.bind(null, project.id, bug.id)} confirm={t('common.confirm_delete')}>
                  <button type="submit" className="btn-danger w-full">{t('common.delete')}</button>
                </Form>
              )}
            </div>
          )}
        </div>
      </div>
    </AppLayout>
  );
});

function BugSection({ title, content }: { title: string; content: string }) {
  return (
    content && (
      <div className="card p-5">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">{title}</h3>
        <p className="mt-2 whitespace-pre-wrap text-sm">{content}</p>
      </div>
    )
  );
}

function BugMeta({ project, bug }: { project: Project; bug: Bug }) {
  const { app, user } = current();
  const origin = bug.executionId ? getExecution(app, user, bug.executionId) : null;
  return (
    <div className="card space-y-3 p-4 text-sm">
      {bug.reporterName && (
        <div>
          <p className="text-xs text-muted">{t('bugs.reporter')}</p>
          <p>{bug.reporterName}</p>
        </div>
      )}
      <div>
        <p className="text-xs text-muted">{t('bugs.assignee')}</p>
        {bug.assigneeName ? <p>{bug.assigneeName}</p> : <p className="text-muted">{t('bugs.unassigned')}</p>}
      </div>
      {bug.caseId && (
        <div>
          <p className="text-xs text-muted">{t('bugs.linked_case')}</p>
          <Link href={caseUrl(project.id, bug.caseId)} className="font-mono text-xs hover:underline">
            {caseKey(project.key, bug.caseSeq)}
          </Link>
        </div>
      )}
      {origin && (
        <div>
          <p className="text-xs text-muted">{t('bugs.linked_execution')}</p>
          <Link href={bug.caseId
                ? executionCaseUrl(project.id, origin.run.id, origin.execution.id, bug.caseId)
                : executionUrl(project.id, origin.run.id, origin.execution.id)} className="hover:underline">
            {origin.run.name} · {t('runs.execution_number', origin.execution.number)}
          </Link>
        </div>
      )}
      {bug.foundVersion && (
        <div>
          <p className="text-xs text-muted">{t('bugs.found_version')}</p>
          <p className="font-mono text-xs">{bug.foundVersion}</p>
        </div>
      )}
      {bug.fixedVersion && (
        <div>
          <p className="text-xs text-muted">{t('bugs.fixed_version')}</p>
          <p className="font-mono text-xs">{bug.fixedVersion}</p>
        </div>
      )}
      {bug.externalLink && (
        <div>
          <p className="text-xs text-muted">{t('bugs.external_link')}</p>
          <a
            href={bug.externalLink} target="_blank" rel="noopener noreferrer"
            className="break-all text-brand-text hover:underline"
          >
            {bug.externalLink}
          </a>
        </div>
      )}
    </div>
  );
}

function BugAttachments({ bug, canEdit }: { bug: Bug; canEdit: boolean }) {
  return (
    (bug.attachments.length > 0 || canEdit) && (
      <div className="card p-5">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('bugs.evidence')}</h3>
        <AttachmentList attachments={bug.attachments} canDelete={canEdit} />
        {canEdit && <AttachForm action={attachToBug.bind(null, bug.projectId, bug.id)} />}
      </div>
    )
  );
}

// BugStatusForm leva o bug à próxima situação com um clique. A observação entra
// no histórico.
function BugStatusForm({ bug, moves }: { bug: Bug; moves: BugStatus[] }) {
  const { app, user } = current();
  return (
    moves.length > 0 && (
      <Form action={changeStatus.bind(null, bug.projectId, bug.id)} className="card space-y-3 p-4">
        <h3 className="text-sm font-semibold">{bug.status === 'resolved' ? t('bugs.retest') : t('bugs.change_status')}</h3>
        {isPending(bug.status) && (
          <div>
            <label className="label text-xs" htmlFor="fixed_version">{t('bugs.fixed_version')}</label>
            <VersionInput id="fixed_version" versions={listVersions(app, user, bug.projectId)} className="input py-1.5 text-sm" />
          </div>
        )}
        <div>
          <label className="label text-xs" htmlFor="note">
            {t('bugs.note')}{' '}
            <span className="font-normal text-muted">({t('common.optional')})</span>
          </label>
          <textarea id="note" name="note" rows={2} className="input text-sm" />
        </div>
        <div className="flex flex-col gap-2">
          {moves.map((status) => (
            <button key={status} type="submit" name="status" value={status} className={moveClass(bug.status, status)}>
              {moveLabel(bug.status, status)}
            </button>
          ))}
        </div>
      </Form>
    )
  );
}

// moveLabel é o texto do botão que leva o bug à próxima situação. Depois de resolvido, as
// opções falam do reteste.
function moveLabel(from: BugStatus, to: BugStatus): string {
  if (from === 'resolved' && to === 'closed') return t('bugs.retest_passed');
  if (from === 'resolved' && to === 'open') return t('bugs.retest_failed');
  return !isPending(from) && to === 'open' ? t('bugs.reopen') : t(`bugstatus.${to}`);
}

function moveClass(from: BugStatus, to: BugStatus): string {
  if (to === 'resolved' || (from === 'resolved' && to === 'closed')) return 'btn-primary';
  return from === 'resolved' && to === 'open' ? 'btn-danger' : 'btn-secondary';
}

function BugHistory({ events }: { events: BugEvent[] }) {
  return (
    events.length > 0 && (
      <div className="card p-5">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('bugs.history')}</h3>
        <ol className="mt-3 space-y-3">
          {events.map((event, i) => (
            <li key={i} className="text-sm">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span className="font-medium">{eventLabel(event)}</span>
                {event.userName && <span className="text-muted">{event.userName}</span>}
                <span className="text-xs text-muted">{longDate(event.createdAt)}</span>
                <ViaBadge via={event.via} />
              </div>
              {event.note && <p className="mt-0.5 whitespace-pre-wrap text-muted">{event.note}</p>}
            </li>
          ))}
        </ol>
      </div>
    )
  );
}

// eventLabel descreve a mudança no histórico.
function eventLabel(event: BugEvent): string {
  if (isCreation(event)) return t('bugs.event_created');
  return isReopening(event) ? t('bugs.event_reopened') : t(`bugstatus.${event.to}`);
}
