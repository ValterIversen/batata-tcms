package domain

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

// ReportPeriod é o intervalo do relatório do projeto, em meses inteiros. Começar
// sempre no dia primeiro evita um mês cortado no gráfico, que pareceria uma
// queda.
type ReportPeriod string

const (
	PeriodThisMonth   ReportPeriod = "1m"
	PeriodThreeMonths ReportPeriod = "3m"
	PeriodSixMonths   ReportPeriod = "6m"
	PeriodYear        ReportPeriod = "12m"
	PeriodAll         ReportPeriod = "all"
)

// ReportPeriods lista os períodos na ordem da interface.
var ReportPeriods = []ReportPeriod{PeriodThisMonth, PeriodThreeMonths, PeriodSixMonths, PeriodYear, PeriodAll}

// ParseReportPeriod aceita o valor da URL e cai em 12 meses quando ele falta ou
// não existe.
func ParseReportPeriod(value string) ReportPeriod {
	if period := ReportPeriod(value); slices.Contains(ReportPeriods, period) {
		return period
	}
	return PeriodYear
}

// Since é o primeiro instante do período, no fuso de now. Para todo o período,
// devolve a data zero.
func (p ReportPeriod) Since(now time.Time) time.Time {
	months := map[ReportPeriod]int{
		PeriodThisMonth: 1, PeriodThreeMonths: 3, PeriodSixMonths: 6, PeriodYear: 12,
	}[p]
	if months == 0 {
		return time.Time{}
	}
	return MonthStart(now).AddDate(0, 1-months, 0)
}

// ReportFilter é o recorte do relatório. Versão e tag vazias não filtram.
type ReportFilter struct {
	Period  ReportPeriod
	Version string
	Tag     string
}

// ProjectReport reúne os números do projeto mostrados no relatório.
type ProjectReport struct {
	Project Project
	Filter  ReportFilter

	// Opções dos filtros.
	Versions []string
	Tags     []string

	// Casos de teste. Coberto é o caso executado ao menos uma vez no período.
	TotalCases   int
	ReadyCases   int
	DraftCases   int
	CoveredCases int

	// Execuções do período, da mais antiga para a mais recente, e a soma dos
	// resultados de todas elas.
	Executions     []ExecutionPoint
	OpenExecutions int
	Results        Progress

	// Bugs resume os bugs registrados no período. Os demais campos olham para o
	// que aconteceu no período com qualquer bug, mesmo registrado antes.
	Bugs         BugSummary
	OpenBugs     int // em aberto agora, seja qual for o período
	FixedBugs    int
	ReopenedBugs int
	FixTime      time.Duration // mediana; zero quando nada foi corrigido

	BugsPerMonth []MonthPoint
	ByModule     []ModuleRow
	ByVersion    []VersionRow
	ByAssignee   []AssigneeRow
}

// Coverage é a fatia de casos de teste executada ao menos uma vez no período.
func (r ProjectReport) Coverage() int { return Percent(r.CoveredCases, r.TotalCases) }

// historyLimit é quantas execuções cabem no gráfico de evolução sem deixar o
// eixo ilegível.
const historyLimit = 20

// History são as execuções mais recentes, para o gráfico e a tabela.
func (r ProjectReport) History() []ExecutionPoint {
	return r.Executions[max(0, len(r.Executions)-historyLimit):]
}

// ExecutionPoint é um ponto da evolução da taxa de aprovação.
type ExecutionPoint struct {
	ExecutionID int64
	RunID       int64
	RunName     string
	Number      int64
	Build       string
	Open        bool
	Date        time.Time
	Progress    Progress
}

// PassRate é a taxa de aprovação da execução, de 0 a 100.
func (p ExecutionPoint) PassRate() int { return p.Progress.PassRate() }

// MonthPoint é o movimento de bugs em um mês.
type MonthPoint struct {
	// Start é o dia primeiro do mês.
	Start   time.Time
	Created int
	Fixed   int
}

// ModuleRow são os números de uma tag. Tag vazia reúne o que não tem tag.
type ModuleRow struct {
	Tag     string
	Cases   int
	Covered int
	Results Progress
	Bugs    int // registrados no período
	Severe  int // dos registrados, os de gravidade alta ou crítica
	Open    int // em aberto agora
}

// VersionRow são os números de uma versão. Versão vazia reúne o que não tem.
type VersionRow struct {
	Version    string
	Executions int
	Results    Progress
	Found      int
	Fixed      int
}

// AssigneeRow é a carga de correção de um responsável. UserID zero reúne os
// bugs sem responsável.
type AssigneeRow struct {
	UserID   int64
	Name     string
	Open     int
	Fixed    int
	Reopened int
	FixTime  time.Duration
}

// CaseRecord é um caso com os resultados que recebeu no período.
type CaseRecord struct {
	ID       int64
	Status   CaseStatus
	Archived bool
	Tags     []string
	Results  Progress
}

// BugRecord é um bug com o seu histórico, do evento mais antigo para o mais
// recente.
type BugRecord struct {
	Bug
	Events []BugEvent
}

