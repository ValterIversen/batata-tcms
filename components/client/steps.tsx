'use client';

import { useState } from 'react';

import { FieldError } from './form.tsx';
import { IconPlus } from '@/components/icons.tsx';

interface Step {
  action: string;
  expected: string;
}

type Labels = Record<'title' | 'add' | 'remove' | 'action' | 'expected', string>;

// StepsEditor mantém as linhas de passo. Sempre há pelo menos uma.
export function StepsEditor({ steps, labels }: { steps: Step[]; labels: Labels }) {
  // A chave de cada linha não muda, para remover uma não trocar o texto das outras.
  const [rows, setRows] = useState(() => (steps.length > 0 ? steps : [{ action: '', expected: '' }]).map((step, key) => ({ key, ...step })));
  const [next, setNext] = useState(rows.length);

  function add() {
    setRows([...rows, { key: next, action: '', expected: '' }]);
    setNext(next + 1);
  }

  return (
    <div>
      <div className="mb-1.5 flex items-center justify-between">
        <span className="label mb-0">{labels.title}</span>
        <button type="button" className="btn-secondary btn-sm" onClick={add}>
          <IconPlus />
          {labels.add}
        </button>
      </div>
      <FieldError field="steps" />
      <div className="space-y-2">
        {rows.map((row, i) => (
          <div key={row.key} className="flex items-start gap-2">
            <span className="w-6 pt-2.5 text-right text-xs text-muted">{i + 1}</span>
            <div className="grid flex-1 gap-2 sm:grid-cols-2">
              <textarea
                name="step_action" rows={2} className="input" placeholder={labels.action} aria-label={`${labels.action} ${i + 1}`}
                defaultValue={row.action}
              />
              <textarea
                name="step_expected" rows={2} className="input" placeholder={labels.expected} aria-label={`${labels.expected} ${i + 1}`}
                defaultValue={row.expected}
              />
            </div>
            <button
              type="button" className="btn-danger btn-sm mt-1" onClick={() => setRows(rows.filter((other) => other !== row))}
              disabled={rows.length === 1} aria-label={labels.remove}
            >
              ×
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}
