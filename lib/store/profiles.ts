import { decodePermissions, encodePermissions, type Permission, type Profile } from '../domain/index.ts';
import type { Db, Row } from './db.ts';

const profileSelect = `
  SELECT p.*, (SELECT COUNT(DISTINCT m.user_id) FROM project_members m WHERE m.profile_id = p.id) AS people
  FROM profiles p`;

// listProfiles devolve os perfis em ordem alfabética, com quantas pessoas têm
// cada um.
export const listProfiles = (db: Db): Profile[] => db.all(`${profileSelect} ORDER BY p.name COLLATE NOCASE`).map(profileFromRow);

export const getProfile = (db: Db, id: number): Profile => profileFromRow(db.one(`${profileSelect} WHERE p.id = ?`, id));

export const createProfile = (db: Db, name: string, permissions: Permission[], now: Date): Profile =>
  profileFromRow(db.one('INSERT INTO profiles (name, permissions, created_at, updated_at) VALUES (?, ?, ?, ?) RETURNING *',
    name, encodePermissions(permissions), now, now));

export const updateProfile = (db: Db, id: number, name: string, permissions: Permission[], now: Date): void =>
  db.run('UPDATE profiles SET name = ?, permissions = ?, updated_at = ? WHERE id = ?', name, encodePermissions(permissions), now, id);

export const deleteProfile = (db: Db, id: number): void => db.run('DELETE FROM profiles WHERE id = ?', id);

export const profileFromRow = (row: Row): Profile => ({
  id: row.id,
  name: row.name,
  permissions: decodePermissions(row.permissions),
  people: row.people ?? 0,
});
