'use client';

import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from 'react';

import { IconChevron } from '@/components/icons.tsx';
import { cx } from '@/lib/web/cx.ts';

interface BranchProps {
  // row são os atributos da linha, como os de arrastar.
  row: ComponentProps<'div'>;
  // label diz o que o botão abre, para quem usa leitor de tela.
  label: string;
  open: boolean;
  // nested são os itens de dentro. Sem eles, não há o que abrir.
  nested: ReactNode;
  children: ReactNode;
}

// Branch é um item de árvore, que abre e fecha o que está dentro dele.
export function Branch({ row, label, open: initial, nested, children }: BranchProps) {
  const [open, setOpen] = useState(initial);
  return (
    <li>
      <div {...row}>
        {nested ? (
          <button
            type="button" className="flex h-8 w-5 shrink-0 items-center justify-center text-muted hover:text-body"
            onClick={() => setOpen(!open)} aria-expanded={open} aria-label={label}
          >
            <span className={cx('transition-transform', open && 'rotate-90')}><IconChevron /></span>
          </button>
        ) : <span className="w-5 shrink-0" />}
        {children}
      </div>
      {nested && <div hidden={!open}>{nested}</div>}
    </li>
  );
}

// useDismiss avisa quando a pessoa clica fora do elemento ou aperta Esc.
export function useDismiss<T extends HTMLElement>(open: boolean, dismiss: () => void) {
  const element = useRef<T>(null);
  useEffect(() => {
    if (!open) return;
    const click = (event: MouseEvent) => {
      if (!element.current?.contains(event.target as Node)) dismiss();
    };
    const press = (event: KeyboardEvent) => {
      if (event.key === 'Escape') dismiss();
    };
    document.addEventListener('click', click);
    document.addEventListener('keydown', press);
    return () => {
      document.removeEventListener('click', click);
      document.removeEventListener('keydown', press);
    };
  });
  return element;
}

// Menu guarda as ações menos usadas de uma tela atrás de um botão.
export function Menu({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const element = useDismiss<HTMLDivElement>(open, () => setOpen(false));
  return (
    <div className="relative" ref={element}>
      <button type="button" className="btn-secondary btn-sm" onClick={() => setOpen(!open)} aria-expanded={open} aria-label={label}>
        ···
      </button>
      {open && <div className="card absolute right-0 z-20 mt-1 flex w-56 flex-col p-1.5 text-sm">{children}</div>}
    </div>
  );
}

// SidePanel recolhe, em tela estreita, o que fica ao lado do conteúdo.
export function SidePanel({ label, icon, children }: { label: string; icon: ReactNode; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn-secondary w-full lg:hidden" onClick={() => setOpen(!open)} aria-expanded={open}>
        {icon}
        {label}
      </button>
      <div
        className={cx('mt-2 space-y-3 lg:mt-0 lg:block', !open && 'hidden')}
        // Um link do sumário leva ao texto, que está embaixo do painel aberto.
        onClick={(event) => (event.target as Element).closest('a[href^="#"]') && setOpen(false)}
      >
        {children}
      </div>
    </>
  );
}

// Tabs alterna entre conteúdos do mesmo lugar.
export function Tabs({ tabs }: { tabs: { label: string; content: ReactNode }[] }) {
  const [active, setActive] = useState(0);
  return (
    <>
      <div className="border-line mb-4 mt-5 flex gap-1 border-b pb-2">
        {tabs.map(({ label }, i) => <TabButton key={label} active={i === active} onClick={() => setActive(i)}>{label}</TabButton>)}
      </div>
      {tabs.map(({ label, content }, i) => <div key={label} hidden={i !== active}>{content}</div>)}
    </>
  );
}

export const TabButton = ({ active, ...props }: { active: boolean } & ComponentProps<'button'>) => (
  <button
    type="button" className={cx('btn-sm rounded-lg font-medium', active ? 'bg-surface-3' : 'text-muted hover:text-body')} aria-pressed={active}
    {...props}
  />
);
