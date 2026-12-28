'use server';

import * as service from '@/lib/service/index.ts';
import { DocDiff } from '@/components/docs/parts.tsx';
import { attachmentMarkdown, diff, render } from '@/lib/docs/index.ts';
import { invalid, ValidationError } from '@/lib/domain/index.ts';
import { action, fieldErrors, orFlash, previousPath, reply, type ActionContext, type Done } from '@/lib/web/action.ts';
import { Fields } from '@/lib/web/fields.ts';
import { docUrl, projectUrl } from '@/lib/web/urls.ts';

const inputFrom = (form: Fields): service.DocInput => ({
  // O espaço no começo de uma linha é formatação no Markdown.
  title: form.text('title'), body: form.raw('body'), tags: form.text('tags'), note: form.text('note'),
  parentId: form.id('parent_id') || null, base: form.id('base'), proposalId: form.id('proposal'), behavior: form.raw('behavior') !== '',
  systemVersion: form.text('system_version'),
});

export const createDoc = action(({ app, user, form }, projectId: number) => {
  const id = service.createDoc(app, user, projectId, inputFrom(form));
  return { to: docUrl(projectId, id), flash: 'docs.saved' };
});

export const updateDoc = action(({ app, user, form, t }, projectId: number, pageId: number) => {
  const input = inputFrom(form);
  try {
    service.updateDoc(app, user, projectId, pageId, input);
  } catch (error) {
    if (!(error instanceof ValidationError) || !error.fields.base) throw error;
    // Alguém publicou enquanto a pessoa escrevia. O texto dela continua na tela, com o que
    // mudou logo acima, e salvar de novo passa a valer.
    const { body, version } = service.getDoc(app, user, projectId, pageId);
    const view = (
      <div className="card mb-4 border-danger/40 p-5">
        <input type="hidden" name="base" value={version} form="doc-form" />
        <p className="text-sm font-medium text-danger">{t('err.doc_changed')}</p>
        <p className="mb-3 mt-1 text-sm text-muted">{t('docs.conflict_hint')}</p>
        <DocDiff lines={diff(body, input.body)} t={t} />
      </div>
    );
    return { errors: fieldErrors(error, t), view };
  }
  return { to: docUrl(projectId, pageId), flash: 'docs.saved' };
});

// previewDoc devolve o texto como ele vai ficar, para o editor.
export const previewDoc = reply(({ app, user }, projectId: number, body: string): string => {
  service.requirePermission(app, user, projectId, 'docs.write');
  return render(body).html;
});

// attachToDocs recebe a imagem colada no editor e devolve o Markdown dela.
export const attachToDocs = reply(async ({ app, user, t }, projectId: number, form: FormData): Promise<{ markdown?: string; error?: string }> => {
  try {
    const [file] = new Fields(form).uploads('file');
    if (!file) throw invalid('file', 'err.required');
    return { markdown: attachmentMarkdown(await service.attachToDocs(app, user, projectId, file)) };
  } catch (error) {
    if (error instanceof ValidationError) return { error: Object.values(fieldErrors(error, t))[0] };
    throw error;
  }
});

// change roda uma ação de um clique sobre a página. O que ela recusa vira aviso na própria
// página.
const change = <A extends (string | number)[]>(
  flash: string, run: (context: ActionContext, projectId: number, pageId: number, ...args: A) => void, home = false,
) => action((context, projectId: number, pageId: number, ...args: A): Promise<Done> => orFlash(docUrl(projectId, pageId), () => {
  run(context, projectId, pageId, ...args);
  return { to: home ? projectUrl(projectId, 'docs') : docUrl(projectId, pageId), flash };
}));

export const reviewDoc = change('docs.reviewed_ok', ({ app, user }, projectId, pageId) => service.reviewDoc(app, user, projectId, pageId));

export const shiftDoc = change('docs.moved', ({ app, user, form }, projectId, pageId) =>
  service.shiftDoc(app, user, projectId, pageId, form.text('direction') === 'down'));

export const archiveDoc = change('docs.archived_ok', ({ app, user }, projectId, pageId) =>
  service.setDocArchived(app, user, projectId, pageId, true), true);

export const restoreDoc = change('docs.restored_ok', ({ app, user }, projectId, pageId) =>
  service.setDocArchived(app, user, projectId, pageId, false));

export const deleteDoc = change('docs.deleted', ({ app, user }, projectId, pageId) => service.deleteDoc(app, user, projectId, pageId), true);

export const restoreVersion = change('docs.version_restored', ({ app, user, t }, projectId, pageId, number: number) =>
  service.restoreDocVersion(app, user, projectId, pageId, number, t('docs.restored_note', number)));

export const approveDoc = change('docs.approved', ({ app, user }, projectId, pageId, proposalId: number) =>
  service.approveDoc(app, user, projectId, pageId, proposalId));

export const discardDoc = change('docs.discarded', ({ app, user }, projectId, pageId, proposalId: number) =>
  service.discardDoc(app, user, projectId, pageId, proposalId), true);

// moveDoc atende o arrastar e soltar. Destino zero é o primeiro nível, e quem arrasta
// continua na tela em que está.
export const moveDoc = action(async ({ app, user }, projectId: number, pageId: number, parentId: number) => {
  const to = await previousPath(projectUrl(projectId, 'docs'));
  return orFlash(to, () => {
    service.moveDoc(app, user, projectId, pageId, parentId || null);
    return { to, flash: 'docs.moved' };
  });
});
