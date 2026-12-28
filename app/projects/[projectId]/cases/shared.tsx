import { createCase, updateCase } from '@/app/projects/[projectId]/cases/actions.tsx';
import { FieldError, Form } from '@/components/client/form.tsx';
import { StepsEditor } from '@/components/client/steps.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { TagInput } from '@/components/ui.tsx';
import { caseKey, priorities, type CaseVersion, type Project, type SuiteNode, type TestCase } from '@/lib/domain/index.ts';
import { listCaseTypes, listTestAccounts, tagSuggestions } from '@/lib/service/index.ts';
import { suiteLabel } from '@/lib/web/casefilter.ts';
import { current, t } from '@/lib/web/page.ts';
import { caseUrl, projectUrl } from '@/lib/web/urls.ts';

interface Props {
  project: Project;
  suites: SuiteNode[];
  // saved é o rascunho que está sendo editado; sem ele, o formulário cria um caso.
  saved?: { case: TestCase; version: CaseVersion };
  suiteId: number;
  tags: string[];
}

// CaseForm serve para criar um caso e para editar um rascunho.
export function CaseForm({ project, suites, saved, suiteId, tags }: Props) {
  const { app, user } = current();
  const version = saved?.version;
  const types = listCaseTypes(app, true);
  const accounts = listTestAccounts(app, user, project.id);
  const chosen = version?.accounts.map(({ id }) => id) ?? [];
  const optional = <span className="font-normal text-muted">({t('common.optional')})</span>;
  return (
    <AppLayout title={saved ? t('cases.edit') : t('cases.new')}>
      <div className="max-w-3xl">
        <Form
          action={saved ? updateCase.bind(null, project.id, saved.case.id, saved.version.id) : createCase.bind(null, project.id)}
          className="card p-6"
        >
          {saved && (
            <p className="mb-4 font-mono text-xs text-muted">
              {caseKey(project.key, saved.case.seq)} · {t('cases.version')} {saved.version.version}
            </p>
          )}
          <div className="space-y-4">
            <div>
              <label className="label" htmlFor="title">{t('common.name')}</label>
              <input id="title" name="title" type="text" className="input" defaultValue={version?.title} required autoFocus />
              <FieldError field="title" />
            </div>
            <div>
              <label className="label" htmlFor="description">{t('common.description')} {optional}</label>
              <textarea id="description" name="description" rows={2} className="input" defaultValue={version?.description} />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="suite_id">{t('suites.one')}</label>
                <select id="suite_id" name="suite_id" className="input" required defaultValue={suiteId}>
                  {suites.map((node) => <option key={node.suite.id} value={node.suite.id}>{suiteLabel(node)}</option>)}
                </select>
                <FieldError field="suite_id" />
              </div>
              <div>
                <label className="label" htmlFor="priority">{t('cases.priority')}</label>
                <select id="priority" name="priority" className="input" defaultValue={version?.priority ?? 'medium'}>
                  {priorities.map((priority) => <option key={priority} value={priority}>{t(`priority.${priority}`)}</option>)}
                </select>
                <FieldError field="priority" />
              </div>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="type_id">{t('cases.type')}</label>
                <select id="type_id" name="type_id" className="input" defaultValue={version?.typeId ?? 0}>
                  <option value="0">{t('cases.no_type')}</option>
                  {types.map((type) => <option key={type.id} value={type.id}>{type.name}</option>)}
                </select>
              </div>
              <div>
                <span className="label">{t('cases.automated')}</span>
                <label className="flex h-10 cursor-pointer items-center gap-2 text-sm">
                  <input type="checkbox" name="automated" value="true" className="rounded border-line" defaultChecked={version?.automated} />
                  {t('common.yes')}
                </label>
              </div>
            </div>
            <div>
              <label className="label" htmlFor="preconditions">{t('cases.preconditions')} {optional}</label>
              <textarea id="preconditions" name="preconditions" rows={2} className="input" defaultValue={version?.preconditions} />
              <FieldError field="preconditions" />
            </div>
            <div>
              <label className="label" htmlFor="test_data">{t('cases.test_data')} {optional}</label>
              <textarea
                id="test_data" name="test_data" rows={2} className="input" placeholder={t('cases.test_data_example')}
                defaultValue={version?.testData}
              />
            </div>
            {/* A senha fica no cadastro da conta, então trocá-la não exige versão nova. */}
            <fieldset>
              <legend className="label">{t('accounts.title')} {optional}</legend>
              {accounts.length > 0 && (
                <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-2 overflow-y-auto">
                  {accounts.map((account) => (
                    <label key={account.id} className="flex cursor-pointer items-center gap-2 text-sm">
                      <input
                        type="checkbox" name="account_ids" value={account.id} className="rounded border-line"
                        defaultChecked={chosen.includes(account.id)}
                      />
                      {account.name}
                    </label>
                  ))}
                </div>
              )}
              <p className="hint">
                {t('accounts.pick_hint')}{' '}
                <a href={projectUrl(project.id, 'accounts')} target="_blank" className="text-brand-text hover:underline">{t('accounts.manage')}</a>
              </p>
              <FieldError field="accounts" />
            </fieldset>
            <div>
              <label className="label" htmlFor="tags">{t('cases.tags')}</label>
              <TagInput value={tags.join(', ')} placeholder="regressão, cupom" suggestions={tagSuggestions(app, user, project.id)} />
              <FieldError field="tags" />
              <p className="hint">{t('cases.tags_hint')}</p>
            </div>
            <StepsEditor
              steps={version?.steps ?? []}
              labels={{
                title: t('cases.steps'), add: t('cases.add_step'), remove: t('cases.remove_step'), action: t('cases.step_action'),
                expected: t('cases.step_expected'),
              }}
            />
          </div>
          <div className="mt-6 flex gap-2">
            <button type="submit" className="btn-primary">{t('common.save')}</button>
            <Link href={saved ? caseUrl(project.id, saved.case.id) : projectUrl(project.id, 'cases')} className="btn-secondary">
              {t('common.cancel')}
            </Link>
          </div>
        </Form>
      </div>
    </AppLayout>
  );
}
