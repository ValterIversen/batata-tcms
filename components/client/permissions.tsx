'use client';

import { useState } from 'react';

interface Choice {
  permission: string;
  label: string;
  hint: string;
  // implies é a permissão que vem junto.
  implies?: string;
}

// PermissionChoices são as permissões de um perfil. Quem gerencia também cria: marcar um
// marca o outro, e desmarcar "criar" tira "gerenciar". O servidor garante o mesmo.
export function PermissionChoices({ choices, selected }: { choices: Choice[]; selected: string[] }) {
  const [marked, setMarked] = useState(selected);

  function toggle({ permission, implies }: Choice, on: boolean) {
    setMarked(on
      ? [...marked, permission, ...(implies ? [implies] : [])]
      : marked.filter((name) => name !== permission && choices.find((choice) => choice.permission === name)?.implies !== permission));
  }

  return (
    <div className="divide-line border-line divide-y rounded-lg border">
      {choices.map((choice) => (
        <label key={choice.permission} className="flex cursor-pointer items-start gap-3 px-3.5 py-3 hover:bg-surface-2">
          <input
            type="checkbox" name="permissions" value={choice.permission} className="mt-0.5 rounded border-line"
            checked={marked.includes(choice.permission)} onChange={(event) => toggle(choice, event.target.checked)}
          />
          <span className="text-sm">
            <span className="font-medium">{choice.label}</span>
            <span className="block text-xs text-muted">{choice.hint}</span>
          </span>
        </label>
      ))}
    </div>
  );
}
