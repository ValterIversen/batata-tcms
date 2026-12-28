import {
  memberAccess,
  type Assignee, type Member, type Permission, type Profile, type Project, type ProjectMembership,
} from '../domain/index.ts';
import { nullDate, toDate, type Db, type Row } from './db.ts';
import { profileFromRow } from './profiles.ts';

export const getProject = (db: Db, id: number): Project => projectFromRow(db.one('SELECT * FROM projects WHERE id = ?', id));

export const getProjectByKey = (db: Db, key: string): Project =>
  projectFromRow(db.one('SELECT * FROM projects WHERE upper(key) = upper(?)', key));

// listProjects devolve todos os projetos. Usado pelo Root.
export const listProjects = (db: Db, includeArchived: boolean): Project[] =>
  db.all(`SELECT * FROM projects ${includeArchived ? '' : 'WHERE archived_at IS NULL'} ORDER BY name COLLATE NOCASE`).map(projectFromRow);

// listProjectsForUser devolve apenas os projetos de que o usuário participa,
// junto do perfil em cada um.
export const listProjectsForUser = (db: Db, userId: number, includeArchived: boolean): ProjectMembership[] =>
  db.all(`
    SELECT p.*, m.profile_id, f.name AS profile_name, f.permissions
    FROM projects p
    JOIN project_members m ON m.project_id = p.id
    JOIN profiles f ON f.id = m.profile_id
    WHERE m.user_id = ? ${includeArchived ? '' : 'AND p.archived_at IS NULL'}
    ORDER BY p.name COLLATE NOCASE`, userId).map((row) => ({
    project: projectFromRow(row),
    access: memberAccess(joinedProfile(row)),
  }));

export const createProject = (db: Db, key: string, name: string, description: string, now: Date): Project =>
  projectFromRow(db.one('INSERT INTO projects (key, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?) RETURNING *',
    key, name, description, now, now));

export const updateProject = (db: Db, id: number, key: string, name: string, description: string, now: Date): Project =>
  projectFromRow(db.one('UPDATE projects SET key = ?, name = ?, description = ?, updated_at = ? WHERE id = ? RETURNING *',
    key, name, description, now, id));

// setProjectArchived arquiva (data preenchida) ou restaura (data nula).
export const setProjectArchived = (db: Db, id: number, archivedAt: Date | null, now: Date): void =>
  db.run('UPDATE projects SET archived_at = ?, updated_at = ? WHERE id = ?', archivedAt, now, id);

export const deleteProject = (db: Db, id: number): void => db.run('DELETE FROM projects WHERE id = ?', id);

// getMemberProfile devolve o perfil do usuário no projeto, ou null quando ele não
// participa.
export function getMemberProfile(db: Db, projectId: number, userId: number): Profile | null {
  const row = db.find(`
    SELECT p.*
    FROM project_members m
    JOIN profiles p ON p.id = m.profile_id
    WHERE m.project_id = ? AND m.user_id = ?`, projectId, userId);
  return row ? profileFromRow(row) : null;
}

export const listProjectMembers = (db: Db, projectId: number): Member[] =>
  db.all(`
    SELECT m.user_id, m.created_at, m.profile_id, p.name AS profile_name, p.permissions,
      u.name AS user_name, u.email AS user_email, u.active AS user_active
    FROM project_members m
    JOIN profiles p ON p.id = m.profile_id
    JOIN users u ON u.id = m.user_id
    WHERE m.project_id = ?
    ORDER BY u.name COLLATE NOCASE`, projectId).map((row) => ({
    userId: row.user_id,
    userName: row.user_name,
    userEmail: row.user_email,
    userActive: row.user_active !== 0,
    profile: joinedProfile(row),
    createdAt: toDate(row.created_at),
  }));

// listAssignees lista quem pode ser responsável por algo no projeto: todos que
// participam ou, com uma permissão, só quem a tem. O Root entra mesmo sem
// participar, porque enxerga e executa tudo.
export const listAssignees = (db: Db, projectId: number, permission?: Permission): Assignee[] =>
  db.all(`
    SELECT u.id, u.name
    FROM users u
    LEFT JOIN project_members m ON m.user_id = u.id AND m.project_id = ?
    LEFT JOIN profiles p ON p.id = m.profile_id
    WHERE u.active = 1
      AND (u.is_root = 1 OR (p.id IS NOT NULL AND instr(',' || p.permissions || ',', ?) > 0))
    ORDER BY u.name COLLATE NOCASE`, projectId, permission ? `,${permission},` : '')
    .map(({ id, name }) => ({ id, name }));

export const setProjectMember = (db: Db, projectId: number, userId: number, profileId: number, now: Date): void =>
  db.run(`
    INSERT INTO project_members (project_id, user_id, profile_id, created_at)
    VALUES (?, ?, ?, ?)
    ON CONFLICT (project_id, user_id) DO UPDATE SET profile_id = excluded.profile_id`, projectId, userId, profileId, now);

export const removeProjectMember = (db: Db, projectId: number, userId: number): void =>
  db.run('DELETE FROM project_members WHERE project_id = ? AND user_id = ?', projectId, userId);

const joinedProfile = (row: Row): Profile =>
  profileFromRow({ id: row.profile_id, name: row.profile_name, permissions: row.permissions });

const projectFromRow = (row: Row): Project => ({
  id: row.id,
  key: row.key,
  name: row.name,
  description: row.description,
  archived: row.archived_at !== null,
  archivedAt: nullDate(row.archived_at),
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});
