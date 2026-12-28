import { createReadStream } from 'node:fs';

import { attachmentMime, invalid, NotFoundError, type Attachment, type User } from '../domain/index.ts';
import { FileTooLargeError, type Content } from '../files.ts';
import * as store from '../store/index.ts';
import { requirePermission, requireView, RuleError, type App } from './app.ts';
import { editableBug } from './bugs.ts';
import { editableResult } from './runs.ts';

// Upload é um arquivo que alguém enviou.
export interface Upload {
  filename: string;
  mime: string;
  content: Content;
}

// attachToResult guarda um anexo do resultado (print, vídeo, log).
export async function attachToResult(app: App, actor: User, executionId: number, caseId: number, file: Upload): Promise<Attachment> {
  return saveAttachment(app, actor, 'result', editableResult(app, actor, executionId, caseId).result.id, file);
}

// attachToBug guarda um anexo do bug (print, vídeo, log).
export async function attachToBug(app: App, actor: User, bugId: number, file: Upload): Promise<Attachment> {
  return saveAttachment(app, actor, 'bug', editableBug(app, actor, bugId).id, file);
}

// attachToDocs guarda uma imagem da documentação. Ela é do projeto, e não da página:
// a página nova ainda nem existe quando a imagem é colada no texto.
export async function attachToDocs(app: App, actor: User, projectId: number, file: Upload): Promise<Attachment> {
  requirePermission(app, actor, projectId, 'docs.write');
  return saveAttachment(app, actor, 'doc', projectId, file);
}

// saveAttachment grava o arquivo e o registro dele. Quem chama já conferiu a
// permissão.
async function saveAttachment(app: App, actor: User, ownerType: string, ownerId: number, file: Upload): Promise<Attachment> {
  if (!app.files) throw new RuleError('no_file_storage');
  let saved;
  try {
    saved = await app.files.save(file.content, file.filename);
  } catch (error) {
    throw error instanceof FileTooLargeError ? invalid('attachment', 'err.attachment_too_large') : error;
  }
  try {
    return store.createAttachment(app.db, {
      ownerType,
      ownerId,
      filename: cleanFilename(file.filename),
      mime: attachmentMime(file.filename, file.mime),
      size: saved.size,
      storageKey: saved.key,
      uploadedBy: actor.id,
    }, app.now());
  } catch (error) {
    // Não deixa arquivo órfão no disco se o banco falhar.
    app.files.delete(saved.key);
    throw error;
  }
}

// cleanFilename guarda um nome legível, sem caminho.
function cleanFilename(filename: string): string {
  const name = filename.slice(Math.max(filename.lastIndexOf('/'), filename.lastIndexOf('\\')) + 1).trim();
  return [...name].slice(0, 120).join('') || 'anexo';
}

// openAttachment devolve o anexo e o caminho do arquivo, validando o acesso ao
// projeto.
export function openAttachment(app: App, actor: User, attachmentId: number): { attachment: Attachment; path: string } {
  const attachment = store.getAttachment(app.db, attachmentId);
  requireView(app, actor, attachmentProject(app, attachment));
  const path = app.files?.path(attachment.storageKey);
  if (!path) throw new NotFoundError();
  return { attachment, path };
}

export const readAttachment = (path: string): AsyncIterable<Uint8Array> => createReadStream(path);

// deleteAttachment remove o anexo e o arquivo. Apaga quem poderia ter anexado.
export function deleteAttachment(app: App, actor: User, attachmentId: number): void {
  const attachment = store.getAttachment(app.db, attachmentId);
  if (attachment.ownerType === 'result') {
    const { executionId, caseId } = store.getResult(app.db, attachment.ownerId);
    editableResult(app, actor, executionId, caseId);
  } else if (attachment.ownerType === 'bug') {
    editableBug(app, actor, attachment.ownerId);
  } else {
    requirePermission(app, actor, attachmentProject(app, attachment), 'docs.write');
  }
  deleteWithFiles(app, [attachment], () => {});
}

// attachmentProject diz de que projeto é o anexo, que é quem define o acesso.
function attachmentProject(app: App, { ownerType, ownerId }: Attachment): number {
  switch (ownerType) {
    case 'result': {
      const { executionId } = store.getResult(app.db, ownerId);
      return store.getRun(app.db, store.getExecution(app.db, executionId).runId).projectId;
    }
    case 'bug':
      return store.getBug(app.db, ownerId).projectId;
    case 'doc':
      return ownerId;
    default:
      throw new NotFoundError();
  }
}

// deleteWithFiles apaga um registro e os anexos que ficariam sem dono. Quem chama lê
// a lista antes, porque a exclusão leva os resultados junto.
export function deleteWithFiles(app: App, attachments: Pick<Attachment, 'id' | 'storageKey'>[], remove: () => void): void {
  app.db.tx(() => {
    remove();
    for (const { id } of attachments) store.deleteAttachment(app.db, id);
  });
  for (const { storageKey } of attachments) app.files?.delete(storageKey);
}
