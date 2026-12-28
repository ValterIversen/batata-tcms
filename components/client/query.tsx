'use client';

import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import type { ComponentProps } from 'react';

// QueryToggle liga e desliga um filtro da lista, que fica no endereço.
export function QueryToggle({ name, checked, label }: { name: string; checked: boolean; label: string }) {
  const path = usePathname();
  const query = useSearchParams();
  const router = useRouter();

  function toggle(on: boolean) {
    const next = new URLSearchParams(query);
    next.delete('page');
    if (on) next.set(name, '1');
    else next.delete(name);
    router.push(`${path}?${next}`);
  }
  return (
    <label className="flex cursor-pointer items-center gap-2 text-sm text-muted">
      <input
        type="checkbox" className="rounded border-line" defaultChecked={checked} onChange={(event) => toggle(event.target.checked)}
      />
      {label}
    </label>
  );
}

// AutoSelect envia o formulário assim que a pessoa escolhe.
export const AutoSelect = (props: ComponentProps<'select'>) => <select onChange={(event) => event.target.form?.requestSubmit()} {...props} />;
