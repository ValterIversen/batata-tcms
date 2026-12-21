package domain

import (
	"slices"
	"testing"
	"time"
)

var reportNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func day(month time.Month, d int) time.Time {
	return time.Date(2026, month, d, 10, 0, 0, 0, time.UTC)
}

// bugStory monta um bug a partir das mudanças de situação, na ordem.
func bugStory(bug Bug, moves ...BugEvent) BugRecord {
	record := BugRecord{Bug: bug}
	record.CreatedAt = moves[0].CreatedAt
	from := BugStatus("")
	for _, move := range moves {
		move.From = from
		record.Events = append(record.Events, move)
		from = move.To
	}
	record.Status = from
	return record
}

func to(status BugStatus, at time.Time) BugEvent { return BugEvent{To: status, CreatedAt: at} }

func TestReportPeriodStartsOnFirstDay(t *testing.T) {
	for period, want := range map[ReportPeriod]time.Time{
		PeriodThisMonth:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		PeriodThreeMonths: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		PeriodYear:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodAll:         {},
	} {
		if got := period.Since(reportNow); !got.Equal(want) {
			t.Errorf("%s: esperado %s, obtido %s", period, want, got)
		}
	}

	if got := ParseReportPeriod("3m"); got != PeriodThreeMonths {
		t.Errorf("período da URL: %q", got)
	}
	if got := ParseReportPeriod("qualquer"); got != PeriodYear {
		t.Errorf("período inválido deveria virar 12 meses, virou %q", got)
	}
}

func TestBugFixedAtIgnoresRetest(t *testing.T) {
	bug := bugStory(Bug{},
		to(BugOpen, day(10, 1)),
		to(BugResolved, day(10, 3)),
		to(BugOpen, day(10, 5)),
		to(BugResolved, day(10, 10)),
		to(BugClosed, day(10, 20)),
	)
	if got := bug.FixedAt(); !got.Equal(day(10, 10)) {
		t.Errorf("vale a última correção, não o reteste; veio %s", got)
	}
	if !bug.ReopenedSince(day(10, 1)) || bug.ReopenedSince(day(10, 6)) {
		t.Error("a reabertura foi no dia 5")
	}

	for _, status := range []BugStatus{BugOpen, BugInProgress, BugNotABug} {
		bug := bugStory(Bug{}, to(BugOpen, day(10, 1)), to(BugResolved, day(10, 2)), to(status, day(10, 3)))
		if got := bug.FixedAt(); !got.IsZero() {
			t.Errorf("%s não está corrigido, mas veio %s", status, got)
		}
	}
}

func TestBuildReportBugsPerMonth(t *testing.T) {
	bugs := []BugRecord{
		// Antes do período, mas corrigido dentro dele.
		bugStory(Bug{}, to(BugOpen, day(8, 1)), to(BugResolved, day(10, 11))),
		bugStory(Bug{}, to(BugOpen, day(10, 1)), to(BugResolved, day(10, 3))),
		bugStory(Bug{}, to(BugOpen, day(12, 1))),
		// Analisado e descartado: conta como registrado, não como corrigido.
		bugStory(Bug{}, to(BugOpen, day(12, 2)), to(BugNotABug, day(12, 3))),
	}

	report := BuildReport(ReportData{Bugs: bugs}, ReportFilter{Period: PeriodThreeMonths}, reportNow)
	want := []MonthPoint{
		{Start: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Created: 1, Fixed: 2},
		{Start: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)},
		{Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Created: 2},
	}
	if !slices.Equal(report.BugsPerMonth, want) {
		t.Errorf("meses:\n%+v\nesperado:\n%+v", report.BugsPerMonth, want)
	}
	if report.Bugs.Total != 3 || report.FixedBugs != 2 || report.OpenBugs != 1 {
		t.Errorf("registrados %d, corrigidos %d, em aberto %d", report.Bugs.Total, report.FixedBugs, report.OpenBugs)
	}

	// Em todo o período o gráfico começa no primeiro bug.
	report = BuildReport(ReportData{Bugs: bugs}, ReportFilter{Period: PeriodAll}, reportNow)
	if n := len(report.BugsPerMonth); n != 5 || report.BugsPerMonth[0].Start.Month() != time.August {
		t.Errorf("esperados 5 meses desde agosto, obtidos %d", n)
	}
	// E não mostra meses vazios de antes de o projeto existir.
	report = BuildReport(ReportData{Bugs: bugs[2:]}, ReportFilter{Period: PeriodYear}, reportNow)
	if n := len(report.BugsPerMonth); n != 1 {
		t.Errorf("esperado só dezembro, obtidos %d meses", n)
	}
	if report = BuildReport(ReportData{}, ReportFilter{Period: PeriodYear}, reportNow); report.BugsPerMonth != nil {
		t.Errorf("sem bugs não há meses: %+v", report.BugsPerMonth)
	}
}

