import { Form, type FormAction } from '@/components/client/form.tsx';
import { tagOptions } from '@/components/ui.tsx';
import { caseKey, priorities, type Project } from '@/lib/domain/index.ts';
import { listCaseTags, listCaseTypes, listSuitesFlat, type CaseOptions } from '@/lib/service/index.ts';
import { suiteLabel } from '@/lib/web/casefilter.ts';
import { current, t } from '@/lib/web/page.ts';

interface Props {
  project: Project;
  options: CaseOptions;
  add: FormAction;
  addFiltered: FormAction;
}

// CasePicker põe casos prontos em um plano ou em uma run: um de cada vez ou todos os que
// combinam com um filtro.
export function CasePicker({ project, options: { cases, total }, add, addFiltered }: Props) {
  const { app, user } = current();
  if (total === 0) return <p className="text-sm text-muted">{t('plans.no_ready_cases')}</p>;
  const suites = listSuitesFlat(app, user, project.id);
  const tags = listCaseTags(app, user, project.id);
  const types = listCaseTypes(app, true);
  return (
    <>
      {total > cases.length ? <p className="text-sm text-muted">{t('picker.too_many', total)}</p> : (
        <Form action={add} className="flex flex-wrap items-end gap-2">
          <div className="min-w-56 flex-1">
            <label className="label text-xs" htmlFor="case_id">{t('plans.add_case')}</label>
            <select id="case_id" name="case_id" className="input" required>
              <option value="">{t('plans.select_case')}</option>
              {cases.map((summary) => (
                <option key={summary.case.id} value={summary.case.id}>
                  {`${caseKey(project.key, summary.case.seq)} — ${summary.version.title}`}
                </option>
              ))}
            </select>
          </div>
          <button type="submit" className="btn-secondary">{t('common.add')}</button>
        </Form>
      )}
      <Form id="case-filter" action={addFiltered}>
        <p className="label text-xs">{t('picker.title')}</p>
        <div className="flex flex-wrap gap-2">
          <input type="search" name="q" className="input min-w-40 flex-1" placeholder={t('picker.text')} aria-label={t('picker.text')} />
          {suites.length > 0 && (
            <select name="suite" className="input w-auto max-w-56" aria-label={t('suites.one')}>
              <option value="">{t('picker.any_suite')}</option>
              {suites.map((node) => <option key={node.suite.id} value={node.suite.id}>{suiteLabel(node)}</option>)}
            </select>
          )}
          {tags.length > 0 && (
            <select name="tag" className="input w-auto max-w-40" aria-label={t('cases.tags')}>
              <option value="">{t('cases.all_tags')}</option>
              {tagOptions(tags)}
            </select>
          )}
          <select name="priority" className="input w-auto" aria-label={t('cases.priority')}>
            <option value="">{t('cases.all_priorities')}</option>
            {priorities.map((priority) => <option key={priority} value={priority}>{t(`priority.${priority}`)}</option>)}
          </select>
          {types.length > 0 && (
            <select name="type" className="input w-auto max-w-40" aria-label={t('cases.type')}>
              <option value="">{t('cases.all_types')}</option>
              {types.map((type) => <option key={type.id} value={type.id}>{type.name}</option>)}
            </select>
          )}
          <button type="submit" className="btn-secondary">{t('picker.submit')}</button>
        </div>
        <p className="hint">{t('picker.hint')}</p>
      </Form>
    </>
  );
}
