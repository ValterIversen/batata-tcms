import { Fragment, type ReactNode } from 'react';

import { moveDoc } from '@/app/projects/[projectId]/docs/actions.tsx';
import { Branch, SidePanel } from '@/components/client/disclosure.tsx';
import { DragAndDrop } from '@/components/client/dnd.tsx';
import { IconBook, IconPlus } from '@/components/icons.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import type { Heading } from '@/lib/docs/index.ts';
import { can, isPublished, type DocNode } from '@/lib/domain/index.ts';
import { cx } from '@/lib/web/cx.ts';
import { newDocUrl, startsOpen, type DocsFrame } from '@/lib/web/docsframe.ts';
import { t } from '@/lib/web/page.ts';
import { docUrl, projectUrl } from '@/lib/web/urls.ts';

export function DocsLayout({ title, frame, headings = [], children }: {
  title: string; frame: DocsFrame; headings?: Heading[]; children: ReactNode;
}) {
  return (
    <AppLayout title={title}>
      <DragAndDrop moves={{ doc: moveDoc.bind(null, frame.project.id) }}>
        <div className="grid items-start gap-4 lg:grid-cols-[17rem_1fr]">
          <div className="lg:sticky lg:top-20 lg:max-h-[calc(100vh-6rem)] lg:overflow-y-auto print:hidden">
            <SidePanel label={t('docs.pages')} icon={<IconBook />}>
              <DocTree frame={frame} />
              {headings.length > 1 && (
                <nav className="card p-3" aria-label={t('docs.on_page')}>
                  <h3 className="mb-1 px-2 text-xs font-semibold uppercase tracking-wide text-muted">{t('docs.on_page')}</h3>
                  {headings.map((heading) => (
                    <a
                      key={heading.id} href={`#${heading.id}`}
                      className={cx('block truncate rounded-lg px-2 py-1 text-sm text-muted hover:bg-surface-3 hover:text-body', heading.level === 3 && 'pl-5')}
                    >
                      {heading.text}
                    </a>
                  ))}
                </nav>
              )}
            </SidePanel>
          </div>
          <div className="min-w-0">{children}</div>
        </div>
      </DragAndDrop>
    </AppLayout>
  );
}

function DocTree({ frame }: { frame: DocsFrame }) {
  const { project, access, tree } = frame;
  const writes = can(access, 'docs.write');
  return (
    <nav className="card p-3" aria-label={t('docs.pages')}>
      <div className="mb-2 flex items-center justify-between px-1">
        <Link
          href={projectUrl(project.id, 'docs')} data-drop-target={writes ? 0 : undefined}
          className="text-xs font-semibold uppercase tracking-wide text-muted hover:text-body"
        >
          {t('docs.pages')}
        </Link>
        {writes && (
          <Link href={newDocUrl(project.id)} className="btn-secondary btn-sm" title={t('docs.new')} aria-label={t('docs.new')}>
            <IconPlus />
          </Link>
        )}
      </div>
      {tree.length === 0
        ? <p className="px-1 py-2 text-xs text-muted">{t('docs.empty_tree')}</p>
        : <ul className="flex flex-col gap-0.5">{tree.map((node) => <DocBranch key={node.page.id} frame={frame} node={node} />)}</ul>}
    </nav>
  );
}

function DocBranch({ frame, node }: { frame: DocsFrame; node: DocNode }) {
  const { page, children } = node;
  const projectId = frame.project.id;
  const current = page.id === frame.current;
  const drag = can(frame.access, 'docs.write') && {
    draggable: true, 'data-drag-kind': 'doc', 'data-drag-id': page.id, 'data-drop-target': page.id,
  };
  return (
    <Branch
      row={{ className: cx('group flex items-center rounded-lg hover:bg-surface-3', current && 'bg-surface-3'), ...drag }}
      label={t('docs.toggle', page.title)} open={startsOpen(frame, node)}
      nested={children.length > 0 && (
        <ul className="border-line ml-2.5 flex flex-col gap-0.5 border-l pl-1">
          {children.map((child) => <DocBranch key={child.page.id} frame={frame} node={child} />)}
        </ul>
      )}
    >
      <Link
        href={docUrl(projectId, page.id)} title={page.title} aria-current={current ? 'page' : undefined}
        className={cx('min-w-0 flex-1 truncate py-1.5 pr-2 text-sm', current && 'font-medium', !isPublished(page) && 'text-muted italic')}
      >
        {page.title}
      </Link>
      {page.pending && (
        <Link
          href={docUrl(projectId, page.id, 'proposal')} className="mr-1.5 size-2 shrink-0 rounded-full bg-brand"
          title={t('docs.has_proposal')}
        >
          <span className="sr-only">{t('docs.has_proposal')}</span>
        </Link>
      )}
    </Branch>
  );
}

// DocTrail são as páginas de cima da atual.
export const DocTrail = ({ frame: { project, trail } }: { frame: DocsFrame }) => trail.length > 0 && (
  <nav className="mb-2 flex flex-wrap items-center gap-x-1.5 text-xs text-muted" aria-label="Breadcrumb">
    {trail.map((page) => (
      <Fragment key={page.id}>
        <Link href={docUrl(project.id, page.id)} className="hover:text-body hover:underline">{page.title}</Link>
        <span aria-hidden="true">/</span>
      </Fragment>
    ))}
  </nav>
);
