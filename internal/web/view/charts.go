package view

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// Slice é uma fatia da barra empilhada de resultados.
type Slice struct {
	Key   string
	Color string
	Count int
}

// Bar é uma barra do gráfico horizontal.
type Bar struct {
	Label string
	Count int
	Max   int
	Color string
}

// progressSlices lista as fatias na ordem fixa dos status, sempre a mesma, de
// modo que a posição também carregue significado.
func progressSlices(progress domain.Progress) []Slice {
	return []Slice{
		{Key: "passed", Color: "var(--chart-passed)", Count: progress.Passed},
		{Key: "failed", Color: "var(--chart-failed)", Count: progress.Failed},
		{Key: "blocked", Color: "var(--chart-blocked)", Count: progress.Blocked},
		{Key: "skipped", Color: "var(--chart-skipped)", Count: progress.Skipped},
		{Key: "not_run", Color: "var(--chart-notrun)", Count: progress.NotRun},
	}
}

func sliceStyle(slice Slice, total int) templ.SafeCSS {
	return templ.SafeCSS(fmt.Sprintf(
		"width:%d%%;background-color:%s;",
		domain.Percent(slice.Count, total), slice.Color,
	))
}

func swatchStyle(color string) templ.SafeCSS {
	return templ.SafeCSS("background-color:" + color + ";")
}

func statusTooltip(p Page, slice Slice) string {
	return p.T.T("result."+slice.Key) + ": " + strconv.Itoa(slice.Count)
}

// severityBars monta as barras de bugs por gravidade, da mais grave para a
// menos grave, usando um matiz só em quatro passos.
func severityBars(p Page, summary domain.BugSummary) []Bar {
	max := 0
	for _, count := range summary.BySeverity {
		if count > max {
			max = count
		}
	}

	colors := map[domain.Severity]string{
		domain.SeverityCritical: "var(--chart-sev-critical)",
		domain.SeverityHigh:     "var(--chart-sev-high)",
		domain.SeverityMedium:   "var(--chart-sev-medium)",
		domain.SeverityLow:      "var(--chart-sev-low)",
	}

	bars := make([]Bar, 0, 4)
	for _, severity := range reverseSeverities() {
		bars = append(bars, Bar{
			Label: p.T.T("severity." + string(severity)),
			Count: summary.BySeverity[severity],
			Max:   max,
			Color: colors[severity],
		})
	}
	return bars
}

// bugStatusBars monta as barras por situação, reaproveitando as cores de estado.
func bugStatusBars(p Page, summary domain.BugSummary) []Bar {
	max := 0
	for _, count := range summary.ByStatus {
		if count > max {
			max = count
		}
	}

	colors := map[domain.BugStatus]string{
		domain.BugOpen:       "var(--chart-failed)",
		domain.BugInProgress: "var(--chart-blocked)",
		domain.BugResolved:   "var(--chart-passed)",
		domain.BugClosed:     "var(--chart-skipped)",
		domain.BugNotABug:    "var(--chart-notrun)",
	}

	bars := make([]Bar, 0, len(domain.BugStatuses))
	for _, status := range domain.BugStatuses {
		bars = append(bars, Bar{
			Label: p.T.T("bugstatus." + string(status)),
			Count: summary.ByStatus[status],
			Max:   max,
			Color: colors[status],
		})
	}
	return bars
}

func barChartStyle(bar Bar) templ.SafeCSS {
	width := domain.Percent(bar.Count, bar.Max)
	// Uma barra com valor maior que zero sempre aparece, mesmo que mínima.
	if bar.Count > 0 && width < 2 {
		width = 2
	}
	return templ.SafeCSS(fmt.Sprintf("width:%d%%;background-color:%s;", width, bar.Color))
}

func columnStyle(count, max int) templ.SafeCSS {
	height := domain.Percent(count, max)
	if count > 0 && height < 4 {
		height = 4
	}
	color := "var(--chart-notrun)"
	if count > 0 {
		color = "var(--chart-failed)"
	}
	return templ.SafeCSS(fmt.Sprintf("height:%d%%;background-color:%s;", height, color))
}

// Geometria do gráfico de linha: 640x200 com margem para o marcador não ser
// cortado nas pontas.
const (
	chartWidth  = 640.0
	chartHeight = 200.0
	chartPad    = 10.0
	// chartAxis é a faixa reservada aos rótulos 0%, 50% e 100%.
	chartAxis = 40.0
)

func chartX(index, total int) string {
	usable := chartWidth - chartAxis - chartPad
	if total <= 1 {
		return fmt.Sprintf("%.1f", chartAxis+usable/2)
	}
	return fmt.Sprintf("%.1f", chartAxis+usable*float64(index)/float64(total-1))
}

