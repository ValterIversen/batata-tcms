import type { Access, Profile } from './profiles.ts';

// Organization é o registro único de configuração da instalação.
export interface Organization {
  name: string;
  hasLogo: boolean;
  logoMime: string;
  colorPrimary: string;
  colorSecondary: string;
  colorAccent: string;
  defaultLocale: string;
  // requireTwoFactor exige a confirmação em duas etapas de todas as contas.
  requireTwoFactor: boolean;
  createdAt: Date | null;
  updatedAt: Date | null;
}

export interface User {
  id: number;
  email: string;
  name: string;
  isRoot: boolean;
  mustChangePassword: boolean;
  locale: string;
  theme: string;
  active: boolean;
  // twoFactor diz que a pessoa ligou a confirmação em duas etapas.
  twoFactor: boolean;
  createdAt: Date;
  updatedAt: Date;
  // via é o nome do token quando o usuário age pela API. Fica registrado no
  // que ele criar, para separar o trabalho do pipeline ou da IA do trabalho
  // feito à mão.
  via: string;
}

export interface Project {
  id: number;
  key: string;
  name: string;
  description: string;
  archived: boolean;
  archivedAt: Date | null;
  createdAt: Date;
  updatedAt: Date;
}

// ProjectMembership é um projeto acompanhado do que o usuário pode fazer nele.
export interface ProjectMembership {
  project: Project;
  access: Access;
}

// Member é a participação de um usuário em um projeto, com os dados do usuário
// já carregados para exibição.
export interface Member {
  userId: number;
  userName: string;
  userEmail: string;
  userActive: boolean;
  profile: Profile;
  createdAt: Date;
}
