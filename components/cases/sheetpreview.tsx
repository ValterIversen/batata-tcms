import { importSheet } from '@/app/projects/[projectId]/cases/actions.tsx';
import { Form } from '@/components/client/form.tsx';
import { TagBadges } from '@/components/ui.tsx';
import { normalizeTags } from '@/lib/domain/index.ts';
import type { Translate } from '@/lib/i18n/index.ts';
import { newCases, type CaseSheet } from '@/lib/service/index.ts';
import { cx } from '@/lib/web/cx.ts';

// maxRows é quantos casos a prévia mostra.
const maxRows = 100;

const shorten = (values: string[]): string => (values.length > 8 ? [...values.slice(0, 8), '…'] : values).join(', ');

// SheetPreview mostra o que a importação vai criar e, se estiver tudo certo, o botão que
// confirma. É uma ação que o monta, então a tradução vem de fora.
export function SheetPreview({ projectId, sheet, content, t }: { projectId: number; sheet: CaseSheet; content: string; t: Translate }) {
  const fresh = newCases(sheet);
  const existing = sheet.cases.length - fresh;
  const notes = sheet.testLink;
  const facts = [
    existing > 0 && t('import.existing_cases', existing),
    sheet.newSuites.length > 0 && t('import.new_suites', shorten(sheet.newSuites)),
    sheet.ignored.length > 0 && t('import.ignored_columns', shorten(sheet.ignored)),
    notes && notes.noSteps > 0 && t('import.no_steps', notes.noSteps),
    notes && notes.obsolete > 0 && t('import.obsolete', notes.obsolete),
    notes && notes.leftOut.length > 0 && t('import.left_out', notes.leftOut.map((kind) => t(`import.out_${kind}`)).join(', ')),
  ].filter((fact) => typeof fact === 'string');
  return (
    <section className="card mt-4 p-5" data-sheet-preview>
      <h2 className="text-sm font-semibold">{t('import.result')}</h2>
      <ul className="mt-2 space-y-1 text-sm">
        <li>{t('import.new_cases', fresh)}</li>
        {facts.map((fact) => <li key={fact} className="text-muted">{fact}</li>)}
      </ul>
      {notes?.noKeywords && <p className="border-line mt-3 rounded-lg border bg-surface-2 p-3 text-sm">{t('import.no_keywords')}</p>}
      {sheet.problems.length > 0 ? (
        <div className="mt-4 rounded-lg border border-danger/40 bg-danger/5 p-4 text-sm" role="alert">
          <p className="font-medium text-danger">{t('import.fix_first')}</p>
          <ul className="mt-2 max-h-72 space-y-1 overflow-y-auto">
            {sheet.problems.map(({ line, field, key }) => (
              <li key={`${line}:${field}:${key}`}>{t('import.problem', line, t(`sheet.${field}`), t(key))}</li>
            ))}
          </ul>
        </div>
      ) : fresh > 0 && (
        <Form action={importSheet.bind(null, projectId)} className="mt-4">
          <textarea name="content" hidden aria-hidden="true" defaultValue={content} />
          <button type="submit" className="btn-primary">{t('import.confirm', fresh)}</button>
          <p className="hint">{t('import.confirm_hint')}</p>
        </Form>
      )}
      <div className="border-line mt-4 overflow-x-auto rounded-lg border">
        <table className="w-full text-sm">
          <thead className="border-line border-b bg-surface-2 text-left text-xs text-muted">
            <tr>
              <th className="table-cell">{t('import.line')}</th>
              <th className="table-cell">{t('common.name')}</th>
              <th className="table-cell">{t('import.suite')}</th>
              <th className="table-cell">{t('cases.priority')}</th>
              <th className="table-cell text-right">{t('cases.steps')}</th>
            </tr>
          </thead>
          <tbody className="divide-line divide-y">
            {sheet.cases.slice(0, maxRows).map((row) => (
              <tr key={row.line} className={cx(row.existing && 'text-muted')}>
                <td className="table-cell text-muted tabular-nums">{row.line}</td>
                <td className="table-cell">
                  {row.title}{' '}
                  {row.existing && <span className="badge ml-1 bg-surface-3 text-muted">{t('import.already_there')}</span>}
                  <span className="mt-1 flex flex-wrap gap-1"><TagBadges tags={normalizeTags(row.tags ?? '')} /></span>
                </td>
                <td className="table-cell text-muted">{row.suite.join(' / ')}</td>
                <td className="table-cell">{t(`priority.${row.priority}`)}</td>
                <td className="table-cell text-right tabular-nums">{row.steps.length}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {sheet.cases.length > maxRows && <p className="hint">{t('import.more_rows', sheet.cases.length - maxRows)}</p>}
    </section>
  );
}
