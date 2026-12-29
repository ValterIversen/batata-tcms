import { percent, type BugStatus, type CaseStatus, type Priority, type Progress, type Severity } from '@/lib/domain/index.ts';
import { t } from '@/lib/web/page.ts';

const quiet = 'bg-surface-3 text-muted';
const brand = 'bg-brand/15 text-brand-text';
const good = 'bg-accent/15 text-accent-text';
const bad = 'bg-danger/10 text-danger';

const priorityColor: Record<Priority, string> = { low: quiet, medium: quiet, high: brand, critical: bad };
const caseStatusColor: Record<CaseStatus, string> = { draft: quiet, ready: good, obsolete: bad };
const severityColor: Record<Severity, string> = { low: quiet, medium: brand, high: bad, critical: bad };
const bugStatusColor: Record<BugStatus, string> = { open: bad, in_progress: brand, resolved: good, closed: quiet, not_a_bug: quiet };

export const PriorityBadge = ({ priority }: { priority: Priority }) => (
  <span className={`badge ${priorityColor[priority]}`}>{t(`priority.${priority}`)}</span>
);

export const StatusBadge = ({ status }: { status: CaseStatus }) => (
  <span className={`badge ${caseStatusColor[status]}`}>{t(`status.${status}`)}</span>
);

export const SeverityBadge = ({ severity }: { severity: Severity }) => (
  <span className={`badge ${severityColor[severity]}`}>{t(`severity.${severity}`)}</span>
);

export const BugStatusBadge = ({ status }: { status: BugStatus }) => (
  <span className={`badge ${bugStatusColor[status]}`}>{t(`bugstatus.${status}`)}</span>
);

// ProgressBar desenha a distribuição dos resultados em uma barra única.
export const ProgressBar = ({ progress }: { progress: Progress }) => (
  <div className="mt-2 flex h-1.5 overflow-hidden rounded-full bg-surface-3" role="img">
    <div className="bg-passed" style={{ width: `${percent(progress.passed, progress.total)}%` }} />
    <div className="bg-danger" style={{ width: `${percent(progress.failed, progress.total)}%` }} />
    <div className="bg-blocked" style={{ width: `${percent(progress.blocked, progress.total)}%` }} />
    <div className="bg-muted" style={{ width: `${percent(progress.skipped, progress.total)}%` }} />
  </div>
);
