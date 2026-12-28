import { createPlan, updatePlan } from '@/app/projects/[projectId]/plans/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import type { TestPlan } from '@/lib/domain/index.ts';
import { t } from '@/lib/web/page.ts';
import { planUrl, projectUrl } from '@/lib/web/urls.ts';

// PlanForm serve para criar e editar o plano.
export const PlanForm = ({ projectId, plan }: { projectId: number; plan?: TestPlan }) => (
  <AppLayout title={plan ? t('plans.edit') : t('plans.new')}>
    <div className="max-w-lg">
      <Form action={plan ? updatePlan.bind(null, projectId, plan.id) : createPlan.bind(null, projectId)} className="card p-6">
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="name">{t('plans.name')}</label>
            <input id="name" name="name" type="text" className="input" defaultValue={plan?.name} placeholder="Regressivo v3.2" required autoFocus />
            <FieldError field="name" />
          </div>
          <div>
            <label className="label" htmlFor="description">
              {t('common.description')} <span className="font-normal text-muted">({t('common.optional')})</span>
            </label>
            <textarea id="description" name="description" rows={3} className="input" defaultValue={plan?.description} />
          </div>
          {plan && (
            <label className="flex cursor-pointer items-center gap-2 text-sm">
              <input type="checkbox" name="active" value="true" className="rounded border-line" defaultChecked={plan.active} />
              {t('common.active')}
            </label>
          )}
        </div>
        <div className="mt-6 flex gap-2">
          <button type="submit" className="btn-primary">{t('common.save')}</button>
          <Link href={plan ? planUrl(projectId, plan.id) : projectUrl(projectId, 'plans')} className="btn-secondary">{t('common.cancel')}</Link>
        </div>
      </Form>
    </div>
  </AppLayout>
);
