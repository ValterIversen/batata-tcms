import { cookies, headers } from 'next/headers';
import { forbidden, notFound, redirect } from 'next/navigation';
import { cache, type ReactNode } from 'react';

import {
  can, ForbiddenError, noAccess, NotFoundError,
  type Access, type Organization, type Project, type ProjectMembership, type User,
} from '../domain/index.ts';
import { resolveLocale, translator, type Translate } from '../i18n/index.ts';
import { getRuntime } from '../runtime.ts';
import { listProjects, type App } from '../service/index.ts';
import { getOrganization } from '../store/index.ts';
import { flashCookie, readFlash, type Flash } from './flash.ts';
import { projectCookie } from './sections.ts';
import { sessionUser } from './session.ts';

export const passwordPath = '/account/password';

// Viewer é quem está vendo a tela, com o idioma e a organização.
export interface Viewer {
  app: App;
  // Antes da configuração inicial, não há organização.
  org: Organization | null;
  user: User | null;
  locale: string;
  t: Translate;
}

// loadViewer lê o que vale para a requisição inteira. O cache é do React: a moldura e a
// tela pedem o mesmo, e o banco é lido uma vez só.
export const loadViewer = cache(async (): Promise<Viewer> => {
  const accept = (await headers()).get('accept-language') ?? '';
  const { app } = getRuntime();
  const org = getOrganization(app.db);
  const user = await sessionUser();
  const locale = resolveLocale(user?.locale ?? '', org?.defaultLocale ?? '', accept);
  return { app, org, user, locale, t: translator(locale) };
});

// Page reúne o que uma tela precisa.
export interface Page extends Viewer {
  org: Organization;
  user: User;
  flash: Flash | null;
  // project é o projeto em foco: o do endereço ou, na falta dele, o último visitado. A
  // lateral mostra as seções dele, mesmo em telas fora do projeto.
  project: Project | null;
  // access é o que a pessoa pode fazer no projeto em foco.
  access: Access;
  // projects alimenta o seletor do topo.
  projects: ProjectMembership[];
  // canCreateProjects vale para o Root e para quem já gerencia algum projeto.
  canCreateProjects: boolean;
  query: URLSearchParams;
  // id lê um número do endereço. O que não é número não existe.
  id: (name: string) => number;
}

type Params = Record<string, string>;

const pageId = (params: Params) => (name: string): number => {
  const id = Number(params[name]);
  if (!Number.isSafeInteger(id) || id <= 0) throw new NotFoundError();
  return id;
};

// Options diz quem pode abrir uma tela. Sem nenhuma, basta ter entrado.
export interface Options {
  // root restringe a tela ao Root.
  root?: boolean;
  // open deixa entrar quem ainda não tem sessão.
  open?: boolean;
  // setup é a configuração inicial, que só existe enquanto não há organização.
  setup?: boolean;
  // temporary deixa passar quem ainda precisa trocar a senha temporária.
  temporary?: boolean;
}

// admit leva cada um para onde precisa ir antes de abrir a tela pedida.
export function admit({ org, user }: Viewer, options: Options): void {
  if (options.setup) return org ? redirect('/') : undefined;
  if (!org) redirect('/setup');
  if (options.open) return;
  if (!user) redirect('/login');
  if (user.mustChangePassword && !options.temporary) redirect(passwordPath);
  if (options.root && !user.isRoot) forbidden();
}

async function openPage(params: Params, query: URLSearchParams, options: Options): Promise<Page> {
  const viewer = await loadViewer();
  admit(viewer, options);
  const jar = await cookies();

  const all = viewer.user && !options.open ? listProjects(viewer.app, viewer.user, true) : [];
  // Os arquivados ficam fora da navegação, mas quem gerencia só um deles ainda pode
  // criar outro projeto.
  const projects = all.filter(({ project }) => !project.archived);
  const wanted = Number(params.projectId ?? jar.get(projectCookie)?.value);
  const focus = projects.find(({ project }) => project.id === wanted) ?? projects.at(0);
  return {
    ...viewer,
    org: viewer.org!,
    // Nas telas abertas a pessoa pode não ter entrado, e elas não usam este campo.
    user: viewer.user!,
    flash: readFlash(jar.get(flashCookie)?.value, viewer.t),
    project: focus?.project ?? null,
    access: focus?.access ?? noAccess(),
    projects,
    canCreateProjects: viewer.user?.isRoot || all.some(({ access }) => can(access, 'project.manage')),
    query,
    id: pageId(params),
  };
}

const slot = cache((): { page?: Page } => ({}));

// current devolve a tela que está sendo montada, para os componentes não receberem a
// mesma coisa um do outro. Só vale em componentes do servidor.
export function current(): Page {
  const { page } = slot();
  if (!page) throw new Error('current() só vale dentro de uma tela');
  return page;
}

// t traduz para o idioma de quem está vendo a tela.
export const t: Translate = (key, ...args) => current().t(key, ...args);

// plural escreve "1 caso" ou "3 casos", em vez de "caso(s)".
export const plural = (key: string, count: number): string => t(`${key}_${count === 1 ? 'one' : 'many'}`, count);

// guarded traduz os erros do sistema para as páginas de erro do Next.
export async function guarded<T>(run: () => T | Promise<T>): Promise<T> {
  try {
    return await run();
  } catch (error) {
    if (error instanceof NotFoundError) notFound();
    if (error instanceof ForbiddenError) forbidden();
    throw error;
  }
}

interface PageProps {
  params: Promise<Params>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

// page monta uma tela: confere quem pode abri-la e entrega o que ela precisa.
export const page = (render: (page: Page) => ReactNode | Promise<ReactNode>, options: Options = {}) =>
  async function Screen({ params, searchParams }: PageProps): Promise<ReactNode> {
    const query = new URLSearchParams();
    for (const [name, values] of Object.entries(await searchParams)) {
      for (const value of [values ?? []].flat()) query.append(name, value);
    }
    return guarded(async () => {
      const opened = await openPage(await params, query, options);
      slot().page = opened;
      return render(opened);
    });
  };

// openErrorPage prepara as telas de erro. O Next as monta junto com toda tela, para o caso
// de precisar delas, então elas não podem tomar o lugar da que está sendo aberta.
export async function openErrorPage(): Promise<Page> {
  const viewer = await loadViewer();
  const page = await openPage({}, new URLSearchParams(), viewer.org ? { open: true } : { setup: true });
  slot().page ??= page;
  return page;
}

// route responde a um download ou a outra resposta que não é uma tela.
export const route = (respond: (page: Page, request: Request) => Response | Promise<Response>) =>
  async (request: Request, { params }: { params: Promise<Params> }): Promise<Response> => guarded(async () =>
    respond(await openPage(await params, new URL(request.url).searchParams, {}), request));
