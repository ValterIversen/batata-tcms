import { createCaseType, updateCaseType } from '@/app/case-types/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { listCaseTypes } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';

export default page(({ app }) => {
  const types = listCaseTypes(app);
  return (
    <AppLayout title={t('casetypes.title')}>
      <div className="max-w-2xl space-y-4">
        <p className="text-sm text-muted">{t('casetypes.hint')}</p>
        <Form action={createCaseType} className="card flex flex-wrap items-end gap-2 p-4">
          <div className="min-w-48 flex-1">
            <label className="label" htmlFor="name">{t('casetypes.new')}</label>
            <input id="name" name="name" type="text" className="input" placeholder="End-to-end" required />
            <FieldError field="name" />
          </div>
          <button type="submit" className="btn-primary">{t('common.create')}</button>
        </Form>
        {types.length === 0 ? (
          <EmptyState title={t('casetypes.empty')} text={t('casetypes.hint')} />
        ) : (
          <div className="card overflow-hidden">
            <table className="w-full">
              <tbody className="divide-line divide-y">
                {types.map((caseType) => (
                  <tr key={caseType.id} className="hover:bg-surface-2">
                    <td className="table-cell">
                      <Form action={updateCaseType.bind(null, caseType.id)} className="flex flex-wrap items-center gap-2">
                        <input type="text" name="name" className="input flex-1 py-1.5 text-sm" defaultValue={caseType.name} required />
                        <label className="flex cursor-pointer items-center gap-2 text-sm text-muted">
                          <input
                            type="checkbox" name="active" value="true" className="rounded border-line"
                            defaultChecked={caseType.active}
                          />
                          {t('common.active')}
                        </label>
                        <button type="submit" className="btn-secondary btn-sm">{t('common.save')}</button>
                      </Form>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </AppLayout>
  );
}, { root: true });
