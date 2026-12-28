import { forbidden } from 'next/navigation';

import { CaseForm } from '@/app/projects/[projectId]/cases/shared.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { can, normalizeTags } from '@/lib/domain/index.ts';
import { getProject, listSuitesFlat } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { projectUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id, query }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'cases.manage')) forbidden();
  const suites = listSuitesFlat(app, user, project.id);
  if (suites.length === 0) {
    // Sem suíte não há onde guardar o caso.
    return (
      <AppLayout title={t('cases.new')}>
        <EmptyState title={t('suites.empty_hint')} text="">
          <Link href={projectUrl(project.id, 'cases')} className="btn-primary mt-3">{t('cases.title')}</Link>
        </EmptyState>
      </AppLayout>
    );
  }
  return (
    <CaseForm
      project={project} suites={suites} suiteId={Number(query.get('suite')) || suites[0].suite.id}
      // Quem vem de uma regra sem caso já chega com a tag dela.
      tags={normalizeTags(query.get('tags') ?? '')}
    />
  );
});