// FixedAt é quando o bug foi corrigido pela última vez. Passar de resolvido
// para fechado é o reteste, não outra correção. Devolve a data zero se o bug
// não está corrigido hoje.
func (b BugRecord) FixedAt() time.Time {
	var at time.Time
	if !b.Status.Fixed() {
		return at
	}
	for _, event := range b.Events {
		if event.To.Fixed() && !event.From.Fixed() {
			at = event.CreatedAt
		}
	}
	return at
}

// ReopenedSince diz se o bug voltou a precisar de correção desde uma data.
func (b BugRecord) ReopenedSince(since time.Time) bool {
	return slices.ContainsFunc(b.Events, func(event BugEvent) bool {
		return event.Reopened() && !event.CreatedAt.Before(since)
	})
}

// ReportData é a matéria-prima do relatório. Casos e execuções já chegam com os
// resultados do recorte; os bugs chegam todos, porque um bug antigo pode ter
// sido corrigido no período.
type ReportData struct {
	Cases      []CaseRecord
	Executions []ExecutionPoint
	Bugs       []BugRecord
	Versions   []string // da mais recente para a mais antiga
}

// BuildReport calcula o relatório do projeto. Os meses seguem o fuso de now.
func BuildReport(data ReportData, filter ReportFilter, now time.Time) ProjectReport {
	b := reportBuilder{
		ProjectReport: ProjectReport{
			Filter:     filter,
			Versions:   data.Versions,
			Executions: data.Executions,
			Bugs:       BugSummary{BySeverity: map[Severity]int{}, ByStatus: map[BugStatus]int{}},
		},
		now:       now,
		since:     filter.Period.Since(now),
		modules:   rowSet[string, ModuleRow]{},
		versions:  rowSet[string, VersionRow]{},
		assignees: rowSet[int64, AssigneeRow]{},
		months:    rowSet[time.Time, MonthPoint]{},
		fixTimes:  map[int64][]time.Duration{},
	}

	for _, testCase := range data.Cases {
		b.addCase(testCase)
	}
	for _, execution := range data.Executions {
		b.addExecution(execution)
	}
	for _, bug := range data.Bugs {
		b.addBug(bug)
	}
	b.finish()

	return b.ProjectReport
}

// reportBuilder acumula os números enquanto percorre os dados.
type reportBuilder struct {
	ProjectReport

	now      time.Time
	since    time.Time
	firstBug time.Time

	modules   rowSet[string, ModuleRow]
	versions  rowSet[string, VersionRow]
	assignees rowSet[int64, AssigneeRow]
	months    rowSet[time.Time, MonthPoint]
	fixTimes  map[int64][]time.Duration // por responsável
}

func (b *reportBuilder) addCase(testCase CaseRecord) {
	covered := testCase.Results.Executed() > 0
	// Caso arquivado saiu do conjunto, mas o resultado que teve no período
	// continua valendo.
	if !hasTag(testCase.Tags, b.Filter.Tag) || (testCase.Archived && !covered) {
		return
	}

	for _, tag := range b.moduleTags(testCase.Tags) {
		row := b.modules.get(tag)
		row.Results = row.Results.Add(testCase.Results)
		if !testCase.Archived {
			row.Cases++
			if covered {
				row.Covered++
			}
		}
	}

	if testCase.Archived {
		return
	}
	b.TotalCases++
	if covered {
		b.CoveredCases++
	}
	switch testCase.Status {
	case StatusReady:
		b.ReadyCases++
	case StatusDraft:
		b.DraftCases++
	}
}

func (b *reportBuilder) addExecution(execution ExecutionPoint) {
	b.Results = b.Results.Add(execution.Progress)
	if execution.Open {
		b.OpenExecutions++
	}

	row := b.versions.get(execution.Build)
	row.Executions++
	row.Results = row.Results.Add(execution.Progress)
}

func (b *reportBuilder) addBug(bug BugRecord) {
	if !hasTag(bug.Tags, b.Filter.Tag) {
		return
	}

	fixedAt := bug.FixedAt()
	fixed := !fixedAt.IsZero() && !fixedAt.Before(b.since)

	// "Corrigido na versão" olha para onde a correção saiu, não para onde o bug
	// apareceu, então vem antes do filtro de versão.
	version := b.Filter.Version
	if fixed && (version == "" || bug.FixedVersion == version) {
		b.versions.get(bug.FixedVersion).Fixed++
	}
	if version != "" && bug.FoundVersion != version {
		return
	}

	if b.firstBug.IsZero() || bug.CreatedAt.Before(b.firstBug) {
		b.firstBug = bug.CreatedAt
	}

	created := !bug.CreatedAt.Before(b.since)
	pending := bug.Status.Pending()
	reopened := bug.ReopenedSince(b.since)

	if created {
		b.Bugs.add(bug.Bug)
		b.month(bug.CreatedAt).Created++
		b.versions.get(bug.FoundVersion).Found++
	}
	if fixed {
		b.FixedBugs++
		b.month(fixedAt).Fixed++
	}
	if pending {
		b.OpenBugs++
	}
	if reopened {
		b.ReopenedBugs++
	}

	if created || pending {
		for _, tag := range b.moduleTags(bug.Tags) {
			row := b.modules.get(tag)
			row.Bugs += count(created)
			row.Severe += count(created && bug.Severity.Severe())
			row.Open += count(pending)
		}
	}

	if pending || fixed || reopened {
		var assigneeID int64
		if bug.AssigneeID != nil {
			assigneeID = *bug.AssigneeID
		}
		row := b.assignees.get(assigneeID)
		row.UserID, row.Name = assigneeID, bug.AssigneeName
		row.Open += count(pending)
		row.Fixed += count(fixed)
		row.Reopened += count(reopened)

		// Bug registrado já corrigido não tem tempo de correção a medir.
		if fixed && fixedAt.After(bug.CreatedAt) {
			b.fixTimes[assigneeID] = append(b.fixTimes[assigneeID], fixedAt.Sub(bug.CreatedAt))
		}
	}
}

