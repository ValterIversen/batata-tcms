// Branch é o que uma suíte e uma página de documentação têm em comum: um nome e
// o lugar na árvore.
export interface Branch {
  id: number;
  parentId: number | null;
  name: string;
}

// treePaths monta o caminho escrito de cada item, como "Produto / Cupom".
export function treePaths(branches: Branch[]): Map<number, string> {
  const byId = new Map(branches.map((item) => [item.id, item]));
  const paths = new Map<number, string>();
  for (const item of branches) {
    let path = item.name;
    let parent = item.parentId;
    // O limite evita laço infinito se o banco tiver um ciclo.
    for (let depth = 0; parent !== null && depth < branches.length; depth++) {
      const above = byId.get(parent);
      if (!above) break;
      path = `${above.name} / ${path}`;
      parent = above.parentId;
    }
    paths.set(item.id, path);
  }
  return paths;
}

// treeDescendants devolve o item e tudo que está abaixo dele.
export function treeDescendants(branches: Branch[], rootId: number): Set<number> {
  const childrenOf = new Map<number, number[]>();
  for (const item of branches) {
    if (item.parentId === null) continue;
    const children = childrenOf.get(item.parentId);
    if (children) children.push(item.id);
    else childrenOf.set(item.parentId, [item.id]);
  }
  // Um Set percorre também o que entra durante a volta.
  const result = new Set([rootId]);
  for (const current of result) {
    for (const child of childrenOf.get(current) ?? []) result.add(child);
  }
  return result;
}
