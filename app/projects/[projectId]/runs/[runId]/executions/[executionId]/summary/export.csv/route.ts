import { loadReport } from '../../shared.ts';
import { bugKey, caseKey } from '@/lib/domain/index.ts';
import { csvResponse } from '@/lib/web/csv.ts';
import { route } from '@/lib/web/page.ts';

// GET exporta uma linha por caso executado. Cada um pode ter vários bugs, e a coluna lista
// os identificadores.
export const GET = route((viewed) => {
  const { project, execution, results, bugs } = loadReport(viewed);
  return csvResponse(`${project.key}-execucao-${execution.number}.csv`, [
    ['caso', 'titulo', 'versao', 'status', 'executado_por', 'comentario', 'bugs'],
    ...results.map((result) => [
      caseKey(project.key, result.seq), result.title, result.version, result.status, result.executedByName, result.comment,
      bugs.filter((bug) => bug.caseId === result.caseId).map((bug) => bugKey(project.key, bug.seq)).join(', '),
    ]),
  ]);
});
