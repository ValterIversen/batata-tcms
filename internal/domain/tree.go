package domain

// branch é o que uma suíte e uma página de documentação têm em comum: um nome e
// o lugar na árvore.
type branch struct {
	id     int64
	parent *int64
	name   string
}

// treePaths monta o caminho escrito de cada item, como "Produto / Cupom".
func treePaths(branches []branch) map[int64]string {
	byID := make(map[int64]branch, len(branches))
	for _, item := range branches {
		byID[item.id] = item
	}

	paths := make(map[int64]string, len(branches))
	for _, item := range branches {
		path := item.name
		// O limite evita laço infinito se o banco tiver um ciclo.
		for parent, depth := item.parent, 0; parent != nil && depth < len(branches); depth++ {
			above, ok := byID[*parent]
			if !ok {
				break
			}
			path = above.name + " / " + path
			parent = above.parent
		}
		paths[item.id] = path
	}
	return paths
}

// treeDescendants devolve o item e tudo que está abaixo dele.
func treeDescendants(branches []branch, rootID int64) map[int64]bool {
	childrenOf := map[int64][]int64{}
	for _, item := range branches {
		if item.parent != nil {
			childrenOf[*item.parent] = append(childrenOf[*item.parent], item.id)
		}
	}

	result := map[int64]bool{rootID: true}
	queue := []int64{rootID}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, child := range childrenOf[current] {
			if !result[child] {
				result[child] = true
				queue = append(queue, child)
			}
		}
	}

	return result
}
