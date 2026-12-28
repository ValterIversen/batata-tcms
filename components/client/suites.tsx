'use client';

import { useEffect, useRef, useState, type ReactNode } from 'react';

import { useDismiss } from './disclosure.tsx';
import { Form } from './form.tsx';
import { archiveSuite, createSuite, deleteSuite, renameSuite, restoreSuite } from '@/app/projects/[projectId]/cases/actions.tsx';
import { IconPlus } from '@/components/icons.tsx';
import { Link } from '@/components/link.tsx';
import { cx } from '@/lib/web/cx.ts';

// SuiteItem é uma suíte como a árvore precisa dela. Vai enxuta porque um projeto grande tem
// milhares.
export interface SuiteItem {
  id: number;
  name: string;
  count: number;
  archived?: true;
  // open diz que as subsuítes já aparecem.
  open?: true;
  children?: SuiteItem[];
}

export type SuiteLabels = Record<
  'title' | 'all' | 'name' | 'fresh' | 'create' | 'empty' | 'toggle' | 'actions' | 'rename' | 'save' | 'sub' | 'archive' | 'restore'
  | 'remove' | 'confirmArchive' | 'confirmDelete', string
>;

interface Props {
  projectId: number;
  suites: SuiteItem[];
  // total é a contagem do projeto inteiro.
  total: number;
  selected: number;
  archived: boolean;
  // manages libera criar, arrastar e o menu de cada suíte.
  manages: boolean;
  labels: SuiteLabels;
}

type OpenMenu = (suite: SuiteItem, button: HTMLElement) => void;

// SuitePanel é a árvore de suítes, que também recebe os itens arrastados.
export function SuitePanel(props: Props) {
  const { projectId, suites, total, manages, labels } = props;
  const [creating, setCreating] = useState(false);
  const [menu, setMenu] = useState<{ suite: SuiteItem; top: number; left: number } | null>(null);

  const openMenu: OpenMenu = (suite, button) => {
    if (menu?.suite === suite) return setMenu(null);
    const box = button.getBoundingClientRect();
    // O menu não pode sair da tela por baixo.
    setMenu({ suite, top: Math.min(box.bottom + 4, window.innerHeight - 260), left: Math.max(8, box.right - 256) });
  };

  return (
    <aside className="card h-fit p-3">
      <div className="mb-2 flex items-center justify-between px-1">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-muted">{labels.title}</h3>
        {manages && (
          <button
            type="button" className="btn-secondary btn-sm" onClick={() => setCreating(!creating)} title={labels.fresh} aria-label={labels.fresh}
            aria-expanded={creating}
          >
            <IconPlus />
          </button>
        )}
      </div>
      {creating && (
        <Form id="new-suite" action={createSuite.bind(null, projectId, 0)} className="mb-2 flex gap-1 px-1">
          <input type="text" name="name" className="input py-1.5 text-sm" placeholder={labels.name} aria-label={labels.name} required autoFocus />
          <button type="submit" className="btn-secondary btn-sm">{labels.create}</button>
        </Form>
      )}
      <nav className="flex flex-col gap-0.5">
        <Row {...props} suite={{ id: 0, name: labels.all, count: total }} depth={0} openMenu={openMenu} />
        {suites.map((suite) => <Node key={suite.id} {...props} suite={suite} depth={0} openMenu={openMenu} />)}
      </nav>
      {suites.length === 0 && <p className="px-2 py-3 text-xs text-muted">{labels.empty}</p>}
      {menu && <SuiteMenu key={menu.suite.id} {...menu} projectId={projectId} labels={labels} close={() => setMenu(null)} />}
    </aside>
  );
}

interface NodeProps extends Props {
  suite: SuiteItem;
  depth: number;
  openMenu: OpenMenu;
}

// Node desenha a suíte e, abaixo dela, as subsuítes, que abrem e fecham.
function Node(props: NodeProps) {
  const { suite, depth, labels } = props;
  const [open, setOpen] = useState(Boolean(suite.open));
  if (!suite.children) return <Row {...props} toggle={<span className="w-5 shrink-0" />} />;
  return (
    <>
      <Row
        {...props}
        toggle={(
          <button
            type="button" className="flex h-6 w-5 shrink-0 items-center justify-center rounded text-muted hover:text-body"
            onClick={() => setOpen(!open)} aria-expanded={open} aria-label={labels.toggle.replace('{suite}', suite.name)}
          >
            <span className={cx('text-[10px] transition-transform', open && 'rotate-90')}>▶</span>
          </button>
        )}
      />
      {/* As fechadas nem são montadas: em um projeto grande são milhares. */}
      {open && (
        <div className="flex flex-col gap-0.5">
          {suite.children.map((child) => <Node key={child.id} {...props} suite={child} depth={depth + 1} />)}
        </div>
      )}
    </>
  );
}

