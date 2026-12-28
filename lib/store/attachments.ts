import type { Attachment } from '../domain/index.ts';
import { toDate, type Db, type Row } from './db.ts';

export const createAttachment = (db: Db, attachment: Omit<Attachment, 'id' | 'createdAt'>, now: Date): Attachment =>
  attachmentFromRow(db.one(`
    INSERT INTO attachments (owner_type, owner_id, filename, mime, size, storage_key, uploaded_by, created_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    RETURNING *`,
  attachment.ownerType, attachment.ownerId, attachment.filename, attachment.mime, attachment.size,
  attachment.storageKey, attachment.uploadedBy, now));

export const getAttachment = (db: Db, id: number): Attachment =>
  attachmentFromRow(db.one('SELECT * FROM attachments WHERE id = ?', id));

export const listAttachments = (db: Db, ownerType: string, ownerId: number): Attachment[] =>
  db.all('SELECT * FROM attachments WHERE owner_type = ? AND owner_id = ? ORDER BY created_at', ownerType, ownerId)
    .map(attachmentFromRow);

export const deleteAttachment = (db: Db, id: number): void => db.run('DELETE FROM attachments WHERE id = ?', id);

type StoredFile = Pick<Attachment, 'id' | 'storageKey'>;

// runAttachments são os anexos dos resultados de uma run.
export const runAttachments = (db: Db, runId: number): StoredFile[] =>
  storedFiles(db, `
    owner_type = 'result' AND owner_id IN (
      SELECT er.id FROM execution_results er
      JOIN executions e ON e.id = er.execution_id
      WHERE e.run_id = :id
    )`, runId);

// projectAttachments são todos os anexos de um projeto.
export const projectAttachments = (db: Db, projectId: number): StoredFile[] =>
  storedFiles(db, `
    (owner_type = 'result' AND owner_id IN (
      SELECT er.id FROM execution_results er
      JOIN executions e ON e.id = er.execution_id
      JOIN runs r ON r.id = e.run_id
      WHERE r.project_id = :id
    )) OR (owner_type = 'bug' AND owner_id IN (
      SELECT id FROM bugs WHERE project_id = :id
    )) OR (owner_type = 'doc' AND owner_id = :id)`, projectId);

const storedFiles = (db: Db, where: string, id: number): StoredFile[] =>
  db.all(`SELECT id, storage_key FROM attachments WHERE ${where}`, { id })
    .map((row) => ({ id: row.id, storageKey: row.storage_key }));

const attachmentFromRow = (row: Row): Attachment => ({
  id: row.id,
  ownerType: row.owner_type,
  ownerId: row.owner_id,
  filename: row.filename,
  mime: row.mime,
  size: row.size,
  storageKey: row.storage_key,
  uploadedBy: row.uploaded_by,
  createdAt: toDate(row.created_at),
});
