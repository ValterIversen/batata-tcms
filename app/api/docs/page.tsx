import { headers } from 'next/headers';

import { AppLayout } from '@/components/layout.tsx';
import { Link } from '@/components/link.tsx';
import { openApiSpec } from '@/lib/api/index.ts';
import { publicUrl } from '@/lib/http.ts';
import { page, t } from '@/lib/web/page.ts';

// quickstart é a chamada mais comum: enviar os resultados de uma rodada do pipeline.
const quickstart = (url: string): string => `curl -X POST ${url}/projects/APP/results \\
  -H "Authorization: Bearer $BATATA_TOKEN" \\
  -H "Content-Type: application/json" \\
  -d '{
    "run": "CI main",
    "plan": "Regressivo",
    "build": "1.2.3",
    "close": true,
    "results": [
      { "case": "APP-1", "status": "passed" },
      { "case": "APP-2", "status": "failed", "comment": "Erro 500 ao salvar" }
    ]
  }'`;

const methods = ['get', 'post', 'put', 'patch', 'delete'];
const methodColor: Record<string, string> = { get: 'bg-brand/15 text-brand-text', post: 'bg-accent/15 text-accent-text' };

type Spec = { paths: Record<string, Record<string, { summary: string; description?: string }>> };

// A lista sai do próprio OpenAPI, então ela nunca fica diferente da especificação publicada.
export default page(async ({ app }) => {
  const url = `${publicUrl(app, await headers())}/api/v1`;
  const { paths } = JSON.parse(openApiSpec()) as Spec;
  const endpoints = Object.keys(paths).sort().flatMap((path) =>
    methods.filter((method) => paths[path][method]).map((method) => ({ method, path, ...paths[path][method] })));
  return (
    <AppLayout title={t('api.docs')}>
      <div className="max-w-3xl space-y-5">
        <div>
          <h2 className="text-lg font-semibold">{t('api.docs')}</h2>
          <p className="mt-1 text-sm text-muted">{t('api.intro')}</p>
        </div>
        <section className="card p-5">
          <h3 className="text-sm font-semibold">{t('api.auth')}</h3>
          <p className="mt-1 text-sm text-muted">{t('api.auth_hint')}</p>
          <pre className="mt-3 overflow-x-auto rounded-lg bg-surface-2 p-3 text-xs"><code>Authorization: Bearer batata_...</code></pre>
          <Link href="/account/tokens" className="btn-secondary btn-sm mt-3">{t('tokens.title')}</Link>
        </section>
        <section className="card p-5">
          <h3 className="text-sm font-semibold">{t('api.quickstart')}</h3>
          <pre className="mt-3 overflow-x-auto rounded-lg bg-surface-2 p-3 text-xs"><code>{quickstart(url)}</code></pre>
        </section>
        <section className="card overflow-hidden">
          <div className="border-line flex items-center justify-between border-b px-5 py-3">
            <h3 className="text-sm font-semibold">{t('api.endpoints')}</h3>
            <a href="/api/v1/openapi.json" className="text-xs text-brand-text hover:underline">{t('api.download_spec')}</a>
          </div>
          <ul className="divide-line divide-y">
            {endpoints.map(({ method, path, summary, description }) => (
              <li key={`${method} ${path}`} className="px-5 py-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className={`badge font-mono ${methodColor[method] ?? 'bg-surface-3 text-muted'}`}>{method.toUpperCase()}</span>
                  <code className="font-mono text-xs">{url}{path}</code>
                </div>
                <p className="mt-1 text-sm">{summary}</p>
                {description && <p className="mt-0.5 text-xs text-muted">{description}</p>}
              </li>
            ))}
          </ul>
        </section>
      </div>
    </AppLayout>
  );
});
