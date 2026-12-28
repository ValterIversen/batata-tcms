import { createWebhook, deleteWebhook, updateWebhook } from '@/app/projects/[projectId]/webhooks/actions.ts';
import { FieldError, Form } from '@/components/client/form.tsx';
import { AppLayout, EmptyState } from '@/components/layout.tsx';
import { webhookEvents, type Webhook, type WebhookEvent } from '@/lib/domain/index.ts';
import { getProject, listWebhooks } from '@/lib/service/index.ts';
import { longDate } from '@/lib/web/format.ts';
import { page, t } from '@/lib/web/page.ts';

export default page(({ app, user, id }) => {
  const { project } = getProject(app, user, id('projectId'));
  const webhooks = listWebhooks(app, user, project.id);
  return (
    <AppLayout title={t('webhooks.title')}>
      <div className="max-w-3xl space-y-4">
        <Form action={createWebhook.bind(null, project.id)} className="card p-5">
          <h3 className="mb-3 text-sm font-semibold">{t('webhooks.new')}</h3>
          <div className="space-y-4">
            <div>
              <label className="label" htmlFor="url">{t('webhooks.url')}</label>
              <input id="url" name="url" type="url" className="input" placeholder="https://hooks.slack.com/services/..." required />
              <FieldError field="url" />
            </div>
            <div>
              <label className="label" htmlFor="secret">{t('webhooks.secret')}</label>
              <input id="secret" name="secret" type="text" className="input" />
              <p className="hint">{t('webhooks.secret_hint')}</p>
            </div>
            <div>
              <span className="label">{t('webhooks.events')}</span>
              <div className="flex flex-wrap gap-4 text-sm"><Events selected={[]} /></div>
              <p className="hint">{t('webhooks.events_hint')}</p>
            </div>
          </div>
          <button type="submit" className="btn-primary mt-5">{t('common.create')}</button>
        </Form>
        {webhooks.length === 0 ? <EmptyState title={t('webhooks.empty')} text={t('webhooks.empty_hint')} /> : (
          <div className="space-y-3">{webhooks.map((webhook) => <WebhookCard key={webhook.id} webhook={webhook} />)}</div>
        )}
      </div>
    </AppLayout>
  );
});

const Events = ({ selected }: { selected: WebhookEvent[] }) => webhookEvents.map((event) => (
  <label key={event} className="flex cursor-pointer items-center gap-2">
    <input type="checkbox" name="events" value={event} className="rounded border-line" defaultChecked={selected.includes(event)} />
    {t(`event.${event}`)}
  </label>
));

const WebhookCard = ({ webhook }: { webhook: Webhook }) => (
  <div className="card flex flex-wrap items-start justify-between gap-3 p-4">
    <Form
      id={`webhook-${webhook.id}`} action={updateWebhook.bind(null, webhook.projectId, webhook.id)} className="min-w-64 flex-1 space-y-3"
    >
      <input name="url" type="url" className="input font-mono text-xs" aria-label={t('webhooks.url')} defaultValue={webhook.url} required />
      <div className="flex flex-wrap items-center gap-4 text-xs">
        <Events selected={webhook.events} />
        <label className="flex cursor-pointer items-center gap-2">
          <input type="checkbox" name="active" value="true" className="rounded border-line" defaultChecked={webhook.active} />
          {t('common.active')}
        </label>
      </div>
      <input
        name="secret" type="text" className="input text-xs" defaultValue={webhook.secret} placeholder={t('webhooks.secret')}
        aria-label={t('webhooks.secret')}
      />
      <p className="text-xs text-muted">
        {webhook.lastSentAt ? (
          <>
            {t('webhooks.last_delivery')}: {longDate(webhook.lastSentAt)}
            {webhook.lastStatus > 0 && ` · ${webhook.lastStatus}`}
            {webhook.lastError && <> · <span className="text-danger">{webhook.lastError}</span></>}
          </>
        ) : t('webhooks.never_sent')}
      </p>
    </Form>
    <div className="flex gap-2">
      <button type="submit" form={`webhook-${webhook.id}`} className="btn-secondary btn-sm">{t('common.save')}</button>
      <Form action={deleteWebhook.bind(null, webhook.projectId, webhook.id)} confirm={t('common.confirm_delete')}>
        <button type="submit" className="btn-danger btn-sm">{t('common.delete')}</button>
      </Form>
    </div>
  </div>
);
