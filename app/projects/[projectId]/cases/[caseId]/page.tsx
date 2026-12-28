import { notFound } from 'next/navigation';

import {
  archiveCase, confirmDocs, deleteCase, duplicateCase, markReady, moveCase, newDraft, restoreCase,
} from '@/app/projects/[projectId]/cases/actions.tsx';
import { PriorityBadge, StatusBadge } from '@/components/badges.tsx';
import { Form } from '@/components/client/form.tsx';
import { DocsFor } from '@/components/docs/parts.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { CaseAccounts, TagBadges, ViaBadge } from '@/components/ui.tsx';
import {
  can, caseKey, isEditable, lastReview,
  type Access, type CaseVersion, type Project, type SuiteNode, type TestCase,
} from '@/lib/domain/index.ts';
import { docsForTags, getCase, getProject, listSuitesFlat } from '@/lib/service/index.ts';
import { suiteLabel } from '@/lib/web/casefilter.ts';
import { cx } from '@/lib/web/cx.ts';
import { current, page, t } from '@/lib/web/page.ts';
import { caseUrl, caseVersionUrl } from '@/lib/web/urls.ts';

interface Props {
  project: Project;
  access: Access;
  testCase: TestCase;
  version: CaseVersion;
}

export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const { case: testCase, version, history } = getCase(app, user, id('caseId'), Number(query.get('version')) || undefined);
  // Impede abrir um caso de outro projeto pelo endereço.
  if (testCase.projectId !== project.id) notFound();
  const suites = listSuitesFlat(app, user, project.id);
  const data = { project, access, testCase, version };
  return (
    <AppLayout title={version.title}>
      <div className="grid gap-4 lg:grid-cols-[1fr_16rem]">
        <div className="min-w-0 space-y-4">
          <Header {...data} suiteName={suites.find(({ suite }) => suite.id === testCase.suiteId)?.suite.name ?? ''} />
          <Content version={version} />
        </div>
        <div className="space-y-4">
          {can(access, 'cases.manage') && <Actions {...data} suites={suites} />}
          <div className="card p-4">
            <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted">{t('cases.history')}</h3>
            <ul className="flex flex-col gap-1">
              {history.map((other) => (
                <li key={other.id}>
                  <Link
                    href={caseVersionUrl(project.id, testCase.id, other.id)}
                    className={cx('flex items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-sm hover:bg-surface-3', other.id === version.id && 'bg-surface-3')}
                  >
                    <span>v{other.version}</span>
                    <StatusBadge status={other.status} />
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </div>
    </AppLayout>
  );
});

function Header({ project, access, testCase, version, suiteName }: Props & { suiteName: string }) {
  const { app, user } = current();
  return (
    <div className="card p-5">
      <div className="flex flex-wrap items-center gap-2">
        <span className="badge bg-surface-3 font-mono text-muted">{caseKey(project.key, testCase.seq)}</span>
        <StatusBadge status={version.status} />
        <PriorityBadge priority={version.priority} />
        {version.typeName && <span className="badge bg-surface-3 text-muted">{version.typeName}</span>}
        <span className="badge bg-surface-3 text-muted">{version.automated ? t('cases.automated') : t('cases.manual')}</span>
        {testCase.archived && <span className="badge bg-danger/10 text-danger">{t('projects.archived')}</span>}
        <ViaBadge via={version.via} />
      </div>
      <h2 className="mt-3 text-lg font-semibold">{version.title}</h2>
      <p className="mt-1 text-sm text-muted">{t('suites.one')}: {suiteName} · {t('cases.version')} {version.version}</p>
      {version.description && <p className="mt-3 whitespace-pre-wrap text-sm">{version.description}</p>}
      {version.tags.length > 0 && <div className="mt-3 flex flex-wrap gap-1.5"><TagBadges tags={version.tags} /></div>}
      <DocsFor
        projectId={project.id} related={docsForTags(app, user, project.id, version.tags)} since={lastReview(version)}
        confirm={can(access, 'cases.manage') ? confirmDocs.bind(null, project.id, testCase.id, version.id) : undefined}
      />
      {!isEditable(version.status) && <p className="mt-4 rounded-lg bg-surface-2 px-3.5 py-2.5 text-xs text-muted">{t('cases.read_only')}</p>}
    </div>
  );
}

const Content = ({ version }: { version: CaseVersion }) => (
  <>
    {version.preconditions && (
      <div className="card p-5">
        <h3 className="mb-2 text-sm font-semibold uppercase tracking-wide text-muted">{t('cases.preconditions')}</h3>
        <p className="whitespace-pre-wrap text-sm">{version.preconditions}</p>
      </div>
    )}
    {(version.testData || version.accounts.length > 0) && (
      <div className="card space-y-3 p-5">
        <h3 className="text-sm font-semibold uppercase tracking-wide text-muted">{t('cases.test_data')}</h3>
        {version.testData && <p className="whitespace-pre-wrap text-sm">{version.testData}</p>}
        <CaseAccounts accounts={version.accounts} />
      </div>
    )}
    <div className="card overflow-hidden">
      <h3 className="border-line border-b px-5 py-3 text-sm font-semibold uppercase tracking-wide text-muted">{t('cases.steps')}</h3>
      <table className="w-full">
        <thead className="border-line border-b bg-surface-2">
          <tr>
            <th className="table-header w-10">#</th>
            <th className="table-header">{t('cases.step_action')}</th>
            <th className="table-header">{t('cases.step_expected')}</th>
          </tr>
        </thead>
        <tbody className="divide-line divide-y">
          {version.steps.map((step, i) => (
            <tr key={i}>
              <td className="table-cell text-xs text-muted">{i + 1}</td>
              <td className="table-cell whitespace-pre-wrap">{step.action}</td>
              <td className="table-cell whitespace-pre-wrap text-muted">{step.expected}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  </>
);

function Actions({ project, access, testCase, version, suites }: Props & { suites: SuiteNode[] }) {
  const ids = [project.id, testCase.id] as const;
  return (
    <div className="card flex flex-col gap-2 p-4">
      {isEditable(version.status) ? (
        <>
          <Link href={caseUrl(...ids, 'versions', version.id, 'edit')} className="btn-primary">{t('common.edit')}</Link>
          <Form action={markReady.bind(null, ...ids, version.id)}>
            <button type="submit" className="btn-secondary w-full">{t('cases.mark_ready')}</button>
          </Form>
        </>
      ) : (
        <Form action={newDraft.bind(null, ...ids, version.id)}>
          <button type="submit" className="btn-primary w-full">{t('cases.new_draft')}</button>
        </Form>
      )}
      <Form action={duplicateCase.bind(null, ...ids)}>
        <button type="submit" className="btn-secondary w-full">{t('cases.duplicate')}</button>
      </Form>
      <Form action={moveCase.bind(null, ...ids)} className="border-line border-t pt-2">
        <label className="mb-1 block text-xs text-muted" htmlFor="move_suite">{t('cases.move')}</label>
        <div className="flex gap-2">
          <select id="move_suite" name="suite_id" className="input py-1.5 text-sm" defaultValue={testCase.suiteId}>
            {suites.map((node) => <option key={node.suite.id} value={node.suite.id}>{suiteLabel(node)}</option>)}
          </select>
          <button type="submit" className="btn-secondary btn-sm">{t('common.save')}</button>
        </div>
      </Form>
      <div className="border-line flex gap-2 border-t pt-2">
        {testCase.archived ? (
          <>
            <Form action={restoreCase.bind(null, ...ids)} className="flex-1">
              <button type="submit" className="btn-secondary btn-sm w-full">{t('common.restore')}</button>
            </Form>
            {can(access, 'project.manage') && (
              <Form action={deleteCase.bind(null, ...ids)} confirm={t('common.confirm_delete')} className="flex-1">
                <button type="submit" className="btn-danger btn-sm w-full">{t('common.delete')}</button>
              </Form>
            )}
          </>
        ) : (
          <Form action={archiveCase.bind(null, ...ids)} className="flex-1">
            <button type="submit" className="btn-secondary btn-sm w-full">{t('common.archive')}</button>
          </Form>
        )}
      </div>
    </div>
  );
}