// finish calcula o que depende de todos os dados e põe as linhas em ordem.
func (b *reportBuilder) finish() {
	b.FixTime = median(slices.Concat(slices.Collect(maps.Values(b.fixTimes))...))
	b.BugsPerMonth = b.fillMonths()

	for tag, row := range b.modules {
		row.Tag = tag
		b.ByModule = append(b.ByModule, *row)
	}
	// Os módulos com mais bugs primeiro: é onde olhar. Sem tag fica no fim.
	slices.SortFunc(b.ByModule, func(x, y ModuleRow) int {
		return cmp.Or(
			cmp.Compare(count(x.Tag == ""), count(y.Tag == "")),
			cmp.Compare(y.Bugs, x.Bugs),
			cmp.Compare(x.Tag, y.Tag),
		)
	})

	for _, version := range append(slices.Clone(b.Versions), "") {
		if row := b.versions[version]; row != nil {
			row.Version = version
			b.ByVersion = append(b.ByVersion, *row)
		}
	}

	for id, row := range b.assignees {
		row.FixTime = median(b.fixTimes[id])
		b.ByAssignee = append(b.ByAssignee, *row)
	}
	// Ordem alfabética de propósito: a tabela serve para equilibrar a carga,
	// não para classificar pessoas.
	slices.SortFunc(b.ByAssignee, func(x, y AssigneeRow) int {
		return cmp.Or(
			cmp.Compare(count(x.UserID == 0), count(y.UserID == 0)),
			cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)),
			cmp.Compare(x.UserID, y.UserID),
		)
	})
}

// moduleTags diz em quais linhas da tabela de módulos algo entra. Com filtro de
// tag, só naquela: as outras mostrariam números pela metade.
func (b *reportBuilder) moduleTags(tags []string) []string {
	if b.Filter.Tag != "" {
		return []string{b.Filter.Tag}
	}
	if modules := ModuleTags(tags); len(modules) > 0 {
		return modules
	}
	return []string{""}
}

func (b *reportBuilder) month(t time.Time) *MonthPoint {
	return b.months.get(MonthStart(t.In(b.now.Location())))
}

// fillMonths completa os meses sem registros com zero, para o gráfico não
// mentir sobre o intervalo. Começa no primeiro bug quando ele é mais novo que o
// período: antes disso não havia o que contar.
func (b *reportBuilder) fillMonths() []MonthPoint {
	if len(b.months) == 0 {
		return nil
	}
	start := MonthStart(b.firstBug.In(b.now.Location()))
	if start.Before(b.since) {
		start = b.since
	}

	points := []MonthPoint{}
	for at := start; !at.After(b.now); at = at.AddDate(0, 1, 0) {
		point := b.months.get(at)
		point.Start = at
		points = append(points, *point)
	}
	return points
}

// MonthStart devolve o dia primeiro do mês de uma data, no fuso dela.
func MonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

// rowSet acumula as linhas de uma tabela, criando cada uma no primeiro uso.
type rowSet[K comparable, R any] map[K]*R

func (s rowSet[K, R]) get(key K) *R {
	if s[key] == nil {
		s[key] = new(R)
	}
	return s[key]
}

func hasTag(tags []string, tag string) bool { return tag == "" || slices.Contains(tags, tag) }

func count(yes bool) int {
	if yes {
		return 1
	}
	return 0
}

// median é o valor do meio. Ao contrário da média, um bug esquecido por meses
// não distorce o resultado.
func median(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// ExecutionReport é o relatório de uma execução: o resumo e as falhas com os
// bugs ligados a elas.
type ExecutionReport struct {
	Project   Project
	Run       Run
	Execution Execution
	Results   []Result
	Failures  []FailureWithBugs
	Bugs      []Bug
}

// FailureWithBugs é um caso que não passou, junto dos bugs registrados para ele
// naquela execução.
type FailureWithBugs struct {
	Result Result
	Bugs   []Bug
}

// Failures separa os resultados que não passaram, que é o que interessa em uma
// análise de execução.
func Failures(results []Result) []Result {
	failures := make([]Result, 0, len(results))
	for _, result := range results {
		if result.Status == ResultFailed || result.Status == ResultBlocked {
			failures = append(failures, result)
		}
	}
	return failures
}
