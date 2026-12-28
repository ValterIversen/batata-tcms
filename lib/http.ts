import { createReadStream, statSync } from 'node:fs';
import { Readable } from 'node:stream';

import type { Attachment } from './domain/index.ts';
import { SystemError } from './errors.ts';
import { maxFileSize } from './files.ts';
import type { App } from './service/index.ts';

// partialHeader marca o pedido de uma parte da página, feito pelo próprio Next ao trocar de
// tela ou depois de uma ação.
export const partialHeader = 'x-batata-partial';

// publicUrl é o endereço público da instalação: o configurado ou, na falta dele, o
// mesmo pelo qual a requisição chegou.
export function publicUrl(app: Pick<App, 'baseUrl'>, headers: Headers): string {
  if (app.baseUrl) return app.baseUrl;
  const scheme = headers.get('x-forwarded-proto')?.split(',')[0].trim() === 'https' ? 'https' : 'http';
  return `${scheme}://${headers.get('host') ?? 'localhost'}`;
}

// BodyTooLargeError é lançado ao ler um corpo maior que o limite.
export class BodyTooLargeError extends SystemError {
  static kind = 'BodyTooLargeError';

  constructor() {
    super('corpo maior que o limite');
  }
}

// maxUploadBody é o maior corpo aceito num envio de arquivo. A folga cobre os outros
// campos do formulário.
export const maxUploadBody = maxFileSize + (1 << 20);

// limitBody devolve a requisição com a leitura interrompida ao passar do limite. O
// tamanho declarado é conferido antes, mas quem envia pode não declarar nenhum.
export function limitBody(request: Request, limit: number): Request {
  if (Number(request.headers.get('content-length')) > limit) throw new BodyTooLargeError();
  if (!request.body) return request;
  let size = 0;
  const counter = new TransformStream<Uint8Array, Uint8Array>({
    transform(chunk, controller) {
      size += chunk.length;
      if (size > limit) throw new BodyTooLargeError();
      controller.enqueue(chunk);
    },
  });
  return new Request(request.url, {
    method: request.method, headers: request.headers, body: request.body.pipeThrough(counter), duplex: 'half',
  } as RequestInit);
}

// readUpload lê o arquivo do campo "file" de um formulário. Devolve null quando ele não
// veio.
export async function readUpload(request: Request): Promise<File | null> {
  const limited = limitBody(request, maxUploadBody);
  try {
    const file = (await limited.formData()).get('file');
    return file instanceof File ? file : null;
  } catch (error) {
    for (let cause = error; cause instanceof Error; cause = cause.cause) if (cause instanceof BodyTooLargeError) throw cause;
    return null;
  }
}

// attachmentHeader monta o Content-Disposition de um arquivo com qualquer nome.
export const attachmentHeader = (filename: string, inline = false): string =>
  `${inline ? 'inline' : 'attachment'}; filename*=UTF-8''${encodeURIComponent(filename).replace(/['()*]/g, (char) => `%${char.charCodeAt(0).toString(16).toUpperCase()}`)}`;

// sendAttachment entrega um anexo. O navegador pede os vídeos em trechos, então o
// cabeçalho Range é respeitado.
export function sendAttachment(request: Request, attachment: Attachment, path: string, inline = false): Response {
  const { size } = statSync(path);
  const modified = Math.floor(attachment.createdAt.getTime() / 1000) * 1000;
  const headers = new Headers({
    'Accept-Ranges': 'bytes',
    'Content-Disposition': attachmentHeader(attachment.filename, inline),
    'Content-Type': attachment.mime || 'application/octet-stream',
    'Last-Modified': new Date(modified).toUTCString(),
    'X-Content-Type-Options': 'nosniff',
    // O anexo é de quem participa do projeto: só o navegador da pessoa guarda.
    'Cache-Control': 'private, no-cache',
  });
  if (Date.parse(request.headers.get('if-modified-since') ?? '') >= modified) return new Response(null, { status: 304, headers });

  const range = parseRange(request.headers.get('range'), size);
  if (range === 'invalid') {
    headers.set('Content-Range', `bytes */${size}`);
    return new Response(null, { status: 416, headers });
  }
  const { start, end } = range ?? { start: 0, end: size - 1 };
  headers.set('Content-Length', String(end - start + 1));
  if (range) headers.set('Content-Range', `bytes ${start}-${end}/${size}`);
  const body = size === 0 || request.method === 'HEAD'
    ? null
    : Readable.toWeb(createReadStream(path, { start, end })) as ReadableStream;
  return new Response(body, { status: range ? 206 : 200, headers });
}

// parseRange lê um trecho só, como "bytes=0-99" ou "bytes=-500". Devolve null quando o
// arquivo deve ir inteiro.
function parseRange(header: string | null, size: number): { start: number; end: number } | 'invalid' | null {
  const match = /^bytes=(\d*)-(\d*)$/.exec(header ?? '');
  if (!match || (!match[1] && !match[2])) return null;
  const last = size - 1;
  const start = match[1] ? Number(match[1]) : Math.max(0, size - Number(match[2]));
  const end = match[1] && match[2] ? Math.min(Number(match[2]), last) : last;
  return start > end ? 'invalid' : { start, end };
}
