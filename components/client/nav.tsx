'use client';

import { usePathname } from 'next/navigation';
import { useEffect, type ReactNode } from 'react';

import { Link } from '@/components/link.tsx';
import { cx } from '@/lib/web/cx.ts';
import { isActive, projectCookie, switchUrl, type ProjectChoice } from '@/lib/web/sections.ts';

// NavLink é um item da lateral, destacado quando a tela dele está aberta.
export function NavLink({ href, label, icon }: { href: string; label: string; icon: ReactNode }) {
  const active = isActive(usePathname(), href);
  return (
    <Link href={href} className={cx('nav-link', active && 'nav-link-active')} aria-current={active ? 'page' : undefined}>
      <span className="text-muted">{icon}</span>
      {label}
    </Link>
  );
}

// MenuButton abre a lateral em telas estreitas.
export function MenuButton({ menu, children }: { menu: string; children: ReactNode }) {
  return (
    <button
      type="button" className="btn-secondary btn-sm lg:hidden" aria-label="Menu" aria-controls={menu}
      onClick={() => document.getElementById(menu)?.classList.toggle('!block')}
    >
      {children}
    </button>
  );
}

// ProjectOption leva para a mesma seção em outro projeto.
export function ProjectOption({ choice, selected, children }: { choice: ProjectChoice; selected: boolean; children: ReactNode }) {
  return (
    <Link
      href={switchUrl(usePathname(), choice)}
      className={cx('flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-sm hover:bg-surface-3', selected && 'bg-surface-3')}
    >
      <span className="min-w-0">
        <span className="block truncate">{choice.name}</span>
        <span className="block font-mono text-xs text-muted">{choice.key}</span>
      </span>
      {children}
    </Link>
  );
}

// RememberProject guarda o projeto aberto para as telas que não são de projeto nenhum.
export function RememberProject({ id }: { id: number }) {
  useEffect(() => {
    document.cookie = `${projectCookie}=${id}; path=/; max-age=${90 * 24 * 60 * 60}; samesite=lax`;
  }, [id]);
  return null;
}
