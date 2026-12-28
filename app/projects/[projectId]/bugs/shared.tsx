import { createBug, updateBug } from '@/app/projects/[projectId]/bugs/actions.ts';
import { ChoiceScope, ChoiceSelect, WhenChosen } from '@/components/client/choice.tsx';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { FileInput, TagInput, VersionInput } from '@/components/ui.tsx';
import { bugStatuses, can, severities, type Access, type Bug, type Project } from '@/lib/domain/index.ts';
import { bugAssignees, listVersions, tagSuggestions, type BugInput } from '@/lib/service/index.ts';
import { withCurrent } from '@/lib/web/assignees.ts';
import { current, t } from '@/lib/web/page.ts';

interface Props {
  project: Project;
  access: Access;
  // bug é o que está sendo editado; sem ele, o formulário abre um novo.
  bug?: Bug;
  input: BugInput;
  cancel: string;
}

// BugForm serve para editar e para abrir um bug, em branco ou a partir de um caso que
// falhou.
export function BugForm({ project: { id: projectId }, access, bug, input, cancel }: Props) {
  const { app, user } = current();
  const people = withCurrent(bugAssignees(app, user, projectId), bug?.assigneeId, bug?.assigneeName);
  const versions = listVersions(app, user, projectId);
  const tags = tagSuggestions(app, user, projectId);
  const manages = can(access, 'bugs.manage');
  return (
    <AppLayout title={bug ? t('bugs.edit') : t('bugs.new')}>
      <div className="max-w-2xl">
        <ChoiceScope initial={input.status}>
<Form action={bug ? updateBug.bind(null, projectId, bug.id) : createBug.bind(null, projectId)} className="card p-6">
          <input type="hidden" name="case_id" value={input.caseId ?? 0} />
          <input type="hidden" name="execution_id" value={input.executionId ?? 0} />
          <div className="space-y-4">
            <div>
              <label className="label" htmlFor="title">{t('common.name')}</label>
              <input
                id="title" name="title" type="text" className="input"
                defaultValue={input.title} required autoFocus
              />
              <FieldError field="title" />
            </div>
            <div
              className={`grid gap-4 ${manages ? 'sm:grid-cols-3' : 'sm:grid-cols-2'}`}
            >
              <div>
                <label className="label" htmlFor="severity">{t('bugs.severity')}</label>
                <select id="severity" name="severity" className="input" defaultValue={input.severity}>
                  {severities.map((severity) => (
                    <option key={severity} value={severity}>{t(`severity.${severity}`)}</option>
                  ))}
                </select>
                <FieldError field="severity" />
              </div>
              {manages ? (
                <div>
                  <label className="label" htmlFor="status">{t('bugs.status')}</label>
                  <ChoiceSelect id="status" name="status" className="input" defaultValue={input.status}>
                    {bugStatuses.map((status) => <option key={status} value={status}>{t(`bugstatus.${status}`)}</option>)}
                  </ChoiceSelect>
                  <FieldError field="status" />
                </div>
              ) : (
                <input type="hidden" name="status" value={input.status} />
              )}
              <div>
                <label className="label" htmlFor="environment">{t('bugs.environment')}</label>
                <input
                  id="environment" name="environment" type="text" className="input"
                  defaultValue={input.environment}
                />
              </div>
            </div>
            <div>
              <label className="label" htmlFor="description">{t('common.description')}</label>
              <textarea
                id="description" name="description" rows={3} className="input"
                defaultValue={input.description}
              />
            </div>
            <div>
              <label className="label" htmlFor="steps">{t('bugs.steps')}</label>
              <textarea
                id="steps" name="steps" rows={4} className="input"
                defaultValue={input.steps}
              />
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="actual">{t('bugs.actual')}</label>
                <textarea
                  id="actual" name="actual" rows={3} className="input"
                  defaultValue={input.actual}
                />
              </div>
              <div>
                <label className="label" htmlFor="expected">{t('bugs.expected')}</label>
                <textarea
                  id="expected" name="expected" rows={3} className="input"
                  defaultValue={input.expected}
                />
              </div>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="tags">{t('cases.tags')}</label>
                <TagInput
                  value={input.tags} placeholder="cupom, checkout" suggestions={tags}
                />
                <p className="hint">{t('bugs.tags_hint')}</p>
              </div>
              <div>
                <label className="label" htmlFor="found_version">{t('bugs.found_version')}</label>
                <VersionInput id="found_version" value={input.foundVersion} versions={versions} />
              </div>
            </div>
            <WhenChosen values={['resolved', 'closed']}>
              <label className="label" htmlFor="fixed_version">{t('bugs.fixed_version')}</label>
              <VersionInput
                id="fixed_version" value={input.fixedVersion} versions={versions} className="input sm:max-w-64"
              />
            </WhenChosen>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="assignee_id">{t('bugs.assignee')}</label>
                <select id="assignee_id" name="assignee_id" className="input" defaultValue={input.assigneeId ?? 0}>
                  <option value="0">{t('bugs.unassigned')}</option>
                  {people.map((person) => (
                    <option key={person.id} value={person.id}>{person.name}</option>
                  ))}
                </select>
                <FieldError field="assignee_id" />
              </div>
              <div>
                <label className="label" htmlFor="external_link">{t('bugs.external_link')}</label>
                <input
                  id="external_link" name="external_link" type="url" className="input"
                  defaultValue={input.externalLink} placeholder="https://..."
                />
                <p className="hint">{t('bugs.external_link_hint')}</p>
                <FieldError field="external_link" />
              </div>
            </div>
            {!bug && (
              <div>
                <label className="label" htmlFor="files">{t('bugs.evidence')}</label>
                <FileInput name="files" multiple />
                <p className="hint">{t('bugs.evidence_hint')}</p>
              </div>
            )}
          </div>
          <div className="mt-6 flex gap-2">
            <button type="submit" className="btn-primary">{t('common.save')}</button>
            <Link href={cancel} className="btn-secondary">{t('common.cancel')}</Link>
          </div>
        </Form>
</ChoiceScope>
      </div>
    </AppLayout>
  );
}
