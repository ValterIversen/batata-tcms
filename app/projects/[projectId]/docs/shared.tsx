import { forbidden } from 'next/navigation';
import { Fragment } from 'react';

import { createDoc, updateDoc } from '@/app/projects/[projectId]/docs/actions.tsx';
import { ChoiceCheckbox, ChoiceScope, WhenChosen } from '@/components/client/choice.tsx';
import { DocEditor } from '@/components/client/doceditor.tsx';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { TagInput, VersionInput } from '@/components/ui.tsx';
import { docTemplates } from '@/lib/docs/index.ts';
import { can, flattenDocs, moduleTags, suggestTags, type DocPage } from '@/lib/domain/index.ts';
import { listTags, listVersions, type DocInput } from '@/lib/service/index.ts';
import { newDocUrl, optionLabel, possibleParents, type DocsFrame } from '@/lib/web/docsframe.ts';
import { docTools, type EditorLabels } from '@/lib/web/doctools.ts';
import { current, t } from '@/lib/web/page.ts';
import { docUrl, projectUrl } from '@/lib/web/urls.ts';

interface Props {
  frame: DocsFrame;
  // page é a que está sendo editada; sem ela, o formulário cria uma.
  page?: DocPage;
  text: Omit<Partial<DocInput>, 'tags' | 'base' | 'proposalId'> & { tags?: string[] };
  proposalId?: number;
  // template é o modelo de onde a página nova partiu.
  template?: string;
}

// DocForm é o editor. Ele ocupa a tela toda, sem a árvore ao lado.
export function DocForm({ frame, page, text, proposalId = 0, template }: Props) {
  const { app, user } = current();
  const { project, access } = frame;
  if (!can(access, 'docs.write')) forbidden();
  const versions = listVersions(app, user, project.id);
  const tags = suggestTags(moduleTags(listTags(app, user, project.id)));
  const optional = <span className="font-normal text-muted">({t('common.optional')})</span>;
  const note = (
    <div>
      <label className="label" htmlFor="doc_note">{t('docs.note')} <WhenChosen values={['']} as="span">{optional}</WhenChosen></label>
      <input id="doc_note" name="note" type="text" className="input" defaultValue={text.note} maxLength={200} />
      <FieldError field="note" />
      <WhenChosen values={['']}><p className="hint">{t('docs.note_hint')}</p></WhenChosen>
      <WhenChosen values={['1']}><p className="hint">{t('docs.change_note_hint')}</p></WhenChosen>
    </div>
  );
  return (
    <AppLayout title={page ? t('docs.edit') : t('docs.new')}>
      <ChoiceScope initial={text.behavior ? '1' : ''}>
        <Form
          id="doc-form" action={page ? updateDoc.bind(null, project.id, page.id) : createDoc.bind(null, project.id)}
          className="card p-5 sm:p-6" data-doc-form
        >
          <input type="hidden" name="base" value={page?.version ?? 0} />
          <input type="hidden" name="proposal" value={proposalId} />
          <FieldError field="proposal" />
          <div className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-[1fr_18rem]">
              <div>
                <label className="label" htmlFor="doc_title">{t('docs.page_title')}</label>
                <input
                  id="doc_title" name="title" type="text" className="input" defaultValue={text.title}
                  placeholder={t('docs.title_placeholder')} required autoFocus={!page}
                />
                <FieldError field="title" />
              </div>
              <div>
                <label className="label" htmlFor="doc_parent">{t('docs.parent')}</label>
                <select id="doc_parent" name="parent_id" className="input" defaultValue={text.parentId ?? ''}>
                  <option value="">{t('docs.root')}</option>
                  {possibleParents(frame).map((node) => (
                    <option key={node.page.id} value={node.page.id}>{optionLabel(node, node.page.title)}</option>
                  ))}
                </select>
                <FieldError field="parent_id" />
              </div>
            </div>
            <DocEditor
              projectId={project.id} body={text.body ?? ''} labels={editorLabels()}
              pages={flattenDocs(frame.tree).map((node) => ({ link: docLink(node.page), label: optionLabel(node, node.page.title) }))}
            >
              <FieldError field="body" />
              <p className="hint">
                {t('docs.text_hint')}
                {!page && !text.title && (
                  <>
                    {' '}{t('docs.start_from')}
                    {docTemplates.filter((name) => name !== template).map((name) => (
                      <Fragment key={name}>
                        {' '}
                        <Link href={newDocUrl(project.id, text.parentId ?? 0, name)} className="text-brand-text hover:underline">
                          {t(`docs.template.${name}`)}
                        </Link>
                      </Fragment>
                    ))}
                  </>
                )}
              </p>
            </DocEditor>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="doc_tags">{t('cases.tags')}</label>
                <TagInput id="doc_tags" value={text.tags?.join(', ')} placeholder="cupom, checkout" suggestions={tags} />
                <p className="hint">{t('docs.tags_hint')}</p>
              </div>
              {/* Uma página nova só pede a observação quando registra uma mudança no sistema. */}
              {page ? note : <WhenChosen values={['1']}>{note}</WhenChosen>}
            </div>
            {/* A mudança no sistema fica separada da correção de texto: só ela entra na linha do tempo. */}
            <div className="border-line rounded-lg border px-4 py-3">
              <label className="flex cursor-pointer items-start gap-2.5">
                <ChoiceCheckbox name="behavior" value="1" className="mt-0.5 rounded border-line" defaultChecked={text.behavior} />
                <span>
                  <span className="text-sm font-medium">{t('docs.change_check')}</span>
                  <span className="hint mt-0.5 block">{t('docs.change_hint')}</span>
                </span>
              </label>
              <WhenChosen values={['1']}>
                <div className="mt-3 pl-6">
                  <label className="label" htmlFor="system_version">{t('docs.system_version')} {optional}</label>
                  <VersionInput id="system_version" value={text.systemVersion} versions={versions} className="input sm:max-w-56" />
                  <FieldError field="system_version" />
                  <p className="hint">{t('docs.system_version_hint')}</p>
                </div>
              </WhenChosen>
            </div>
          </div>
          <div className="mt-6 flex gap-2">
            <button type="submit" className="btn-primary">{t('docs.publish')}</button>
            <Link href={page ? docUrl(project.id, page.id) : projectUrl(project.id, 'docs')} className="btn-secondary">
              {t('common.cancel')}
            </Link>
          </div>
        </Form>
      </ChoiceScope>
    </AppLayout>
  );
}

// docLink é o link de uma página dentro do texto de outra. Pelo id, ele continua valendo
// quando a página muda de nome ou de lugar.
const docLink = ({ projectId, id, title }: DocPage): string => `[${title.replace(/[[\]]/g, '\\$&')}](${docUrl(projectId, id)})`;

const editorLabels = (): EditorLabels => ({
  text: t('docs.text'), write: t('docs.write'), preview: t('docs.preview'), toolbar: t('docs.toolbar'), image: t('docs.tool.image'),
  page: t('docs.tool.page'), uploading: t('docs.uploading'), uploadFailed: t('docs.upload_failed'),
  tools: Object.fromEntries(docTools.map((tool) => [tool, t(`docs.tool.${tool}`)])),
});
