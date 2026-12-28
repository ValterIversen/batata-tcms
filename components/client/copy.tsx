'use client';

import { useState, useSyncExternalStore, type ReactNode } from 'react';

const never = () => () => {};

// CopyButton põe o valor na área de transferência. Só aparece onde o navegador a libera
// (HTTPS ou localhost).
export function CopyButton({ value, label, icon, done, className }: {
  value: string; label: string; icon: ReactNode; done: ReactNode; className: string;
}) {
  const [copied, setCopied] = useState(false);
  const available = useSyncExternalStore(never, () => window.isSecureContext, () => false);
  if (!available) return null;

  async function copy() {
    await navigator.clipboard.writeText(value);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }
  return <button type="button" className={className} onClick={copy} aria-label={label} title={label}>{copied ? done : icon}</button>;
}