// Row é uma linha da árvore. A de id zero representa o projeto inteiro.
function Row({ projectId, suite, depth, selected, archived, manages, labels, openMenu, toggle }: NodeProps & { toggle?: ReactNode }) {
  const { id, name, count } = suite;
  const query = new URLSearchParams({ ...(id && { suite: String(id) }), ...(archived && { archived: '1' }) });
  const drag = manages && id > 0 && !suite.archived && { draggable: true, 'data-drag-kind': 'suite', 'data-drag-id': id };
  return (
    <div
      className={cx('flex items-center rounded-lg', selected === id && 'bg-surface-3', suite.archived && 'opacity-60')}
      style={depth ? { paddingLeft: depth * 14 } : undefined} data-drop-target={manages && !suite.archived ? id : undefined} {...drag}
    >
      {toggle}
      <Link
        href={`/projects/${projectId}/cases${query.size ? `?${query}` : ''}`} aria-current={selected === id ? 'page' : undefined}
        className={cx('flex min-w-0 flex-1 items-center gap-1.5 py-1.5 pr-2 text-sm', !toggle && 'pl-2')}
      >
        <span className="truncate">{name}</span>
        <span className="ml-auto shrink-0 text-xs text-muted">{count}</span>
      </Link>
      {manages && id > 0 && (
        <button
          type="button" className="rounded px-1.5 py-1 text-muted hover:bg-surface hover:text-body" data-suite-menu
          onClick={(event) => {
            // Sem isto, o mesmo clique que abre o menu contaria como um clique fora dele.
            event.stopPropagation();
            openMenu(suite, event.currentTarget);
          }}
          aria-label={`${labels.actions}: ${name}`}
        >
          ···
        </button>
      )}
    </div>
  );
}

// SuiteMenu traz renomear, criar subsuíte, arquivar e, nas vazias, excluir. Uma suíte
// arquivada só pode ser restaurada.
function SuiteMenu({ projectId, suite, top, left, labels, close }: {
  projectId: number; suite: SuiteItem; top: number; left: number; labels: SuiteLabels; close: () => void;
}) {
  const element = useDismiss<HTMLDivElement>(true, close);
  const dismiss = useRef(close);
  // O menu fica preso à tela, então rolar o deixaria longe da suíte dele.
  useEffect(() => {
    const leave = () => dismiss.current();
    window.addEventListener('scroll', leave);
    window.addEventListener('resize', leave);
    return () => {
      window.removeEventListener('scroll', leave);
      window.removeEventListener('resize', leave);
    };
  }, []);

  const { id, name, count, children } = suite;
  return (
    <div ref={element} id="suite-menu" className="card fixed z-30 w-64 space-y-3 p-3 text-sm" style={{ top, left }}>
      {suite.archived ? (
        <Form action={restoreSuite.bind(null, projectId, id)}>
          <button type="submit" className="btn-secondary btn-sm w-full">{labels.restore}</button>
        </Form>
      ) : (
        <>
          <Form action={renameSuite.bind(null, projectId, id)}>
            <label className="mb-1 block text-xs text-muted" htmlFor="suite-rename">{labels.rename}</label>
            <div className="flex gap-1">
              <input id="suite-rename" type="text" name="name" className="input py-1.5 text-sm" defaultValue={name} required />
              <button type="submit" className="btn-secondary btn-sm">{labels.save}</button>
            </div>
          </Form>
          <Form action={createSuite.bind(null, projectId, id)}>
            <label className="mb-1 block text-xs text-muted" htmlFor="suite-sub">{labels.sub}</label>
            <div className="flex gap-1">
              <input id="suite-sub" type="text" name="name" className="input py-1.5 text-sm" placeholder={labels.name} required />
              <button type="submit" className="btn-secondary btn-sm">{labels.create}</button>
            </div>
          </Form>
          <Form action={archiveSuite.bind(null, projectId, id)} confirm={labels.confirmArchive}>
            <button type="submit" className="btn-secondary btn-sm w-full">{labels.archive}</button>
          </Form>
          {count === 0 && !children && (
            <Form action={deleteSuite.bind(null, projectId, id)} confirm={labels.confirmDelete}>
              <button type="submit" className="btn-danger btn-sm w-full">{labels.remove}</button>
            </Form>
          )}
        </>
      )}
    </div>
  );
}
