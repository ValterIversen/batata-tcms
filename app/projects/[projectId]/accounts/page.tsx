import { deleteAccount, saveAccount } from '@/app/projects/[projectId]/accounts/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { AccountCredentials } from '@/components/ui.tsx';
import { can, type TestAccount } from '@/lib/domain/index.ts';
import { getProject, listTestAccounts } from '@/lib/service/index.ts';
import { page, plural, t } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { project, access } = getProject(app, user, id('projectId'));
  const accounts = listTestAccounts(app, user, project.id);
  const manages = can(access, 'cases.manage');
  return (
    <AppLayout title={t('accounts.title')}>
      <div className="max-w-4xl space-y-4">
        <p className="text-sm text-muted">{t('accounts.intro')}</p>
        {manages && (
          <details className="card p-4" open={accounts.length === 0}>
            <summary className="cursor-pointer text-sm font-semibold">{t('accounts.new')}</summary>
            <p className="mt-2 text-xs text-muted">{t('accounts.warning')}</p>
            <AccountForm projectId={project.id} />
          </details>
        )}
        {accounts.length === 0 && <EmptyState title={t('accounts.empty')} text={t('accounts.empty_hint')} />}
        {accounts.map((account) => (
          <section key={account.id} className="card p-4">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-semibold">{account.name}</h2>
              {account.environment && <span className="badge bg-surface-3 text-muted">{account.environment}</span>}
              <span className="ml-auto text-xs text-muted">{plural('count.cases', account.caseCount)}</span>
            </div>
            <AccountCredentials account={account} />
            {manages && (
              <details className="border-line mt-3 border-t pt-3">
                <summary className="cursor-pointer text-sm text-muted hover:text-body">{t('common.edit')}</summary>
                <AccountForm projectId={project.id} account={account} />
                <Form
                  action={deleteAccount.bind(null, project.id, account.id)} confirm={t('accounts.confirm_delete', account.caseCount)}
                  className="mt-2"
                >
                  <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
                </Form>
              </details>
            )}
          </section>
        ))}
      </div>
    </AppLayout>
  );
});

// AccountForm aparece uma vez por conta na mesma tela, então os ids levam o dela.
function AccountForm({ projectId, account }: { projectId: number; account?: TestAccount }) {
  const suffix = account?.id ?? 'new';
  return (
    <Form action={saveAccount.bind(null, projectId, account?.id ?? 0)} className="mt-3 grid gap-3 sm:grid-cols-2" autoComplete="off">
      <div>
        <label className="label" htmlFor={`name-${suffix}`}>{t('accounts.name')}</label>
        <input
          id={`name-${suffix}`} name="name" type="text" className="input" defaultValue={account?.name} placeholder={t('accounts.name_example')}
          required
        />
        <FieldError field="name" />
      </div>
      <div>
        <label className="label" htmlFor={`environment-${suffix}`}>{t('bugs.environment')}</label>
        <input
          id={`environment-${suffix}`} name="environment" type="text" className="input" defaultValue={account?.environment} placeholder="Staging"
        />
      </div>
      <div>
        <label className="label" htmlFor={`login-${suffix}`}>{t('accounts.login')}</label>
        <input id={`login-${suffix}`} name="login" type="text" className="input" defaultValue={account?.login} autoComplete="off" required />
        <FieldError field="login" />
      </div>
      <div>
        <label className="label" htmlFor={`password-${suffix}`}>{t('accounts.password')}</label>
        <input
          id={`password-${suffix}`} name="password" type="text" className="input font-mono" defaultValue={account?.password} autoComplete="off"
          spellCheck={false}
        />
      </div>
      <div className="sm:col-span-2">
        <label className="label" htmlFor={`notes-${suffix}`}>
          {t('accounts.notes')} <span className="font-normal text-muted">({t('common.optional')})</span>
        </label>
        <textarea id={`notes-${suffix}`} name="notes" rows={2} className="input" defaultValue={account?.notes} />
      </div>
      <div className="sm:col-span-2"><button type="submit" className="btn-primary">{t('common.save')}</button></div>
    </Form>
  );
}
