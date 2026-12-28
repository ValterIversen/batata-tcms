'use client';

import { createContext, useContext, useState, type ComponentProps, type ReactNode } from 'react';

const Choice = createContext<[string, (value: string) => void]>(['', () => {}]);

// ChoiceScope guarda a escolha de um campo que decide se outros aparecem.
export const ChoiceScope = ({ initial, children }: { initial: string; children: ReactNode }) => (
  <Choice value={useState(initial)}>{children}</Choice>
);

export function ChoiceSelect(props: ComponentProps<'select'>) {
  const [, choose] = useContext(Choice);
  return <select onChange={(event) => choose(event.target.value)} {...props} />;
}

export function ChoiceCheckbox(props: ComponentProps<'input'>) {
  const [, choose] = useContext(Choice);
  return <input type="checkbox" onChange={(event) => choose(event.target.checked ? event.target.value : '')} {...props} />;
}

// WhenChosen só aparece com uma das escolhas. O que está dentro continua no formulário,
// para não perder o que foi digitado.
export function WhenChosen({ values, as: Tag = 'div', children }: { values: string[]; as?: 'div' | 'span'; children: ReactNode }) {
  const [value] = useContext(Choice);
  return <Tag hidden={!values.includes(value)}>{children}</Tag>;
}
