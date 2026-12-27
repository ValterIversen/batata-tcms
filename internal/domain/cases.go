package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// CaseStatus é o estado de uma versão do caso de teste.
type CaseStatus string

const (
	// StatusDraft é a única situação em que o conteúdo pode ser editado.
	StatusDraft CaseStatus = "draft"
	// StatusReady congela a versão: ela passa a valer para planos e runs.
	StatusReady CaseStatus = "ready"
	// StatusObsolete aposenta a versão, que deixa de entrar em runs novas.
	StatusObsolete CaseStatus = "obsolete"
)

func ValidCaseStatus(s string) bool {
	switch CaseStatus(s) {
	case StatusDraft, StatusReady, StatusObsolete:
		return true
	}
	return false
}

// Editable diz se a versão ainda aceita alterações.
func (s CaseStatus) Editable() bool { return s == StatusDraft }

// Priority é a prioridade do caso de teste.
type Priority string

const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

// Priorities lista as prioridades na ordem em que aparecem na interface.
var Priorities = []Priority{PriorityLow, PriorityMedium, PriorityHigh, PriorityCritical}

func ValidPriority(s string) bool {
	for _, p := range Priorities {
		if string(p) == s {
			return true
		}
	}
	return false
}

// Suite é uma pasta da árvore de casos de teste.
type Suite struct {
	ID        int64
	ProjectID int64
	ParentID  *int64
	Name      string
	Position  int64
	Archived  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SuiteNode é a suíte já montada em árvore, com a contagem de casos.
type SuiteNode struct {
	Suite     Suite
	Children  []*SuiteNode
	CaseCount int
	Depth     int
}

// CaseType é o cadastro configurável de tipos (End-to-end, Carga, Smoke...).
type CaseType struct {
	ID     int64
	Name   string
	Active bool
}

// TestCase guarda a identidade do caso; o conteúdo vive nas versões.
type TestCase struct {
	ID         int64
	ProjectID  int64
	SuiteID    int64
	Seq        int64
	Position   int64
	Archived   bool
	ArchivedAt time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Step é um passo do caso: o que fazer e o que deve acontecer.
type Step struct {
	Position int
	Action   string
	Expected string
}

// CaseVersion é o conteúdo do caso em um momento. Uma vez pronta, é imutável.
type CaseVersion struct {
	ID            int64
	CaseID        int64
	Version       int64
	Status        CaseStatus
	Title         string
	Description   string
	Preconditions string
	// TestData são os registros usados nos passos, como um pedido ou um cupom.
	TestData  string
	Priority  Priority
	TypeID    *int64
	TypeName  string
	Automated bool
	CreatedBy *int64
	Via       string
	CreatedAt time.Time
	UpdatedAt time.Time
	// DocsCheckedAt é quando alguém confirmou que a versão continua certa depois
	// de uma mudança no sistema registrada na documentação.
	DocsCheckedAt time.Time
	Steps         []Step
	Tags          []string
	Accounts      []TestAccount
}

// LastReview é a última vez que alguém mexeu na versão ou confirmou que ela
// continua certa. Uma mudança no sistema depois disso pede uma conferida.
func (v CaseVersion) LastReview() time.Time {
	if v.DocsCheckedAt.After(v.UpdatedAt) {
		return v.DocsCheckedAt
	}
	return v.UpdatedAt
}

// TestAccount é um usuário do sistema testado, para quem executa o caso entrar
// com ele. A senha fica legível, então só devem entrar contas de teste.
type TestAccount struct {
	ID          int64
	ProjectID   int64
	Name        string
	Login       string
	Password    string
	Environment string
	Notes       string
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// CaseCount é quantos casos usam a conta.
	CaseCount int
}

// CaseSummary junta o caso e a sua versão mais recente, que é o que as listas
// mostram.
type CaseSummary struct {
	Case    TestCase
	Version CaseVersion
}

// CaseFilter são os filtros da listagem de casos.
type CaseFilter struct {
	SuiteID         int64
	Status          CaseStatus
	Priority        Priority
	TypeID          int64
	Tag             string
	Query           string
	IncludeArchived bool

	// IncludeSubSuites estende o filtro de suíte às pastas de dentro dela.
	IncludeSubSuites bool
	// OnlyReady usa a última versão pronta de cada caso, em vez da mais recente,
	// e deixa de fora quem não tem nenhuma. É o recorte de planos e runs.
	OnlyReady bool
	// ExcludeRunID e ExcludePlanID deixam de fora o que já está neles.
	ExcludeRunID  int64
	ExcludePlanID int64

	// Limit igual a zero traz tudo.
	Limit  int
	Offset int
}

// ByVersion diz se o filtro olha para a versão do caso (situação, prioridade,
// tipo, tag ou texto), e não só para onde o caso está.
func (f CaseFilter) ByVersion() bool {
	return f.OnlyReady || f.Status != "" || f.Priority != "" || f.TypeID != 0 || f.Tag != "" ||
		strings.TrimSpace(f.Query) != ""
}

// CaseKey monta o identificador visível do caso, como APP-123.
func CaseKey(projectKey string, seq int64) string {
	return fmt.Sprintf("%s-%d", projectKey, seq)
}

// NormalizeTags limpa, deixa em minúsculas e remove repetições, preservando a
// ordem em que foram digitadas. A tag de uma regra traz junto a do módulo, para o
// caso aparecer também em quem filtra só pelo módulo.
func NormalizeTags(raw string) []string {
	tags := []string{}
	add := func(tag string) {
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' }) {
		tag := strings.ToLower(strings.TrimSpace(part))
		if module, ruleID, ok := parseRuleTag(tag); ok {
			add(module)
			tag = RuleTag(module, ruleID)
		}
		add(tag)
	}
	return tags
}

// SuitePath separa o caminho escrito de uma suíte, como "Produto / Cupom", nos
// nomes de cada nível.
func SuitePath(raw string) []string {
	path := []string{}
	for _, part := range strings.Split(raw, "/") {
		if name := strings.TrimSpace(part); name != "" {
			path = append(path, name)
		}
	}
	return path
}

// SuitePaths monta o caminho escrito de cada suíte, pelo id.
func SuitePaths(suites []Suite) map[int64]string { return treePaths(suiteBranches(suites)) }

// CleanSteps descarta passos totalmente vazios e renumera os que sobraram.
func CleanSteps(steps []Step) []Step {
	cleaned := make([]Step, 0, len(steps))

	for _, step := range steps {
		action := strings.TrimSpace(step.Action)
		expected := strings.TrimSpace(step.Expected)
		if action == "" && expected == "" {
			continue
		}
		cleaned = append(cleaned, Step{
			Position: len(cleaned),
			Action:   action,
			Expected: expected,
		})
	}

	return cleaned
}

// ActiveSuites devolve as suítes não arquivadas da árvore numa lista só, na
// ordem em que aparecem, para preencher campos de seleção.
func ActiveSuites(nodes []*SuiteNode) []*SuiteNode {
	flat := []*SuiteNode{}
	for _, node := range nodes {
		if node.Suite.Archived {
			continue
		}
		flat = append(flat, node)
		flat = append(flat, ActiveSuites(node.Children)...)
	}
	return flat
}

// SuiteAncestors devolve a suíte e as que estão acima dela na árvore: o
// caminho que precisa ficar aberto para ela aparecer.
func SuiteAncestors(nodes []*SuiteNode, id int64) map[int64]bool {
	path := map[int64]bool{}
	var walk func(nodes []*SuiteNode) bool
	walk = func(nodes []*SuiteNode) bool {
		for _, node := range nodes {
			if node.Suite.ID == id || walk(node.Children) {
				path[node.Suite.ID] = true
				return true
			}
		}
		return false
	}
	if id != 0 {
		walk(nodes)
	}
	return path
}

// BuildSuiteTree monta a árvore a partir da lista plana vinda do banco.
func BuildSuiteTree(suites []Suite, caseCounts map[int64]int) []*SuiteNode {
	nodes := make(map[int64]*SuiteNode, len(suites))
	for _, s := range suites {
		nodes[s.ID] = &SuiteNode{Suite: s, CaseCount: caseCounts[s.ID]}
	}

	roots := []*SuiteNode{}
	for _, s := range suites {
		node := nodes[s.ID]
		if s.ParentID == nil {
			roots = append(roots, node)
			continue
		}
		if parent, ok := nodes[*s.ParentID]; ok {
			parent.Children = append(parent.Children, node)
		} else {
			// Pai ausente (dado inconsistente): trata como raiz para não sumir
			// com a suíte da tela.
			roots = append(roots, node)
		}
	}

	var setDepth func(nodes []*SuiteNode, depth int)
	setDepth = func(nodes []*SuiteNode, depth int) {
		for _, node := range nodes {
			node.Depth = depth
			setDepth(node.Children, depth+1)
		}
	}
	setDepth(roots, 0)

	return roots
}

// SuiteDescendants devolve os IDs da suíte e de tudo abaixo dela, usado para
// impedir que uma pasta seja movida para dentro de si mesma.
func SuiteDescendants(suites []Suite, rootID int64) map[int64]bool {
	return treeDescendants(suiteBranches(suites), rootID)
}

func suiteBranches(suites []Suite) []branch {
	branches := make([]branch, 0, len(suites))
	for _, suite := range suites {
		branches = append(branches, branch{id: suite.ID, parent: suite.ParentID, name: suite.Name})
	}
	return branches
}
