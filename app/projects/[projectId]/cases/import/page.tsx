import { forbidden } from 'next/navigation';
import type { ReactNode } from 'react';

import { previewSheet } from '@/app/projects/[projectId]/cases/actions.tsx';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { BackLink, CopyBlock } from '@/components/ui.tsx';
import { csvPrompt } from '@/lib/agentkit/index.ts';
import { can } from '@/lib/domain/index.ts';
import { getProject } from '@/lib/service/index.ts';
import { page, t } from '@/lib/web/page.ts';
import { projectUrl } from '@/lib/web/urls.ts';

export default page(({ app, user, id, locale }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  if (!can(access, 'cases.manage')) forbidden();
  const url = projectUrl(project.id, 'cases');
  return (
    <AppLayout title={t('import.title')}>
      <div className="max-w-4xl space-y-4">
        <BackLink href={url} label={t('cases.title')} />
        <section className="card p-5">
          <h2 className="text-sm font-semibold">{t('import.csv')}</h2>
          <p className="mt-1 text-sm text-muted">{t('import.csv_hint')}</p>
          <SheetForm projectId={project.id} from="csv" accept=".csv,text/csv">
            <a href={`${url}/import/template.csv`} className="px-2 text-sm text-brand-text hover:underline">{t('import.template')}</a>
          </SheetForm>
          <Rules title={t('import.rules')} rules={['rule_required', 'rule_suite', 'rule_steps', 'rule_accounts', 'rule_duplicates']} />
        </section>
        <section className="card p-5">
          <h2 className="text-sm font-semibold">{t('import.testlink')}</h2>
          <p className="mt-1 text-sm text-muted">{t('import.testlink_hint')}</p>
          <SheetForm projectId={project.id} from="testlink" accept=".xml,text/xml,application/xml" />
          <Rules
            title={t('import.testlink_rules')}
            rules={['testlink_rule_tree', 'testlink_rule_extra', 'testlink_rule_text', 'testlink_rule_steps', 'testlink_rule_out']}
          />
        </section>
        <section className="card p-5">
          <h2 className="text-sm font-semibold">{t('import.ai')}</h2>
          <p className="mt-1 text-sm text-muted">{t('import.ai_hint')}</p>
          <Link href={projectUrl(project.id, 'agent')} className="btn-secondary mt-4">{t('import.ai_setup')}</Link>
          <details className="mt-4 text-sm">
            <summary className="cursor-pointer text-muted hover:text-body">{t('import.chat')}</summary>
            <p className="mt-2 text-muted">{t('import.chat_hint')}</p>
            <CopyBlock text={csvPrompt(locale)} />
          </details>
        </section>
      </div>
    </AppLayout>
  );
});

// SheetForm envia um arquivo para a prévia. O formato é reconhecido pelo conteúdo.
const SheetForm = ({ projectId, from, accept, children }: { projectId: number; from: string; accept: string; children?: ReactNode }) => (
  <Form action={previewSheet.bind(null, projectId)} className="mt-4">
    <div className="flex flex-wrap items-center gap-2">
      <input type="file" name="file" accept={accept} className="input-file max-w-xs" aria-label={t(`import.file_${from}`)} required />
      <button type="submit" className="btn-primary">{t('import.preview')}</button>
      {children}
    </div>
    <FieldError field="file" />
  </Form>
);

const Rules = ({ title, rules }: { title: string; rules: string[] }) => (
  <details className="mt-4 text-sm">
    <summary className="cursor-pointer text-muted hover:text-body">{title}</summary>
    <ul className="mt-2 list-disc space-y-1 pl-5 text-muted">
      {rules.map((rule) => <li key={rule}>{t(`import.${rule}`)}</li>)}
    </ul>
  </details>
);
