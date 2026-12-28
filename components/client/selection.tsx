'use client';

import { createContext, useContext, useState, type ReactNode } from 'react';

import { Form, type FormAction } from './form.tsx';

const Selection = createContext<{ ids: number[]; all: number[]; select: (ids: number[]) => void }>({ ids: [], all: [], select: () => {} });

// SelectionScope guarda os itens marcados de uma lista. all são os que estão na tela.
export function SelectionScope({ all, children }: { all: number[]; children: ReactNode }) {
  const [ids, select] = useState<number[]>([]);
  return <Selection value={{ ids, all, select }}>{children}</Selection>;
}

export function SelectBox({ id, label }: { id: number; label: string }) {
  const { ids, select } = useContext(Selection);
  return (
    <input
      type="checkbox" className="rounded border-line" checked={ids.includes(id)} aria-label={label} name="case_ids" value={id} form="bulk-form"
      onChange={(event) => select(event.target.checked ? [...ids, id] : ids.filter((other) => other !== id))}
    />
  );
}

interface BulkProps {
  action: FormAction;
  suites: { id: number; label: string }[];
  labels: Record<'all' | 'selected' | 'target' | 'move' | 'ready' | 'archive', string>;
}

// BulkBar aplica uma ação aos casos marcados. As caixas ficam na tabela, fora do
// formulário, e se ligam a ele pelo atributo form.
export function BulkBar({ action, suites, labels }: BulkProps) {
  const { ids, all, select } = useContext(Selection);
  const [target, setTarget] = useState('');
  return (
    <Form id="bulk-form" action={action} className="mb-2 flex min-h-9 flex-wrap items-center gap-2 pl-4">
      <label className="flex cursor-pointer items-center gap-2 text-sm text-muted">
        <input
          type="checkbox" className="rounded border-line" aria-label={labels.all} checked={ids.length > 0}
          onChange={(event) => select(event.target.checked ? all : [])}
        />
        {ids.length > 0 ? `${ids.length} ${labels.selected}` : labels.all}
      </label>
      {ids.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <select
            name="suite_id" className="input w-auto max-w-56 py-1 text-xs" aria-label={labels.target} value={target}
            onChange={(event) => setTarget(event.target.value)}
          >
            <option value="">{labels.target}</option>
            {suites.map(({ id, label }) => <option key={id} value={id}>{label}</option>)}
          </select>
          <button type="submit" name="action" value="move" className="btn-secondary btn-sm" disabled={!target}>{labels.move}</button>
          <button type="submit" name="action" value="ready" className="btn-secondary btn-sm">{labels.ready}</button>
          <button type="submit" name="action" value="archive" className="btn-secondary btn-sm">{labels.archive}</button>
        </div>
      )}
    </Form>
  );
}
