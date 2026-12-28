import { DocsLayout } from '@/components/docs/layout.tsx';
import { DocChangeItem } from '@/components/docs/parts.tsx';
import { EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink } from '@/components/ui.tsx';
import { matchesChange, parseReportPeriod, periodStart, reportPeriods } from '@/lib/domain/index.ts';
import { docChanges } from '@/lib/service/index.ts';
import { loadDocsFrame, tagsOf } from '@/lib/web/docsframe.ts';
import { page, t } from '@/lib/web/page.ts';
import { projectUrl } from '@/lib/web/urls.ts';

// A linha do tempo: as mudanças no sistema registradas nas páginas.
export default page((viewed) => {
  const { app, user, query } = viewed;
  const frame = loadDocsFrame(viewed);
  const period = parseReportPeriod(query.get('period') || 'all');
  const version = query.get('version') ?? '';
  const tag = query.get('tag') ?? '';
  const url = projectUrl(frame.project.id, 'docs/changes');

  // As opções dos filtros saem de todas as mudanças, e não só das filtradas.
  const all = docChanges(app, user, frame.project.id);
  const filter = { tag, systemVersion: version, from: periodStart(period, app.now()) };
  const changes = all.filter((change) => matchesChange(filter, change.version));
  const versions = [...new Set(all.map((change) => change.version.systemVersion).filter(Boolean))];
  const tags = tagsOf(all.map((change) => change.version));
  return (
    <DocsLayout title={t('docs.changes')} frame={frame}>
      <BackLink href={projectUrl(frame.project.id, 'docs')} label={t('docs.title')} />
      <div className="card mb-4 p-5">
        <h2 className="text-lg font-semibold">{t('docs.changes')}</h2>
        <p className="mt-1 text-sm text-muted">{t('docs.changes_hint')}</p>
        {all.length > 0 && (
          <form method="get" className="mt-4 flex flex-wrap items-center gap-2">
            <select name="period" className="input w-auto" aria-label={t('reports.period')} defaultValue={period}>
              {reportPeriods.map((option) => <option key={option} value={option}>{t(`reports.period.${option}`)}</option>)}
            </select>
            {versions.length > 0 && (
              <select name="version" className="input w-auto" aria-label={t('runs.build')} defaultValue={version}>
                <option value="">{t('bugs.all_versions')}</option>
                {versions.map((option) => <option key={option} value={option}>{option}</option>)}
              </select>
            )}
            {tags.length > 0 && (
              <select name="tag" className="input w-auto" aria-label={t('cases.tags')} defaultValue={tag}>
                <option value="">{t('cases.all_tags')}</option>
                {tags.map((option) => <option key={option} value={option}>{option}</option>)}
              </select>
            )}
            <button type="submit" className="btn-secondary">{t('reports.apply')}</button>
            {(period !== 'all' || version || tag) && <Link href={url} className="btn-secondary">{t('cases.clear_filters')}</Link>}
          </form>
        )}
      </div>
      {changes.length > 0 ? (
        <ol className="card divide-line divide-y">
          {changes.map((change) => <DocChangeItem key={change.version.id} frame={frame} change={change} />)}
        </ol>
      ) : all.length > 0
        ? <EmptyState title={t('docs.no_changes_match')} text={t('docs.no_results_hint')} />
        : <EmptyState title={t('docs.no_changes_yet')} text={t('docs.no_changes_yet_hint')} />}
    </DocsLayout>
  );
});
