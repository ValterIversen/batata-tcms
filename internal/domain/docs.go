package domain

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// DocReviewAfter é quanto tempo uma página fica sem ninguém conferir antes de
	// pedir revisão: documentação velha engana mais do que ajuda.
	DocReviewAfter = 180 * 24 * time.Hour

	// MaxDocBody é o tamanho máximo do texto de uma página, em caracteres.
	MaxDocBody = 200_000
)

// DocPage é uma página da documentação do projeto. As páginas ficam umas dentro
// das outras, como pastas, e o texto é Markdown.
type DocPage struct {
	ID        int64
	ProjectID int64
	ParentID  *int64
	Title     string
	Body      string
	// HasText diz se há texto publicado, mesmo quando ele não veio na consulta.
	HasText  bool
	Tags     []string
	Position int64

	// Version é a versão publicada. Zero é uma página que ainda não teve o texto
	// aprovado, criada a partir de uma proposta.
	Version int64
	// Pending diz se há uma proposta esperando aprovação.
	Pending bool

	// AuthorName e Via são de quem escreveu a versão publicada.
	AuthorName string
	Via        string

	// ReviewedAt é a última vez que alguém confirmou que o texto está certo.
	ReviewedAt time.Time
	ReviewedBy string

	// LastChange é a última versão que registrou uma mudança no sistema. Number
	// zero é uma página sem mudança registrada.
	LastChange DocChangeMark

	Archived  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Published diz se a página já tem um texto aprovado.
func (p DocPage) Published() bool { return p.Version > 0 }

// Stale diz se faz tempo demais que ninguém confere o texto. Uma página vazia,
// que só organiza as de dentro, não tem o que conferir.
func (p DocPage) Stale(now time.Time) bool {
	return p.Published() && p.HasText && now.Sub(p.ReviewedAt) > DocReviewAfter
}

// DocVersion é o texto de uma página em um momento, ou uma proposta à espera de
// aprovação.
type DocVersion struct {
	ID     int64
	PageID int64
	// Number é zero na proposta.
	Number int64
	// Base é a versão de que a proposta partiu.
	Base  int64
	Title string
	Body  string
	Tags  []string
	Note  string
	// Behavior marca a versão que registra uma mudança no sistema testado, e não
	// só no texto. SystemVersion é a versão do sistema em que ela passou a valer.
	Behavior      bool
	SystemVersion string
	AuthorID      *int64
	AuthorName    string
	Via           string
	ApprovedBy    string
	CreatedAt     time.Time
}

// MaxSystemVersion é o tamanho máximo da versão do sistema, em caracteres.
const MaxSystemVersion = 60

// DocChangeMark é onde uma mudança no sistema ficou registrada: a versão da
// página, a versão do sistema e quando.
type DocChangeMark struct {
	Number        int64
	SystemVersion string
	At            time.Time
}

// After diz se a mudança é mais nova que o momento dado, como a última edição de
// um caso de teste: o caso pode ter ficado para trás.
func (m DocChangeMark) After(at time.Time) bool {
	return m.Number > 0 && !at.IsZero() && m.At.After(at)
}

// DocChange é uma mudança no sistema na linha do tempo do projeto: a versão da
// página que a registrou e as regras de negócio que ela alterou.
type DocChange struct {
	Version DocVersion
	Rules   []DocRuleChange
}

// DocChangeFilter são os filtros da linha do tempo.
type DocChangeFilter struct {
	Tag           string
	SystemVersion string
	// From e To limitam o período, os dois inclusive. Zero é sem limite.
	From, To time.Time
}

// Matches diz se a mudança passa nos filtros.
func (f DocChangeFilter) Matches(version DocVersion) bool {
	if f.Tag != "" && !slices.Contains(version.Tags, f.Tag) {
		return false
	}
	if f.SystemVersion != "" && version.SystemVersion != f.SystemVersion {
		return false
	}
	if !f.From.IsZero() && version.CreatedAt.Before(f.From) {
		return false
	}
	return f.To.IsZero() || !version.CreatedAt.After(f.To)
}

// DocRule é uma regra de negócio do texto, como "RN-03 O cupom vencido é
// recusado". ID é a âncora dela na página, e Number, o número para ordenar.
type DocRule struct {
	ID     string
	Code   string
	Number int
	Text   string
}

// DocRuleKind é o que aconteceu com uma regra entre duas versões.
type DocRuleKind string

const (
	RuleAdded   DocRuleKind = "added"
	RuleChanged DocRuleKind = "changed"
	RuleRemoved DocRuleKind = "removed"
)

// DocRuleChange é uma regra que entrou, mudou ou saiu, com o texto de antes e o
// de depois.
type DocRuleChange struct {
	ID     string
	Code   string
	Kind   DocRuleKind
	Before string
	After  string
}

// DocRuleStep é uma volta na história de uma regra: a versão da página em que ela
// mudou e como ficou.
type DocRuleStep struct {
	Version DocVersion
	Change  DocRuleChange
}

// DocFilter são os filtros da listagem de páginas.
type DocFilter struct {
	Archived bool
	// WithBody traz também os textos, que a árvore não usa.
	WithBody bool
}

// DocNode é a página já montada em árvore.
type DocNode struct {
	Page     DocPage
	Children []*DocNode
	Depth    int
}

// BuildDocTree monta a árvore a partir da lista plana vinda do banco.
func BuildDocTree(pages []DocPage) []*DocNode {
	nodes := make(map[int64]*DocNode, len(pages))
	for _, page := range pages {
		nodes[page.ID] = &DocNode{Page: page}
	}

	roots := []*DocNode{}
	for _, page := range pages {
		node := nodes[page.ID]
		if page.ParentID != nil {
			if parent, ok := nodes[*page.ParentID]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		// Sem o pai na lista, aparece na raiz para não sumir da tela.
		roots = append(roots, node)
	}

	var setDepth func(nodes []*DocNode, depth int)
	setDepth = func(nodes []*DocNode, depth int) {
		for _, node := range nodes {
			node.Depth = depth
			setDepth(node.Children, depth+1)
		}
	}
	setDepth(roots, 0)
	return roots
}

// FlattenDocs devolve as páginas na ordem de leitura: cada uma seguida das que
// estão dentro dela.
func FlattenDocs(nodes []*DocNode) []*DocNode {
	flat := []*DocNode{}
	for _, node := range nodes {
		flat = append(flat, node)
		flat = append(flat, FlattenDocs(node.Children)...)
	}
	return flat
}

// DocPaths monta o caminho escrito de cada página, como "Checkout / Cupom".
func DocPaths(pages []DocPage) map[int64]string { return treePaths(docBranches(pages)) }

// DocDescendants devolve a página e tudo que está dentro dela.
func DocDescendants(pages []DocPage, rootID int64) map[int64]bool {
	return treeDescendants(docBranches(pages), rootID)
}

func docBranches(pages []DocPage) []branch {
	branches := make([]branch, 0, len(pages))
	for _, page := range pages {
		branches = append(branches, branch{id: page.ID, parent: page.ParentID, name: page.Title})
	}
	return branches
}

// DocPathKey normaliza um caminho para comparação: "checkout/Cupom" e
// "Checkout / cupom" são a mesma página.
func DocPathKey(path string) string { return Fold(strings.Join(SuitePath(path), " / ")) }

// DocMatch é uma página encontrada na busca, com o trecho em que ela apareceu.
type DocMatch struct {
	Page    DocPage
	Snippet string
}

// SearchDocs procura as páginas que têm todas as palavras, sem ligar para acento
// nem maiúsculas. Quanto mais palavras no título, mais no alto a página aparece.
func SearchDocs(pages []DocPage, query string) []DocMatch {
	words := strings.Fields(Fold(query))
	if len(words) == 0 {
		return nil
	}

	matches, inTitle := []DocMatch{}, map[int64]int{}
	for _, page := range pages {
		title := Fold(page.Title)
		body := Fold(page.Body)
		if !containsAll(title+"\n"+Fold(strings.Join(page.Tags, " "))+"\n"+body, words) {
			continue
		}
		for _, word := range words {
			if strings.Contains(title, word) {
				inTitle[page.ID]++
			}
		}
		matches = append(matches, DocMatch{Page: page, Snippet: snippet(page.Body, words)})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return inTitle[matches[i].Page.ID] > inTitle[matches[j].Page.ID]
	})
	return matches
}

func containsAll(text string, words []string) bool {
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

// snippetLength é o tamanho aproximado do trecho mostrado na busca.
const snippetLength = 160

// markdownLinks e markdownMarks tiram do trecho a formatação mais comum: de um
// link ou imagem fica só o texto.
var (
	markdownLinks = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	markdownMarks = strings.NewReplacer("**", "", "`", "", "#", "", "|", " ", "---", "")
)

// snippet recorta o texto em volta da primeira palavra encontrada, sem partir
// palavras. Fold troca letra por letra, então a posição em caracteres do texto sem
// acento vale para o original.
func snippet(body string, words []string) string {
	body = markdownMarks.Replace(markdownLinks.ReplaceAllString(body, "$1"))
	body = strings.Join(strings.Fields(body), " ")
	folded, runes := Fold(body), []rune(body)
	start := 0
	for _, word := range words {
		if at := strings.Index(folded, word); at >= 0 {
			start = max(0, utf8.RuneCountInString(folded[:at])-snippetLength/4)
			break
		}
	}
	for start > 0 && runes[start-1] != ' ' {
		start--
	}
	end := min(len(runes), start+snippetLength)
	for end < len(runes) && runes[end] != ' ' {
		end++
	}

	text := string(runes[start:end])
	if start > 0 {
		text = "…" + text
	}
	if end < len(runes) {
		text += "…"
	}
	return text
}

// DocTagUsage é o que o projeto tem com uma tag da página: o tamanho da
// cobertura de testes e os defeitos em aberto do módulo.
type DocTagUsage struct {
	Tag      string
	Cases    int
	OpenBugs int
}

var accents = map[rune]rune{
	'á': 'a', 'à': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e',
	'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i', 'ó': 'o', 'ò': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o',
	'ú': 'u', 'ù': 'u', 'û': 'u', 'ü': 'u', 'ç': 'c', 'ñ': 'n',
}

// Fold prepara um texto para comparação: minúsculas e sem acento. Troca letra por
// letra, então as posições em caracteres continuam valendo.
func Fold(value string) string {
	return strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		if plain, ok := accents[r]; ok {
			return plain
		}
		return r
	}, value)
}
