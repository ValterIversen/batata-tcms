package docs

import "strings"

// LineKind é o que aconteceu com uma linha entre dois textos.
type LineKind string

const (
	LineSame    LineKind = "same"
	LineAdded   LineKind = "added"
	LineRemoved LineKind = "removed"
	// LineSkipped resume um trecho igual longe das mudanças.
	LineSkipped LineKind = "skipped"
)

// Line é uma linha da comparação.
type Line struct {
	Kind LineKind
	Text string
	// Skipped é quantas linhas iguais o trecho resume.
	Skipped int
}

const (
	// diffContext é quantas linhas iguais aparecem em volta de cada mudança.
	diffContext = 3
	// diffLimit barra a comparação fina de textos enormes, que pediria memória
	// demais. Acima dele, o trecho aparece trocado por inteiro.
	diffLimit = 4_000_000
)

// Diff compara dois textos linha a linha. Sem mudança, devolve vazio.
func Diff(before, after string) []Line {
	before, after = normalizeLines(before), normalizeLines(after)
	if before == after {
		return nil
	}
	return collapse(diffLines(splitLines(before), splitLines(after)))
}

// normalizeLines tira o que não aparece na tela: o navegador manda as quebras
// como \r\n.
func normalizeLines(value string) string {
	return strings.TrimRight(strings.ReplaceAll(value, "\r\n", "\n"), "\n ")
}

func splitLines(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, "\n")
}

// diffLines acha a maior sequência em comum. O começo e o fim iguais saem antes:
// na maioria das edições, é quase o texto todo.
func diffLines(a, b []string) []Line {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	lines := mark(nil, LineSame, a[:prefix])
	lines = append(lines, diffMiddle(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix])...)
	return mark(lines, LineSame, a[len(a)-suffix:])
}

func diffMiddle(a, b []string) []Line {
	if len(a)*len(b) > diffLimit {
		return mark(mark(nil, LineRemoved, a), LineAdded, b)
	}

	// common[i][j] é o tamanho do que há em comum entre a[i:] e b[j:].
	common := make([][]int32, len(a)+1)
	for i := range common {
		common[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}

	lines := []Line{}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			lines = append(lines, Line{Kind: LineSame, Text: a[i]})
			i, j = i+1, j+1
		case common[i+1][j] >= common[i][j+1]:
			lines = append(lines, Line{Kind: LineRemoved, Text: a[i]})
			i++
		default:
			lines = append(lines, Line{Kind: LineAdded, Text: b[j]})
			j++
		}
	}
	return mark(mark(lines, LineRemoved, a[i:]), LineAdded, b[j:])
}

func mark(lines []Line, kind LineKind, texts []string) []Line {
	for _, value := range texts {
		lines = append(lines, Line{Kind: kind, Text: value})
	}
	return lines
}

// collapse troca os trechos iguais longe das mudanças por um resumo.
func collapse(lines []Line) []Line {
	keep := make([]bool, len(lines))
	for i, line := range lines {
		if line.Kind == LineSame {
			continue
		}
		for near := max(0, i-diffContext); near <= min(len(lines)-1, i+diffContext); near++ {
			keep[near] = true
		}
	}

	out := []Line{}
	for i := 0; i < len(lines); i++ {
		if keep[i] {
			out = append(out, lines[i])
			continue
		}
		start := i
		for i < len(lines) && !keep[i] {
			i++
		}
		out = append(out, Line{Kind: LineSkipped, Skipped: i - start})
		i--
	}
	return out
}
