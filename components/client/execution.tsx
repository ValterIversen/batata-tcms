'use client';

import { useEffect } from 'react';

const shortcuts: Record<string, string> = { p: 'passed', f: 'failed', b: 'blocked', s: 'skipped' };

// Shortcuts liga as teclas que marcam o resultado e passam para o próximo caso. Quem está
// escrevendo em um campo não é interrompido.
export function Shortcuts() {
  useEffect(() => {
    const press = (event: KeyboardEvent) => {
      // Segurar a tecla repete o evento, e a repetição marcaria também o caso seguinte.
      if (event.repeat || event.ctrlKey || event.metaKey || event.altKey) return;
      if (['INPUT', 'TEXTAREA', 'SELECT'].includes(document.activeElement?.tagName ?? '')) return;
      const status = shortcuts[event.key.toLowerCase()];
      const button = document.getElementById(status ? `status-${status}` : event.key === 'ArrowRight' ? 'next-case' : '');
      if (!button) return;
      event.preventDefault();
      button.click();
    };
    window.addEventListener('keydown', press);
    return () => window.removeEventListener('keydown', press);
  }, []);
  return null;
}

// PrintButton abre a impressão, que também salva em PDF.
export const PrintButton = ({ label }: { label: string }) => (
  <button type="button" className="btn-primary btn-sm" onClick={() => window.print()}>{label}</button>
);
