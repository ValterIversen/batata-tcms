import { createProject, updateProject } from '@/app/projects/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink } from '@/components/ui.tsx';
import type { Project } from '@/lib/domain/index.ts';
import { t } from '@/lib/web/page.ts';

// ProjectForm serve tanto para criar quanto para editar.
export function ProjectForm({ project }: { project?: Project }) {
  return (
    <AppLayout title={project ? t('projects.edit') : t('projects.new')}>
      <div className="max-w-lg">
        <BackLink href="/projects" label={t('projects.title')} />
        <Form action={project ? updateProject.bind(null, project.id) : createProject} className="card p-6">
          <div className="space-y-4">
            <div>
              <label className="label" htmlFor="key">{t('projects.key')}</label>
              <input
                id="key" name="key" type="text" className="input font-mono uppercase" defaultValue={project?.key} maxLength={10}
                required autoFocus
              />
              <p className="hint">{t('projects.key_hint')}</p>
              <FieldError field="key" />
            </div>
            <div>
              <label className="label" htmlFor="name">{t('common.name')}</label>
              <input id="name" name="name" type="text" className="input" defaultValue={project?.name} required />
              <FieldError field="name" />
            </div>
            <div>
              <label className="label" htmlFor="description">
                {t('common.description')}{' '}
                <span className="font-normal text-muted">({t('common.optional')})</span>
              </label>
              <textarea id="description" name="description" rows={3} className="input" defaultValue={project?.description} />
            </div>
          </div>
          <div className="mt-6 flex gap-2">
            <button type="submit" className="btn-primary">{t('common.save')}</button>
            <Link href="/projects" className="btn-secondary">{t('common.cancel')}</Link>
          </div>
        </Form>
      </div>
    </AppLayout>
  );
}