func TestBuildReportMonthsFollowTheClockZone(t *testing.T) {
	saoPaulo := time.FixedZone("-03", -3*60*60)
	// 1h da manhã de 1º de dezembro em UTC ainda é 30 de novembro em São Paulo.
	bug := bugStory(Bug{}, to(BugOpen, time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)))

	report := BuildReport(ReportData{Bugs: []BugRecord{bug}}, ReportFilter{Period: PeriodYear}, reportNow.In(saoPaulo))
	if len(report.BugsPerMonth) != 2 || report.BugsPerMonth[0].Start.Month() != time.November || report.BugsPerMonth[0].Created != 1 {
		t.Errorf("o bug é de novembro: %+v", report.BugsPerMonth)
	}
}

func TestBuildReportByAssignee(t *testing.T) {
	ana, bia := int64(1), int64(2)
	bugs := []BugRecord{
		bugStory(Bug{AssigneeID: &bia, AssigneeName: "Bia"}, to(BugOpen, day(11, 1)), to(BugResolved, day(11, 2))),
		bugStory(Bug{AssigneeID: &bia, AssigneeName: "Bia"}, to(BugOpen, day(11, 1)), to(BugResolved, day(11, 4))),
		// Esquecido por meses: a mediana não deixa este caso dominar.
		bugStory(Bug{AssigneeID: &bia, AssigneeName: "Bia"}, to(BugOpen, day(1, 1)), to(BugResolved, day(11, 30))),
		bugStory(Bug{AssigneeID: &ana, AssigneeName: "ana"}, to(BugOpen, day(11, 1)), to(BugResolved, day(11, 2)), to(BugOpen, day(11, 3))),
		// Já entrou fechado: conta como corrigido, sem tempo de correção.
		bugStory(Bug{AssigneeID: &ana, AssigneeName: "ana"}, to(BugClosed, day(11, 5))),
		bugStory(Bug{}, to(BugOpen, day(11, 1))),
	}

	report := BuildReport(ReportData{Bugs: bugs}, ReportFilter{Period: PeriodYear}, reportNow)
	want := []AssigneeRow{
		{UserID: ana, Name: "ana", Open: 1, Fixed: 1, Reopened: 1},
		{UserID: bia, Name: "Bia", Fixed: 3, FixTime: 3 * 24 * time.Hour},
		{Open: 1},
	}
	if !slices.Equal(report.ByAssignee, want) {
		t.Errorf("responsáveis:\n%+v\nesperado:\n%+v", report.ByAssignee, want)
	}
	if report.FixTime != 3*24*time.Hour {
		t.Errorf("mediana do projeto: %s", report.FixTime)
	}
}

func TestBuildReportByModule(t *testing.T) {
	data := ReportData{
		Cases: []CaseRecord{
			{ID: 1, Status: StatusReady, Tags: []string{"carrinho", "pagamento"}, Results: Progress{Total: 4, Passed: 3, Failed: 1}},
			{ID: 2, Status: StatusDraft, Tags: []string{"carrinho"}, Results: Progress{Total: 1, NotRun: 1}},
			{ID: 3, Status: StatusReady},
			// Arquivado com resultado: pesa na aprovação, não na contagem.
			{ID: 4, Status: StatusReady, Archived: true, Tags: []string{"pagamento"}, Results: Progress{Total: 1, Passed: 1}},
			{ID: 5, Status: StatusReady, Archived: true, Tags: []string{"esquecido"}},
		},
		Bugs: []BugRecord{
			bugStory(Bug{Severity: SeverityCritical, Tags: []string{"pagamento"}}, to(BugOpen, day(12, 1))),
			bugStory(Bug{Severity: SeverityLow, Tags: []string{"pagamento"}}, to(BugOpen, day(12, 1)), to(BugResolved, day(12, 2))),
			// De outro ano do projeto, mas ainda em aberto.
			bugStory(Bug{Severity: SeverityHigh, Tags: []string{"carrinho"}}, to(BugOpen, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))),
		},
	}

	report := BuildReport(data, ReportFilter{Period: PeriodYear}, reportNow)
	want := []ModuleRow{
		{Tag: "pagamento", Cases: 1, Covered: 1, Results: Progress{Total: 5, Passed: 4, Failed: 1}, Bugs: 2, Severe: 1, Open: 1},
		{Tag: "carrinho", Cases: 2, Covered: 1, Results: Progress{Total: 5, Passed: 3, Failed: 1, NotRun: 1}, Open: 1},
		{Tag: "", Cases: 1},
	}
	if !slices.Equal(report.ByModule, want) {
		t.Errorf("módulos:\n%+v\nesperado:\n%+v", report.ByModule, want)
	}
	if report.TotalCases != 3 || report.ReadyCases != 2 || report.DraftCases != 1 || report.CoveredCases != 1 {
		t.Errorf("casos: %d, prontos %d, rascunhos %d, cobertos %d",
			report.TotalCases, report.ReadyCases, report.DraftCases, report.CoveredCases)
	}

	// Com a tag escolhida, só a linha dela: as outras sairiam pela metade.
	report = BuildReport(data, ReportFilter{Period: PeriodYear, Tag: "carrinho"}, reportNow)
	if len(report.ByModule) != 1 || report.ByModule[0] != want[1] {
		t.Errorf("com filtro: %+v", report.ByModule)
	}
	if report.TotalCases != 2 || report.OpenBugs != 1 || report.Bugs.Total != 0 {
		t.Errorf("com filtro: %d casos, %d em aberto, %d registrados", report.TotalCases, report.OpenBugs, report.Bugs.Total)
	}
}

