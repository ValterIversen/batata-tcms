'use client';

import { useEffect, useRef, useState, type ClipboardEvent, type DragEvent, type KeyboardEvent, type ReactNode } from 'react';

import { TabButton } from './disclosure.tsx';
import { attachToDocs, previewDoc } from '@/app/projects/[projectId]/docs/actions.tsx';
import { docTools, type EditorLabels } from '@/lib/web/doctools.ts';

interface Props {
  projectId: number;
  body: string;
  labels: EditorLabels;
  // pages são as que dá para citar no texto.
  pages: { link: string; label: string }[];
  children: ReactNode;
}

// DocEditor é o campo do texto em Markdown, com botões de formatação, prévia, imagens
// coladas e aviso antes de perder o que foi escrito.
export function DocEditor({ projectId, body: initial, labels, pages, children }: Props) {
  const field = useRef<HTMLTextAreaElement>(null);
  const [preview, setPreview] = useState(false);
  const [html, setHtml] = useState('');
  const [error, setError] = useState('');
  useUnsavedWarning(field);

  async function show() {
    setPreview(true);
    setHtml(await previewDoc(projectId, field.current!.value));
  }

  async function upload(file: File) {
    const body = field.current!;
    const mark = `![${labels.uploading} ${file.name}]()`;
    setError('');
    insert(body, mark);
    const data = new FormData();
    data.set('file', file, file.name || 'imagem.png');
    const { markdown = '', error: reason } = await attachToDocs(projectId, data).catch(() => ({ markdown: '', error: labels.uploadFailed }));
    if (reason) setError(reason);
    replace(body, mark, markdown);
  }

  function uploadAll(files: FileList | null): boolean {
    const images = [...files ?? []].filter((file) => file.type.startsWith('image/'));
    for (const image of images) void upload(image);
    return images.length > 0;
  }

  function press(event: KeyboardEvent) {
    if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey) return;
    const tool = { b: 'bold', i: 'italic', k: 'link' }[event.key.toLowerCase()];
    if (!tool) return;
    event.preventDefault();
    tools[tool](field.current!);
  }

  return (
    <div>
      <div className="mb-1.5 flex flex-wrap items-center gap-1">
        <label className="mr-auto text-sm font-medium" htmlFor="doc_body">{labels.text}</label>
        <TabButton active={!preview} onClick={() => setPreview(false)}>{labels.write}</TabButton>
        <TabButton active={preview} onClick={show}>{labels.preview}</TabButton>
      </div>
      <div className="border-line overflow-hidden rounded-lg border" hidden={preview}>
        <div
          className="border-line flex flex-wrap items-center gap-0.5 border-b bg-surface-2 px-1.5 py-1" role="toolbar"
          aria-label={labels.toolbar}
        >
          {docTools.map((tool) => (
            <button
              key={tool} type="button" title={labels.tools[tool]} aria-label={labels.tools[tool]}
              className="flex h-8 min-w-8 items-center justify-center rounded px-2 text-muted hover:bg-surface-3 hover:text-body"
              onClick={() => tools[tool](field.current!)}
            >
              <ToolIcon name={tool} />
            </button>
          ))}
          <label
            className="flex h-8 cursor-pointer items-center rounded px-2 text-sm text-muted hover:bg-surface-3 hover:text-body" title={labels.image}
          >
            <ToolIcon name="image" />
            <input
              type="file" accept="image/*" className="sr-only" aria-label={labels.image}
              onChange={(event) => {
                uploadAll(event.target.files);
                event.target.value = '';
              }}
            />
          </label>
          {pages.length > 0 && (
            <select
              className="h-8 max-w-48 rounded bg-transparent px-1 text-sm text-muted hover:text-body" aria-label={labels.page} value=""
              onChange={(event) => insert(field.current!, event.target.value)}
            >
              <option value="">{labels.page}</option>
              {pages.map(({ link, label }) => <option key={link} value={link}>{label}</option>)}
            </select>
          )}
        </div>
        <textarea
          ref={field} id="doc_body" name="body" rows={22} spellCheck defaultValue={initial} onKeyDown={press}
          className="block w-full resize-y bg-surface px-3.5 py-3 font-mono text-sm leading-relaxed text-body outline-none"
          onPaste={(event: ClipboardEvent) => uploadAll(event.clipboardData.files) && event.preventDefault()}
          onDragOver={(event: DragEvent) => event.dataTransfer.types.includes('Files') && event.preventDefault()}
          onDrop={(event: DragEvent) => uploadAll(event.dataTransfer.files) && event.preventDefault()}
        />
      </div>
      {/* O texto da prévia passa pelo mesmo caminho da página publicada, sem HTML solto. */}
      <div
        className="border-line doc-body min-h-96 rounded-lg border p-5" hidden={!preview} aria-live="polite" data-doc-preview
        dangerouslySetInnerHTML={{ __html: html }}
      />
      {error && <p className="field-error" role="alert">{error}</p>}
      {children}
    </div>
  );
}

// useUnsavedWarning avisa antes de perder o texto. O aviso é o do navegador, que só aparece
// ao sair da página de verdade, então os links passam a recarregar depois de uma mudança.
function useUnsavedWarning(field: { current: HTMLTextAreaElement | null }) {
  useEffect(() => {
    const form = field.current!.form!;
    let dirty = false;
    const change = (event: Event) => {
      if ((event.target as HTMLInputElement).name) dirty = true;
    };
    const leave = (event: BeforeUnloadEvent) => {
      if (dirty) event.preventDefault();
    };
    const click = (event: MouseEvent) => {
      const link = (event.target as Element).closest('a');
      if (!dirty || !link || link.target || event.ctrlKey || event.metaKey || event.shiftKey) return;
      event.preventDefault();
      event.stopPropagation();
      window.location.assign(link.href);
    };
    form.addEventListener('input', change);
    window.addEventListener('beforeunload', leave);
    document.addEventListener('click', click, true);
    return () => {
      form.removeEventListener('input', change);
      window.removeEventListener('beforeunload', leave);
      document.removeEventListener('click', click, true);
    };
  }, [field]);
}

