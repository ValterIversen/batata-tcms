import { loadReport } from '../shared.ts';
import { pointPassRate } from '@/lib/domain/index.ts';
import { csvResponse } from '@/lib/web/csv.ts';
import { isoDate } from '@/lib/web/format.ts';
import { route } from '@/lib/web/page.ts';

// GET exporta uma linha por execução do recorte, para quem quer cruzar os números em
// planilha.
export const GET = route((viewed) => {
  const { project, executions } = loadReport(viewed);
  return csvResponse(`${project.key}-relatorio.csv`, [
    ['run', 'execucao', 'data', 'total', 'passou', 'falhou', 'bloqueado', 'pulado', 'nao_executado', 'taxa_aprovacao', 'versao'],
    ...executions.map((point) => {
      const { total, passed, failed, blocked, skipped, notRun } = point.progress;
      return [
        point.runName, point.number, isoDate(point.date), total, passed, failed, blocked, skipped, notRun, pointPassRate(point), point.build,
      ];
    }),
  ]);
});
