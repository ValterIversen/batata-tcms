package view

import (
	"fmt"
	"net/url"
	"slices"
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

// columnStyle dá a altura da coluna, descontada a linha do valor escrito acima
// dela, para que todas fiquem na mesma escala.
func columnStyle(count, highest int, color string) templ.SafeCSS {
	ratio := 0.0
	if highest > 0 {
		ratio = float64(count) / float64(highest)
	}
	return templ.SafeCSS(fmt.Sprintf("height:calc((100%% - 1.25rem) * %.3f);background-color:%s;", ratio, color))
}

func maxPerMonth(points []domain.MonthPoint) int {
	highest := 0
	for _, point := range points {
		highest = max(highest, point.Created, point.Fixed)
	}
	return highest
}

// monthLabel escreve o mês como "dez/26".
func monthLabel(p Page, month time.Time) string {
	return p.T.T("month."+strconv.Itoa(int(month.Month()))) + month.Format("/06")
}

// Geometria do gráfico de linha: 800x200 com margem para o marcador não ser
// cortado nas pontas.
const (
	chartWidth  = 800.0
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

func shortExecutionLabel(point domain.ExecutionPoint) string {
	return point.RunName + " #" + strconv.FormatInt(point.Number, 10)
}

// As datas são guardadas em UTC e exibidas no fuso do servidor (variável TZ).
func longDate(t time.Time) string { return t.Local().Format("02/01/2006") }

// passRateLabel deixa um traço quando nada foi executado: 0% diria que tudo
// falhou.
func passRateLabel(progress domain.Progress) string {
	if progress.Executed() == 0 {
		return "—"
	}
	return percentLabel(progress.PassRate())
}

// durationLabel arredonda o tempo de correção para horas ou dias.
func durationLabel(p Page, d time.Duration) string {
	hours := int(d.Round(time.Hour).Hours())
	switch {
	case d == 0:
		return "—"
	case hours < 1:
		return p.T.T("reports.under_an_hour")
	case hours < 48:
		return p.T.T("reports.hours", hours)
	default:
		return p.T.T("reports.days", (hours+12)/24)
	}
}

func percentLabel(percent int) string { return strconv.Itoa(percent) + "%" }

func reportsURL(projectID int64, suffix ...string) string {
	return projectURL(projectID, append([]string{"reports"}, suffix...)...)
}

// reportCSVURL leva os filtros da tela para a planilha.
func reportCSVURL(report domain.ProjectReport) string {
	query := url.Values{"period": {string(report.Filter.Period)}}
	if report.Filter.Version != "" {
		query.Set("version", report.Filter.Version)
	}
	if report.Filter.Tag != "" {
		query.Set("tag", report.Filter.Tag)
	}
	return reportsURL(report.Project.ID, "export.csv") + "?" + query.Encode()
}

func bugsFilterURL(projectID int64, filter, value string) string {
	return bugsURL(projectID) + "?" + url.Values{filter: {value}}.Encode()
}

// filterSummary escreve o recorte do relatório por extenso.
func filterSummary(p Page, filter domain.ReportFilter) string {
	parts := []string{p.T.T("reports.period." + string(filter.Period))}
	if filter.Version != "" {
		parts = append(parts, p.T.T("runs.build")+" "+filter.Version)
	}
	if filter.Tag != "" {
		parts = append(parts, p.T.T("reports.module")+" "+filter.Tag)
	}
	return strings.Join(parts, " · ")
}

// Uma tabela só com a linha "sem tag", "sem versão" ou "sem responsável" não
// diz nada: no lugar dela vai a dica de como preencher.
func hasModules(report domain.ProjectReport) bool {
	return slices.ContainsFunc(report.ByModule, func(row domain.ModuleRow) bool { return row.Tag != "" })
}

func hasVersions(report domain.ProjectReport) bool {
	return slices.ContainsFunc(report.ByVersion, func(row domain.VersionRow) bool { return row.Version != "" })
}

func hasAssignees(report domain.ProjectReport) bool {
	return slices.ContainsFunc(report.ByAssignee, func(row domain.AssigneeRow) bool { return row.UserID != 0 })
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
func coverageHint(p Page, report domain.ProjectReport) string {
	hint := p.T.T("reports.coverage_hint", report.CoveredCases, countCases(p, report.TotalCases))
	if report.DraftCases > 0 {
		hint += " · " + p.T.T("reports.drafts", report.DraftCases)
	}
	return hint
}

func executionsHint(p Page, report domain.ProjectReport) string {
	hint := countExecutions(p, len(report.Executions))
	if report.OpenExecutions > 0 {
		hint += " · " + p.T.T("reports.open_executions", report.OpenExecutions)
	}
	return hint
}

func fixTimeHint(p Page, report domain.ProjectReport) string {
	return p.T.T("reports.fix_time_hint", report.FixedBugs, report.ReopenedBugs)
}

func countExecutions(p Page, n int) string { return plural(p, "count.executions", n) }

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
		return "bg-brand/15 text-brand-text"
	case "POST":
		return "bg-accent/15 text-accent-text"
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

// plural escreve "1 caso" ou "3 casos", em vez de "caso(s)".
func plural(p Page, key string, n int) string {
	if n == 1 {
		return p.T.T(key+"_one", n)
	}
	return p.T.T(key+"_many", n)
}

func countCases(p Page, n int) string    { return plural(p, "count.cases", n) }
func countOpenBugs(p Page, n int) string { return plural(p, "count.open_bugs", n) }
func countPeople(p Page, n int) string   { return plural(p, "count.people", n) }
