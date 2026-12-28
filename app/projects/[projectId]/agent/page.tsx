import type { ReactNode } from 'react';

import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { CopyBlock } from '@/components/ui.tsx';
import { skillSlug } from '@/lib/agentkit/index.ts';
import { getProject } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { projectUrl } from '@/lib/web/urls.ts';

// A tela que liga um agente de IA ao projeto.
export default page(({ app, user, id }) => {
  const { project } = getProject(app, user, id('projectId'));
  return (
    <AppLayout title={t('agent.title')}>
      <div className="max-w-3xl space-y-4">
        <p className="text-sm text-muted">{t('agent.intro')}</p>
        <p className="border-line rounded-lg border bg-surface-2 p-3 text-sm">{t('agent.warning')}</p>
        <Step number={1} title={t('agent.step_token')}>
          <p className="text-sm text-muted">{t('agent.step_token_hint')}</p>
          <Link href="/account/tokens" className="btn-secondary mt-3">{t('tokens.title')}</Link>
          <CopyBlock text={'export BATATA_TOKEN="batata_..."'} />
        </Step>
        <Step number={2} title={t('agent.step_skill')}>
          <p className="text-sm text-muted">{t('agent.step_skill_hint')}</p>
          <a href={projectUrl(project.id, 'agent/skill.zip')} className="btn-primary mt-3">{t('agent.download')}</a>
          <CopyBlock text={`mkdir -p .claude/skills && unzip ~/Downloads/${skillSlug(project)}.zip -d .claude/skills`} />
        </Step>
        <Step number={3} title={t('agent.step_ask')}>
          <p className="text-sm text-muted">{t('agent.step_ask_hint')}</p>
          <dl className="mt-3 space-y-4">
            {['docs', 'map', 'ticket', 'plan', 'retest'].map((example) => (
              <div key={example}>
                <dt className="text-sm font-medium">{t(`agent.use_${example}`)}</dt>
                <dd><CopyBlock text={t(`agent.ask_${example}`, project.name)} /></dd>
              </div>
            ))}
          </dl>
        </Step>
        <p className="text-sm text-muted">
          {t('agent.traces')}{' '}
          <Link href="/api/docs" className="text-brand-text hover:underline">{t('api.docs')}</Link>
        </p>
      </div>
    </AppLayout>
  );
});

const Step = ({ number, title, children }: { number: number; title: string; children: ReactNode }) => (
  <section className="card p-5">
    <h2 className="mb-1 flex items-center gap-2.5 font-semibold">
      <span className="flex size-6 items-center justify-center rounded-full bg-brand/10 text-xs text-brand-text">{number}</span>
      {title}
    </h2>
    {children}
  </section>
);
