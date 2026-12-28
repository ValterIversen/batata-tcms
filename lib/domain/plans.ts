import type { CaseStatus, Priority } from './cases.ts';

// TestPlan é um conjunto nomeado de casos com as versões fixadas, reutilizável
// em várias runs.
export interface TestPlan {
  id: number;
  projectId: number;
  name: string;
  description: string;
  active: boolean;
  itemCount: number;
  // createdBy é nulo nos planos anteriores aos perfis.
  createdBy: number | null;
  createdAt: Date;
  updatedAt: Date;
}

// PlanItem é um caso dentro do plano, sempre em uma versão específica.
export interface PlanItem {
  caseId: number;
  versionId: number;
  position: number;
  seq: number;
  suiteId: number;
  archived: boolean;
  version: number;
  status: CaseStatus;
  title: string;
  priority: Priority;
  automated: boolean;
  typeName: string;
  // latestReady é a última versão pronta do caso. Quando for maior que
  // version, o plano está preso a uma versão antiga — a tela avisa.
  latestReady: number;
}

// isOutdated diz se existe uma versão pronta mais nova que a fixada no plano.
export const isOutdated = (item: PlanItem): boolean => item.latestReady > item.version;
