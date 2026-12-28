// projectCookie lembra o último projeto aberto, para a navegação não perder o contexto
// entre as telas.
export const projectCookie = 'batata_project';

const sections = ['cases', 'plans', 'runs', 'bugs', 'docs', 'reports', 'webhooks', 'accounts', 'agent'];

// ProjectChoice é um projeto no seletor do topo.
export interface ProjectChoice {
  id: number;
  name: string;
  key: string;
  // home é por onde se entra no projeto.
  home: string;
  canReports: boolean;
  canManage: boolean;
}

// switchUrl leva para a mesma seção em outro projeto, para a troca não jogar a pessoa de
// volta ao começo. Quando o perfil dela lá não abre a seção, vai para a entrada.
export function switchUrl(path: string, to: ProjectChoice): string {
  const section = /^\/projects\/[^/]+\/([^/]+)/.exec(path)?.[1] ?? '';
  if (!sections.includes(section)) return `/projects/${to.id}`;
  if ((section === 'reports' && !to.canReports) || (section === 'webhooks' && !to.canManage)) return to.home;
  return `/projects/${to.id}/${section}`;
}

// isActive marca o item de menu da tela aberta. As telas que contêm outras só acendem no
// próprio endereço: "/projects/1" ficaria aceso em todas as seções do projeto.
export const isActive = (path: string, href: string): boolean =>
  path === href || (!/^\/(projects(\/[^/]+)?)?$/.test(href) && path.startsWith(`${href}/`));
