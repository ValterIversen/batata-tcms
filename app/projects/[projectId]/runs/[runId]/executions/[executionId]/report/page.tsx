import { notFound } from 'next/navigation';

import { ExecutionTrail } from '@/app/projects/[projectId]/runs/shared.tsx';
import { BugStatusBadge, SeverityBadge } from '@/components/badges.tsx';
import { PrintButton } from '@/components/client/execution.tsx';
import { AppLayout, Logo } from '@/components/layout.tsx';
import { TagBadges } from '@/components/ui.tsx';
import { bugKey, caseKey, isImage, percent, severities, type Bug, type BugSummary, type Project } from '@/lib/domain/index.ts';
import { bugReport } from '@/lib/service/index.ts';
import { dateTime } from '@/lib/web/format.ts';
import { page, t } from '@/lib/web/page.ts';
import { attachmentUrl } from '@/lib/web/urls.ts';

// Os bugs de uma execução, prontos para imprimir ou salvar em PDF.
export default page(({ app, org, user, id }) => {
  const { project, run, execution, bugs, summary } = bugReport(app, user, id('executionId'));
  if (project.id !== id('projectId')) notFound();
  return (
    <AppLayout title={t('report.title')}>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2 print:hidden">
        <ExecutionTrail projectId={project.id} run={run} execution={execution} title={t('report.title')} />
        <PrintButton label={t('report.print')} />
      </div>
      <article className="card p-6 print:border-0 print:shadow-none">
        <header className="border-line flex items-start justify-between gap-4 border-b pb-4">
          <div>
            <h1 className="text-xl font-semibold">{t('report.title')}</h1>
            <p className="mt-1 text-sm text-muted">{project.name} · {run.name} · {t('runs.execution_number', execution.number)}</p>
            <div className="mt-2 flex flex-wrap gap-2 text-xs text-muted">
              {run.environment && <span>{t('runs.environment')}: {run.environment}</span>}
              {execution.build && <span>{t('runs.build')}: {execution.build}</span>}
              <span>{t('report.generated_at', dateTime(app.now()))}</span>
            </div>
          </div>
          <Logo size={45} org={org} />
        </header>
        {bugs.length === 0 ? <p className="py-8 text-center text-sm text-muted">{t('report.empty')}</p> : (
          <>
            <Summary summary={summary} />
            <div className="mt-6 space-y-5">{bugs.map((bug) => <BugSection key={bug.id} project={project} bug={bug} />)}</div>
          </>
        )}
      </article>
    </AppLayout>
  );
});

function Summary({ summary: { total, pendingCount, bySeverity } }: { summary: BugSummary }) {
  const slice = (count: number) => ({ width: `${percent(count, total)}%` });
  return (
    <section className="mt-5">
      <h2 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('report.summary')}</h2>
      <div className="mt-2 flex flex-wrap gap-4 text-sm">
        <span><strong>{total}</strong> {t('bugs.title')}</span>
        <span>{t('report.pending')}: <strong>{pendingCount}</strong></span>
        {severities.toReversed().map((severity) => bySeverity[severity] > 0 && (
          <span key={severity}>{t(`severity.${severity}`)}: <strong>{bySeverity[severity]}</strong></span>
        ))}
      </div>
      <div className="mt-3 flex h-1.5 overflow-hidden rounded-full bg-surface-3">
        <div className="bg-danger" style={slice(bySeverity.critical + bySeverity.high)} />
        <div className="bg-brand" style={slice(bySeverity.medium)} />
        <div className="bg-muted" style={slice(bySeverity.low)} />
      </div>
    </section>
  );
}

const Block = ({ title, text }: { title: string; text: string }) => text && (
  <div>
    <h4 className="text-xs font-semibold uppercase tracking-wide text-muted">{title}</h4>
    <p className="mt-1 whitespace-pre-wrap text-sm">{text}</p>
  </div>
);

function BugSection({ project, bug }: { project: Project; bug: Bug }) {
  const facts = [
    ['bugs.environment', bug.environment], ['bugs.found_version', bug.foundVersion], ['bugs.fixed_version', bug.fixedVersion],
    ['bugs.reporter', bug.reporterName], ['bugs.assignee', bug.assigneeName],
  ].filter(([, value]) => value);
  return (
    <section className="border-line break-inside-avoid rounded-lg border p-4">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-xs text-muted">{bugKey(project.key, bug.seq)}</span>
        <SeverityBadge severity={bug.severity} />
        <BugStatusBadge status={bug.status} />
        {bug.caseId && <span className="font-mono text-xs text-muted">{t('bugs.linked_case')}: {caseKey(project.key, bug.caseSeq)}</span>}
        <TagBadges tags={bug.tags} />
      </div>
      <h3 className="mt-2 font-semibold">{bug.title}</h3>
      {bug.description && <p className="mt-1 whitespace-pre-wrap text-sm">{bug.description}</p>}
      <div className="mt-3 space-y-3">
        <Block title={t('bugs.steps')} text={bug.steps} />
        <div className="grid gap-3 sm:grid-cols-2">
          <Block title={t('bugs.actual')} text={bug.actual} />
          <Block title={t('bugs.expected')} text={bug.expected} />
        </div>
      </div>
      {bug.attachments.length > 0 && (
        <div className="mt-3">
          <h4 className="text-xs font-semibold uppercase tracking-wide text-muted">{t('exec.attachments')}</h4>
          <div className="mt-2 flex flex-wrap gap-2">
            {bug.attachments.map((attachment) => (isImage(attachment) ? (
              <img
                key={attachment.id} src={attachmentUrl(attachment.id)} alt={attachment.filename}
                className="border-line h-28 rounded-lg border object-cover"
              />
            ) : (
              <a key={attachment.id} href={attachmentUrl(attachment.id)} className="text-xs text-brand-text hover:underline">
                {attachment.filename}
              </a>
            )))}
          </div>
        </div>
      )}
      <div className="mt-3 flex flex-wrap gap-3 text-xs text-muted">
        {facts.map(([label, value]) => <span key={label}>{t(label)}: {value}</span>)}
        {bug.externalLink && (
          <a href={bug.externalLink} target="_blank" rel="noopener noreferrer" className="break-all text-brand-text hover:underline">
            {bug.externalLink}
          </a>
        )}
      </div>
    </section>
  );
}
