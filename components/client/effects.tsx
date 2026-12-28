'use client';

import { useEffect, useRef, type ReactNode } from 'react';

import { flashCookie } from '@/lib/web/flash.ts';

// ForgetFlash apaga a mensagem já mostrada, para ela não voltar na próxima tela.
export function ForgetFlash() {
  useEffect(() => {
    document.cookie = `${flashCookie}=; path=/; max-age=0`;
  }, []);
  return null;
}

// Theme aplica o tema quando a pessoa o troca. Ao abrir a página, quem decide é o script
// do <head>, antes da primeira pintura.
export function Theme({ preference }: { preference: string }) {
  useEffect(() => {
    const dark = preference === 'dark' || (preference === 'system' && matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  }, [preference]);
  return null;
}

// ScrollToEnd deixa o gráfico rolar de lado em tela estreita e abre no fim dele, onde está
// o mais recente.
export function ScrollToEnd({ children }: { children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    box.current!.scrollLeft = box.current!.scrollWidth;
  }, []);
  return <div ref={box} className="relative overflow-x-auto">{children}</div>;
}