// insert troca a seleção pelo texto. O execCommand é o único jeito de o Ctrl+Z continuar
// funcionando; onde ele não existe, o valor muda direto.
function insert(body: HTMLTextAreaElement, text: string) {
  body.focus();
  // Com a prévia aberta o campo está escondido e não recebe o foco.
  const focused = document.activeElement === body;
  if (!focused || !document.execCommand(text ? 'insertText' : 'delete', false, text)) {
    body.setRangeText(text, body.selectionStart, body.selectionEnd, 'end');
    body.dispatchEvent(new Event('input', { bubbles: true }));
  }
}

const selected = (body: HTMLTextAreaElement): string => body.value.slice(body.selectionStart, body.selectionEnd);

// wrap põe a marcação em volta da seleção. Sem seleção, o cursor fica no meio.
const wrap = (before: string, after: string) => (body: HTMLTextAreaElement) => {
  const start = body.selectionStart;
  const text = selected(body);
  insert(body, before + text + after);
  if (!text) body.setSelectionRange(start + before.length, start + before.length);
};

// prefixLines formata as linhas inteiras que a seleção toca.
const prefixLines = (prefix: (line: number) => string) => (body: HTMLTextAreaElement) => {
  const start = body.value.lastIndexOf('\n', body.selectionStart - 1) + 1;
  const next = body.value.indexOf('\n', body.selectionEnd);
  const end = next < 0 ? body.value.length : next;
  const lines = body.value.slice(start, end).split('\n');
  body.setSelectionRange(start, end);
  insert(body, lines.map((line, i) => prefix(i) + line).join('\n'));
};

// block põe um trecho em linhas próprias.
function block(body: HTMLTextAreaElement, text: string) {
  const before = body.value.slice(0, body.selectionStart);
  const gap = before === '' || before.endsWith('\n\n') ? '' : before.endsWith('\n') ? '\n' : '\n\n';
  insert(body, `${gap}${text}\n`);
}

const tools: Record<string, (body: HTMLTextAreaElement) => void> = {
  heading: prefixLines(() => '## '),
  bold: wrap('**', '**'),
  italic: wrap('_', '_'),
  list: prefixLines(() => '- '),
  numbered: prefixLines((line) => `${line + 1}. `),
  task: prefixLines(() => '- [ ] '),
  quote: prefixLines(() => '> '),
  code: (body) => (selected(body).includes('\n') ? block(body, `\`\`\`\n${selected(body)}\n\`\`\``) : wrap('`', '`')(body)),
  table: (body) => block(body, '|  |  |\n| --- | --- |\n|  |  |'),
  link: wrap('[', '](https://)'),
};

// replace troca um trecho e devolve o cursor e o foco para onde a pessoa está, que pode ter
// continuado a escrever.
function replace(body: HTMLTextAreaElement, old: string, text: string) {
  const at = body.value.indexOf(old);
  if (at < 0) return;
  const end = at + old.length;
  const keep = (position: number) => (position < end ? Math.min(position, at + text.length) : position + text.length - old.length);
  const [start, stop] = [keep(body.selectionStart), keep(body.selectionEnd)];
  const active = document.activeElement as HTMLElement | null;
  body.setSelectionRange(at, end);
  insert(body, text);
  body.setSelectionRange(start, stop);
  active?.focus();
}

const icons: Record<string, ReactNode> = {
  heading: <path d="M6 5v14M18 5v14M6 12h12" />,
  bold: <path d="M7 5h6a3.5 3.5 0 0 1 0 7H7zM7 12h7a3.5 3.5 0 0 1 0 7H7z" />,
  italic: <path d="M10 5h7M7 19h7M14 5l-4 14" />,
  list: <path d="M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01" />,
  numbered: <path d="M10 6h10M10 12h10M10 18h10M4 5l1.5-1v5M4 15.5c0-2 3-2 3-.3C7 16.5 4 18 4 19.5h3" />,
  task: <><path d="m4 7 1.5 1.5L8.5 5M12 7h8M12 17h8" /><rect x="4" y="14.5" width="5" height="5" rx="1" /></>,
  quote: <path d="M5 5v14M10 8h9M10 12h9M10 16h6" />,
  code: <path d="m8 7-5 5 5 5M16 7l5 5-5 5" />,
  table: <><rect x="4" y="5" width="16" height="14" rx="1.5" /><path d="M4 10h16M12 5v14" /></>,
  link: (
    <>
      <path d="M10 14a4 4 0 0 0 6 .5l3-3a4 4 0 0 0-5.7-5.7L12 7" />
      <path d="M14 10a4 4 0 0 0-6-.5l-3 3a4 4 0 0 0 5.7 5.7L12 17" />
    </>
  ),
  image: <><rect x="4" y="5" width="16" height="14" rx="2" /><circle cx="9" cy="10" r="1.5" /><path d="m5 18 5-5 3 3 2-2 4 4" /></>,
};

const ToolIcon = ({ name }: { name: string }) => (
  <svg
    className="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"
    aria-hidden="true"
  >
    {icons[name]}
  </svg>
);
