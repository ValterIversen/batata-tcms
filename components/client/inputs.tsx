'use client';

import { useState, type ChangeEvent, type ComponentProps } from 'react';

import { FieldError } from './form.tsx';

interface FileProps extends ComponentProps<'input'> {
  // max é o maior envio aceito, em bytes.
  max: number;
  tooLarge: string;
}

// FileField avisa na hora se o envio passa do limite, antes de a pessoa esperar o upload
// inteiro.
export function FileField({ max, tooLarge, ...props }: FileProps) {
  function check({ currentTarget: input }: ChangeEvent<HTMLInputElement>) {
    const total = [...input.files ?? []].reduce((sum, file) => sum + file.size, 0);
    input.setCustomValidity(total > max ? tooLarge : '');
    input.reportValidity();
  }
  return <input type="file" className="input-file max-w-xs" onChange={check} {...props} />;
}

// ColorInput junta o seletor visual de cor e o campo de texto com o valor hex.
export function ColorInput({ name, value }: { name: string; value: string }) {
  const [color, setColor] = useState(value);
  return (
    <div className="flex items-center gap-2">
      <input
        type="color" className="size-9 shrink-0 cursor-pointer rounded-lg border border-line bg-surface p-1" value={color}
        onChange={(event) => setColor(event.target.value)} aria-hidden="true" tabIndex={-1}
      />
      <input
        id={name} name={name} type="text" className="input font-mono text-xs" value={color}
        onChange={(event) => setColor(event.target.value)} pattern="#[0-9a-fA-F]{6}" required
      />
    </div>
  );
}

// EmailFields pede a senha atual só quando o e-mail muda.
export function EmailFields({ saved, label, passwordLabel, passwordHint }: {
  saved: string; label: string; passwordLabel: string; passwordHint: string;
}) {
  const [email, setEmail] = useState(saved);
  const changed = email.trim().toLowerCase() !== saved.toLowerCase();
  return (
    <div className="space-y-4">
      <div>
        <label className="label" htmlFor="email">{label}</label>
        <input
          id="email" name="email" type="email" autoComplete="username" className="input" value={email}
          onChange={(event) => setEmail(event.target.value)} required
        />
        <FieldError field="email" />
      </div>
      {changed && (
        <div>
          <label className="label" htmlFor="current_password">{passwordLabel}</label>
          <input id="current_password" name="current_password" type="password" autoComplete="current-password" className="input" required />
          <FieldError field="current_password" />
          <p className="hint">{passwordHint}</p>
        </div>
      )}
    </div>
  );
}
