import { DocForm } from '@/app/projects/[projectId]/docs/shared.tsx';
import { templateBody } from '@/lib/docs/index.ts';
import { loadDocsFrame } from '@/lib/web/docsframe.ts';
import { page } from '@/lib/web/page.ts';

// O editor em branco ou com um dos modelos.
export default page((viewed) => {
  const frame = loadDocsFrame(viewed);
  const { query, locale } = viewed;
  const template = query.get('template') ?? '';
  return (
    <DocForm frame={frame} template={template} text={{ body: templateBody(template, locale), parentId: Number(query.get('parent')) || null }} />
  );
});