func TestBuildReportByVersion(t *testing.T) {
	data := ReportData{
		Versions: []string{"2.0", "1.0", "0.9"},
		Executions: []ExecutionPoint{
			{ExecutionID: 1, Build: "1.0", Progress: Progress{Total: 2, Passed: 1, Failed: 1}},
			{ExecutionID: 2, Build: "2.0", Open: true, Progress: Progress{Total: 2, Passed: 2}},
			{ExecutionID: 3, Build: "", Progress: Progress{Total: 1, Passed: 1}},
		},
		Bugs: []BugRecord{
			bugStory(Bug{FoundVersion: "1.0", FixedVersion: "2.0"}, to(BugOpen, day(11, 1)), to(BugResolved, day(11, 2))),
			bugStory(Bug{FoundVersion: "1.0"}, to(BugOpen, day(11, 1))),
		},
	}

	report := BuildReport(data, ReportFilter{Period: PeriodYear}, reportNow)
	want := []VersionRow{
		{Version: "2.0", Executions: 1, Results: Progress{Total: 2, Passed: 2}, Fixed: 1},
		{Version: "1.0", Executions: 1, Results: Progress{Total: 2, Passed: 1, Failed: 1}, Found: 2},
		{Version: "", Executions: 1, Results: Progress{Total: 1, Passed: 1}},
	}
	if !slices.Equal(report.ByVersion, want) {
		t.Errorf("versões:\n%+v\nesperado:\n%+v", report.ByVersion, want)
	}
	if report.Results.PassRate() != 80 || report.OpenExecutions != 1 {
		t.Errorf("aprovação %d%%, em andamento %d", report.Results.PassRate(), report.OpenExecutions)
	}

	// Filtrando a 2.0: nenhum bug apareceu nela, mas um saiu corrigido.
	data.Executions = data.Executions[1:2]
	report = BuildReport(data, ReportFilter{Period: PeriodYear, Version: "2.0"}, reportNow)
	if len(report.ByVersion) != 1 || report.ByVersion[0] != want[0] {
		t.Errorf("com filtro: %+v", report.ByVersion)
	}
	if report.Bugs.Total != 0 || report.OpenBugs != 0 || report.FixedBugs != 0 {
		t.Errorf("bugs da 2.0: %+v", report.Bugs)
	}
}

func TestProjectReportHistoryKeepsLatest(t *testing.T) {
	report := ProjectReport{}
	for id := range int64(25) {
		report.Executions = append(report.Executions, ExecutionPoint{ExecutionID: id + 1})
	}
	history := report.History()
	if len(history) != 20 || history[0].ExecutionID != 6 || history[19].ExecutionID != 25 {
		t.Errorf("esperadas as execuções 6 a 25, obtidas %d", len(history))
	}
}

func TestFailuresKeepsFailedAndBlocked(t *testing.T) {
	results := []Result{
		{CaseID: 1, Status: ResultPassed},
		{CaseID: 2, Status: ResultFailed},
		{CaseID: 3, Status: ResultBlocked},
		{CaseID: 4, Status: ResultSkipped},
		{CaseID: 5, Status: ResultNotRun},
	}

	failures := Failures(results)
	if len(failures) != 2 {
		t.Fatalf("esperadas 2 falhas, obtidas %d", len(failures))
	}
	if failures[0].CaseID != 2 || failures[1].CaseID != 3 {
		t.Errorf("falhas inesperadas: %+v", failures)
	}
}

func TestProjectReportCoverage(t *testing.T) {
	report := ProjectReport{TotalCases: 40, CoveredCases: 10}
	if got := report.Coverage(); got != 25 {
		t.Errorf("cobertura esperada 25, obtida %d", got)
	}

	vazio := ProjectReport{}
	if got := vazio.Coverage(); got != 0 {
		t.Errorf("projeto sem casos deveria ter cobertura 0, obtida %d", got)
	}
}
