import type { ProjectMembership, User } from '../domain/index.ts';
import * as store from '../store/index.ts';
import type { App } from './app.ts';
import { listProjects } from './projects.ts';

// dashboardItems limita cada lista do início: é um atalho, não um relatório.
const dashboardItems = 6;

// Dashboard é o que a pessoa vê ao entrar: onde continuar e o que está aberto.
export interface Dashboard {
  projects: ProjectMembership[];
  executions: store.OpenExecutionItem[];
  bugs: store.PendingBugItem[];
}

export const dashboard = (app: App, actor: User): Dashboard => ({
  projects: listProjects(app, actor),
  executions: store.openExecutionsFor(app.db, actor, dashboardItems),
  bugs: store.pendingBugsFor(app.db, actor, dashboardItems),
});