// chartY mapeia 0–100% para a altura do gráfico, com 100% no topo.
func chartY(percent int) string {
	usable := chartHeight - 2*chartPad
	return fmt.Sprintf("%.1f", chartPad+usable*(1-float64(percent)/100))
}

func passRatePolyline(points []domain.ExecutionPoint) string {
	parts := make([]string, 0, len(points))
	for i, point := range points {
		parts = append(parts, chartX(i, len(points))+","+chartY(point.PassRate()))
	}
	return strings.Join(parts, " ")
}

func pointTooltip(p Page, point domain.ExecutionPoint) string {
	return fmt.Sprintf("%s · %s: %d%% (%d/%d)",
		point.RunName,
		p.T.T("runs.execution_number", point.Number),
		point.PassRate(),
		point.Progress.Passed,
		point.Progress.Executed(),
	)
}

func weekTooltip(p Page, point domain.WeekPoint) string {
	return shortDate(point.Start) + ": " + strconv.Itoa(point.Count)
}

func shortExecutionLabel(point domain.ExecutionPoint) string {
	return point.RunName + " #" + strconv.FormatInt(point.Number, 10)
}

func shortDate(t time.Time) string { return t.Format("02/01") }

func longDate(t time.Time) string { return t.Format("02/01/2006") }

func percentLabel(percent int) string { return strconv.Itoa(percent) + "%" }

func reportsURL(projectID int64, suffix ...string) string {
	url := projectURL(projectID, "reports")
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

// reverseHistory mostra as execuções mais recentes primeiro na tabela, ao
// contrário do gráfico, que precisa da ordem cronológica.
func reverseHistory(points []domain.ExecutionPoint) []domain.ExecutionPoint {
	reversed := make([]domain.ExecutionPoint, len(points))
	for i, point := range points {
		reversed[len(points)-1-i] = point
	}
	return reversed
}

// Dicas dos cartões de número: explicam o valor sem precisar de outro gráfico.
func casesHint(p Page, report domain.ProjectReport) string {
	return fmt.Sprintf("%d %s · %d %s",
		report.ReadyCases, p.T.T("reports.ready"),
		report.DraftCases, p.T.T("reports.drafts"),
	)
}

func executionsHint(p Page, report domain.ProjectReport) string {
	return fmt.Sprintf("%s · %d %s",
		countRuns(p, report.TotalRuns),
		report.OpenExecutions, p.T.T("reports.open_executions"),
	)
}

func countRuns(p Page, n int) string {
	if n == 1 {
		return p.T.T("count.runs_one", n)
	}
	return p.T.T("count.runs_many", n)
}

func countBugs(p Page, n int) string {
	if n == 1 {
		return p.T.T("count.bugs_one", n)
	}
	return p.T.T("count.bugs_many", n)
}

func bugsHint(p Page, report domain.ProjectReport) string {
	return countBugs(p, report.Bugs.Total)
}

func passRateHint(p Page, progress domain.Progress) string {
	return fmt.Sprintf("%d/%d %s", progress.Passed, progress.Executed(), p.T.T("result.passed"))
}

func executedHint(p Page, progress domain.Progress) string {
	return fmt.Sprintf("%d %s · %d %s",
		progress.Executed(), p.T.T("reports.executed"),
		progress.NotRun, p.T.T("result.not_run"),
	)
}

func pendingBugsHint(p Page, bugs []domain.Bug) string {
	pending := 0
	for _, bug := range bugs {
		if bug.Status.Pending() {
			pending++
		}
	}
	return fmt.Sprintf("%d %s", pending, p.T.T("report.pending"))
}

// methodBadgeClass colore o método HTTP na documentação.
func methodBadgeClass(method string) string {
	switch method {
	case "GET":
		return "bg-brand/15 text-brand"
	case "POST":
		return "bg-accent/15 text-accent"
	default:
		return "bg-surface-3 text-muted"
	}
}

// quickstartSnippet mostra a chamada mais comum: enviar resultados de uma
// rodada do pipeline.
func quickstartSnippet(baseURL string) string {
	return `curl -X POST ` + baseURL + `/projects/APP/results \
  -H "Authorization: Bearer $BATATA_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "run": "CI main",
    "plan": "Regressivo",
    "build": "1.2.3",
    "close": true,
    "results": [
      { "case": "APP-1", "status": "passed" },
      { "case": "APP-2", "status": "failed", "comment": "Erro 500 ao salvar" }
    ]
  }'`
}

// countCases escreve "1 caso" ou "3 casos", em vez de "caso(s)".
func countCases(p Page, n int) string {
	if n == 1 {
		return p.T.T("count.cases_one", n)
	}
	return p.T.T("count.cases_many", n)
}
