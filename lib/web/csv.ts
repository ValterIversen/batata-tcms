// csvResponse entrega uma planilha para baixar. O BOM faz o Excel abrir os acentos
// corretamente, e o ponto e vírgula é o separador que ele espera em português.
export function csvResponse(filename: string, rows: (string | number)[][]): Response {
  const text = rows.map((row) => `${row.map(cell).join(';')}\n`).join('');
  return new Response(`\uFEFF${text}`, {
    headers: { 'Content-Type': 'text/csv; charset=utf-8', 'Content-Disposition': `attachment; filename="${filename}"` },
  });
}

const cell = (value: string | number): string => {
  const text = String(value);
  return /^\s|[;"\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
};
