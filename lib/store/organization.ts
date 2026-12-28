import type { Organization } from '../domain/index.ts';
import { toDate, type Db, type Row } from './db.ts';

export type OrganizationFields = Pick<
  Organization, 'name' | 'colorPrimary' | 'colorSecondary' | 'colorAccent' | 'defaultLocale'
>;

export interface Logo {
  data: Uint8Array;
  mime: string;
}

const columns = `name, length(logo) > 0 AS has_logo, logo_mime, color_primary, color_secondary, color_accent,
  default_locale, require_two_factor, created_at, updated_at`;

// getOrganization devolve null enquanto a instalação não passou pela
// configuração inicial.
export function getOrganization(db: Db): Organization | null {
  const row = db.find(`SELECT ${columns} FROM organization WHERE id = 1`);
  return row ? orgFromRow(row) : null;
}

// createOrganization grava o registro único da organização.
export const createOrganization = (db: Db, org: OrganizationFields, logo: Logo | null, now: Date): Organization =>
  orgFromRow(db.one(`
    INSERT INTO organization (
      id, name, logo, logo_mime, color_primary, color_secondary, color_accent, default_locale, created_at, updated_at
    ) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    RETURNING ${columns}`,
  org.name, logo?.data, logo?.mime, org.colorPrimary, org.colorSecondary, org.colorAccent, org.defaultLocale, now, now));

export const updateOrganization = (db: Db, org: OrganizationFields, now: Date): Organization =>
  orgFromRow(db.one(`
    UPDATE organization SET
      name = ?, color_primary = ?, color_secondary = ?, color_accent = ?, default_locale = ?, updated_at = ?
    WHERE id = 1
    RETURNING ${columns}`,
  org.name, org.colorPrimary, org.colorSecondary, org.colorAccent, org.defaultLocale, now));

export const updateOrganizationLogo = (db: Db, logo: Logo | null, now: Date): void =>
  db.run('UPDATE organization SET logo = ?, logo_mime = ?, updated_at = ? WHERE id = 1', logo?.data, logo?.mime, now);

export const setRequireTwoFactor = (db: Db, on: boolean, now: Date): void =>
  db.run('UPDATE organization SET require_two_factor = ?, updated_at = ? WHERE id = 1', on, now);

// twoFactorInUse diz se alguma conta depende da confirmação em duas etapas.
export const twoFactorInUse = (db: Db): boolean =>
  db.value(`SELECT EXISTS (SELECT 1 FROM users WHERE two_factor = 1)
    OR EXISTS (SELECT 1 FROM organization WHERE require_two_factor = 1)`) === 1;

// organizationLogo devolve os bytes da logo, ou null quando não há.
export function organizationLogo(db: Db): Logo | null {
  const row = db.find('SELECT logo, logo_mime FROM organization WHERE id = 1');
  return row?.logo?.length ? { data: row.logo, mime: row.logo_mime ?? '' } : null;
}

const orgFromRow = (row: Row): Organization => ({
  name: row.name,
  hasLogo: row.has_logo === 1,
  logoMime: row.logo_mime ?? '',
  colorPrimary: row.color_primary,
  colorSecondary: row.color_secondary,
  colorAccent: row.color_accent,
  defaultLocale: row.default_locale,
  requireTwoFactor: row.require_two_factor !== 0,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});
