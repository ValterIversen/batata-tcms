import { opensInline } from '@/lib/domain/index.ts';
import { sendAttachment } from '@/lib/http.ts';
import { openAttachment } from '@/lib/service/index.ts';
import { route } from '@/lib/web/page.ts';

// GET entrega um anexo. Imagem, vídeo e PDF abrem no navegador; o resto é baixado com o
// nome original.
export const GET = route(({ app, user, id }, request) => {
  const { attachment, path } = openAttachment(app, user, id('attachmentId'));
  return sendAttachment(request, attachment, path, opensInline(attachment));
});
