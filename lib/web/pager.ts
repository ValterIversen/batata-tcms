// Pager é a paginação de uma lista, preservando os filtros do endereço.
export interface Pager {
  page: number;
  pages: number;
  total: number;
  // first e last são os números do primeiro e do último item da página.
  first: number;
  last: number;
  // range é o trecho da lista, para a consulta.
  range: { limit: number; offset: number };
  url: (page: number) => string;
}

// paginate lê a página pedida no endereço. Uma página que não existe vira a mais próxima.
export function paginate(path: string, query: URLSearchParams, total: number, size: number): Pager {
  const pages = Math.ceil(total / size);
  const page = Math.max(1, Math.min(Math.trunc(Number(query.get('page'))) || 1, pages));
  return {
    page, pages, total,
    first: (page - 1) * size + 1,
    last: Math.min(page * size, total),
    range: { limit: size, offset: (page - 1) * size },
    url: (target) => {
      const next = new URLSearchParams(query);
      next.set('page', String(target));
      return `${path}?${next}`;
    },
  };
}
