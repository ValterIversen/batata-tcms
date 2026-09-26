package domain

import "time"

// ProjectReport reúne os números do projeto mostrados no relatório.
type ProjectReport struct {
	Project Project

	// Casos de teste
	TotalCases    int
	ReadyCases    int
	DraftCases    int
	CoveredCases  int // casos já executados ao menos uma vez
	AutomatedCase int

	// Execuções
	TotalRuns       int
	TotalExecutions int
	OpenExecutions  int

	// Série histórica, da execução mais antiga para a mais recente.
	History []ExecutionPoint

	// Bugs
	Bugs BugSummary
	// BugsPerWeek é a contagem de bugs registrados por semana, da semana mais
	// antiga para a mais recente.
	BugsPerWeek []WeekPoint
}

// Coverage é a fatia de casos de teste já executada ao menos uma vez.
func (r ProjectReport) Coverage() int { return Percent(r.CoveredCases, r.TotalCases) }

// ExecutionPoint é um ponto da evolução da taxa de aprovação.
type ExecutionPoint struct {
	ExecutionID int64
	RunID       int64
	RunName     string
	Number      int64
	Date        time.Time
	Progress    Progress
}

// PassRate é a taxa de aprovação da execução, de 0 a 100.
func (p ExecutionPoint) PassRate() int { return p.Progress.PassRate() }

// WeekPoint é a contagem de algo em uma semana.
type WeekPoint struct {
	// Start é a segunda-feira da semana.
	Start time.Time
	Count int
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

// WeekStart devolve a segunda-feira da semana de uma data, em UTC.
func WeekStart(t time.Time) time.Time {
	t = t.UTC()
	weekday := int(t.Weekday())
	// Em Go, domingo é 0; aqui a semana começa na segunda.
	if weekday == 0 {
		weekday = 7
	}
	day := t.AddDate(0, 0, -(weekday - 1))
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

// FillWeeks completa as semanas sem registros com zero, para o gráfico não
// mentir sobre o intervalo.
func FillWeeks(counts map[time.Time]int, weeks int, now time.Time) []WeekPoint {
	if weeks <= 0 {
		return nil
	}

	start := WeekStart(now).AddDate(0, 0, -7*(weeks-1))
	points := make([]WeekPoint, 0, weeks)

	for i := 0; i < weeks; i++ {
		week := start.AddDate(0, 0, 7*i)
		points = append(points, WeekPoint{Start: week, Count: counts[week]})
	}

	return points
}

// MaxCount é o maior valor de uma série, usado para escalar o gráfico.
func MaxCount(points []WeekPoint) int {
	max := 0
	for _, point := range points {
		if point.Count > max {
			max = point.Count
		}
	}
	return max
}
