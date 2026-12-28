'use client';

import { useId, useRef, useState, type ComponentProps, type KeyboardEvent } from 'react';

import type { TagSuggestion } from '@/lib/domain/tags.ts';
import { matchTags, tokenAt } from '@/lib/web/tagsearch.ts';

interface Props extends Omit<ComponentProps<'input'>, 'defaultValue'> {
  value: string;
  suggestions: TagSuggestion[];
  labels: { list: string; fresh: string };
}

// TagField sugere as tags do registro do projeto enquanto a pessoa digita e avisa quando
// a tag é nova. O formulário recebe um texto só, com as tags separadas por vírgula.
export function TagField({ value: initial, suggestions, labels, ...props }: Props) {
  const listId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [value, setValue] = useState(initial);
  const [shown, setShown] = useState<TagSuggestion[]>([]);
  const [fresh, setFresh] = useState('');
  const [active, setActive] = useState(-1);
  const open = shown.length > 0 || fresh !== '';

  function close() {
    setShown([]);
    setFresh('');
    setActive(-1);
  }

  function suggest() {
    const field = input.current!;
    const name = tokenAt(field.value, field.selectionStart ?? 0).text.toLowerCase();
    const found = matchTags(suggestions, field.value, field.selectionStart ?? 0);
    // Com a tag já escrita por inteiro, sugerir ela mesma só atrapalha.
    setShown(found.length === 1 && found[0].name === name ? [] : found);
    setFresh(name && !suggestions.some((tag) => tag.name === name) ? name : '');
    setActive(-1);
  }

  function choose({ name }: TagSuggestion) {
    const field = input.current!;
    const { start, end } = tokenAt(field.value, field.selectionStart ?? 0);
    const before = field.value.slice(0, start).trimEnd();
    const head = `${before && `${before} `}${name}, `;
    const next = head + field.value.slice(end).replace(/^,?\s*/, '');
    setValue(next);
    close();
    requestAnimationFrame(() => field.setSelectionRange(head.length, head.length));
  }

  function move(step: number) {
    if (!open) return suggest();
    if (shown.length === 0) return;
    const from = active < 0 && step < 0 ? 0 : active;
    const next = (from + step + shown.length) % shown.length;
    setActive(next);
    document.getElementById(`${listId}-${next}`)?.scrollIntoView({ block: 'nearest' });
  }

  function press(event: KeyboardEvent) {
    if (event.nativeEvent.isComposing) return;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      move(event.key === 'ArrowDown' ? 1 : -1);
    } else if (event.key === 'Enter' && active >= 0) {
      // Sem sugestão marcada, o Enter envia o formulário como sempre.
      event.preventDefault();
      choose(shown[active]);
    } else if (event.key === 'Escape' && open) {
      event.preventDefault();
      event.stopPropagation();
      close();
    }
  }

  return (
    <div className="relative">
      <input
        ref={input} name="tags" type="text" className="input" autoComplete="off" value={value}
        onChange={(event) => {
          setValue(event.target.value);
          suggest();
        }}
        onClick={suggest} onBlur={close} onKeyDown={press} role="combobox" aria-autocomplete="list" aria-expanded={shown.length > 0}
        aria-controls={listId} aria-activedescendant={active >= 0 ? `${listId}-${active}` : undefined} {...props}
      />
      {open && (
        <div className="card absolute inset-x-0 z-30 mt-1 p-1 text-sm">
          <ul id={listId} role="listbox" aria-label={labels.list} className="max-h-64 overflow-y-auto">
            {shown.map((tag, i) => (
              <li
                key={tag.name} id={`${listId}-${i}`} role="option" aria-selected={i === active}
                className="cursor-pointer rounded px-2 py-1.5 aria-selected:bg-surface-3 hover:bg-surface-2"
                // mousedown, e não click: o campo não pode perder o foco antes.
                onMouseDown={(event) => {
                  event.preventDefault();
                  choose(tag);
                }}
              >
                <span className="font-medium">{tag.name}</span>
                {tag.hint && <span className="block truncate text-xs text-muted">{tag.hint}</span>}
              </li>
            ))}
          </ul>
          {fresh && <p className="px-2 py-1.5 text-xs text-muted" role="status">{labels.fresh.replace('{tag}', fresh)}</p>}
        </div>
      )}
    </div>
  );
}
