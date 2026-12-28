import { hashPassword } from '../auth.ts';
import {
  initialProfiles, ValidationError, validEmail, validHexColor, validLocale, validPassword,
  type Organization, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requireRoot, RuleError, type App } from './app.ts';

// OrganizationInput são os campos editáveis da organização. A logo só vem quando um
// arquivo novo é enviado.
export interface OrganizationInput {
  name: string;
  colorPrimary: string;
  colorSecondary: string;
  colorAccent: string;
  locale: string;
  logo: store.Logo | null;
}

const supportedImages = ['image/png', 'image/jpeg', 'image/svg+xml', 'image/webp'];

function checkOrganization(input: OrganizationInput, errors: ValidationError, nameField: string): store.OrganizationFields {
  const name = input.name.trim();
  if (!name) errors.add(nameField, 'err.required');
  if (!validHexColor(input.colorPrimary)) errors.add('color_primary', 'err.color');
  if (!validHexColor(input.colorSecondary)) errors.add('color_secondary', 'err.color');
  if (!validHexColor(input.colorAccent)) errors.add('color_accent', 'err.color');
  if (input.logo && !supportedImages.includes(input.logo.mime)) errors.add('logo', 'err.logo_format');
  return {
    name,
    colorPrimary: input.colorPrimary,
    colorSecondary: input.colorSecondary,
    colorAccent: input.colorAccent,
    defaultLocale: validLocale(input.locale) ? input.locale : 'pt-BR',
  };
}

// updateOrganization altera nome, paleta, idioma padrão e logo. Só o Root.
export function updateOrganization(app: App, actor: User, input: OrganizationInput): Organization {
  requireRoot(actor);
  const errors = new ValidationError();
  const fields = checkOrganization(input, errors, 'name');
  errors.throwIfAny();
  return app.db.tx(() => {
    if (input.logo) store.updateOrganizationLogo(app.db, input.logo, app.now());
    return store.updateOrganization(app.db, fields, app.now());
  });
}

// SetupInput são os dados da tela de boas-vindas.
export interface SetupInput extends OrganizationInput {
  rootName: string;
  rootEmail: string;
  rootPassword: string;
}

// needsSetup indica se a instalação ainda não foi configurada.
export const needsSetup = (app: App): boolean => store.getOrganization(app.db) === null;

// setup cria a organização, o usuário Root e os perfis iniciais. Só funciona uma
// vez.
export async function setup(app: App, input: SetupInput): Promise<User> {
  if (!needsSetup(app)) throw new RuleError('already_setup');
  const errors = new ValidationError();
  const organization = checkOrganization(input, errors, 'org_name');
  const name = input.rootName.trim();
  const email = input.rootEmail.trim();
  if (!name) errors.add('root_name', 'err.required');
  if (!validEmail(email)) errors.add('root_email', 'err.email');
  if (!validPassword(input.rootPassword)) errors.add('root_password', 'err.password_min');
  errors.throwIfAny();

  const passwordHash = await hashPassword(input.rootPassword);
  return app.db.tx(() => {
    // Outro envio pode ter terminado enquanto a senha era preparada.
    if (!needsSetup(app)) throw new RuleError('already_setup');
    const now = app.now();
    store.createOrganization(app.db, organization, input.logo, now);
    const locale = organization.defaultLocale;
    const root = store.createUser(app.db, {
      email, name, passwordHash, isRoot: true, mustChangePassword: false, locale, theme: 'system',
    }, now);
    for (const profile of initialProfiles(locale === 'en' ? 'Manager' : 'Gestor')) {
      store.createProfile(app.db, profile.name, profile.permissions, now);
    }
    return root;
  });
}
