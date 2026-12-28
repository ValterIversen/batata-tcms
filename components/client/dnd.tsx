'use client';

import { startTransition, useRef, type DragEvent, type ReactNode } from 'react';

import type { FormState } from '@/lib/web/action.ts';

// MoveAction muda um item de lugar. Destino zero é a raiz da árvore.
export type MoveAction = (itemId: number, targetId: number, state: FormState, form: FormData) => Promise<FormState>;

const highlight = ['ring-2', 'ring-brand'];

const targetOf = (event: DragEvent): HTMLElement | null => (event.target as Element).closest<HTMLElement>('[data-drop-target]');
const itemOf = (event: DragEvent): HTMLElement | null => (event.target as Element).closest<HTMLElement>('[data-drag-kind]');

// DragAndDrop cuida do arrastar e soltar do que está dentro dele. Os itens declaram
// data-drag-kind e data-drag-id; os alvos, data-drop-target com o id do destino. moves diz
// qual ação atende cada tipo de item.
export function DragAndDrop({ moves, children }: { moves: Record<string, MoveAction>; children: ReactNode }) {
  const dragged = useRef<{ kind: string; id: string } | null>(null);
  const lit = useRef<HTMLElement | null>(null);

  function light(target: HTMLElement | null) {
    lit.current?.classList.remove(...highlight);
    target?.classList.add(...highlight);
    lit.current = target;
  }

  // Soltar algo sobre ele mesmo não faz nada.
  const accepts = (target: HTMLElement | null): target is HTMLElement => {
    const item = dragged.current;
    return item !== null && target !== null && (item.kind === 'case' || target.dataset.dropTarget !== item.id);
  };

  function start(event: DragEvent) {
    const item = itemOf(event);
    if (!item) return;
    dragged.current = { kind: item.dataset.dragKind!, id: item.dataset.dragId! };
    item.classList.add('opacity-50');
    event.dataTransfer.effectAllowed = 'move';
    // Alguns navegadores exigem que algo seja escrito no dataTransfer.
    event.dataTransfer.setData('text/plain', `${dragged.current.kind}:${dragged.current.id}`);
  }

  function over(event: DragEvent) {
    const target = targetOf(event);
    if (!accepts(target)) return light(null);
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    light(target);
  }

  function drop(event: DragEvent) {
    const target = targetOf(event);
    if (!dragged.current || !target) return;
    event.preventDefault();
    light(null);
    if (!accepts(target)) return;
    const { kind, id } = dragged.current;
    startTransition(async () => {
      await moves[kind](Number(id), Number(target.dataset.dropTarget), {}, new FormData());
    });
  }

  function end(event: DragEvent) {
    itemOf(event)?.classList.remove('opacity-50');
    light(null);
    dragged.current = null;
  }

  return <div className="contents" onDragStart={start} onDragOver={over} onDrop={drop} onDragEnd={end}>{children}</div>;
}
