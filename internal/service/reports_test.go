package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func TestProjectReportCountsCasesAndCoverage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	// Dois casos prontos e um rascunho.
	pronto, _ := readyCase(t, svc, root, project.ID, suite.ID, "Pronto 1")
	readyCase(t, svc, root, project.ID, suite.ID, "Pronto 2")
	if _, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho")); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	report, err := svc.ProjectReport(ctx, root, project.ID, domain.ReportFilter{})
	if err != nil {
		t.Fatalf("ProjectReport: %v", err)
	}

	if report.TotalCases != 3 {
		t.Errorf("total esperado 3, obtido %d", report.TotalCases)
	}
	if report.ReadyCases != 2 {
		t.Errorf("prontos esperado 2, obtido %d", report.ReadyCases)
	}
	if report.DraftCases != 1 {
		t.Errorf("rascunhos esperado 1, obtido %d", report.DraftCases)
	}
	// Nada executado ainda: cobertura zero.
	if report.CoveredCases != 0 || report.Coverage() != 0 {
		t.Errorf("cobertura deveria ser 0, obtida %d (%d casos)", report.Coverage(), report.CoveredCases)
	}

	// Executando um caso, a cobertura sobe para 1 de 3.
	run, _ := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Ciclo"})
	if err := svc.AddCaseToRun(ctx, root, run.ID, pronto.ID, 0); err != nil {
		t.Fatalf("AddCaseToRun: %v", err)
	}
	execution, _ := svc.StartExecution(ctx, root, run.ID, "")
	if err := svc.RecordResult(ctx, root, execution.ID, pronto.ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	report, _ = svc.ProjectReport(ctx, root, project.ID, domain.ReportFilter{})
	if report.CoveredCases != 1 {
		t.Fatalf("cobertura esperada 1 caso, obtida %d", report.CoveredCases)
	}
	if report.Coverage() != 33 {
		t.Errorf("cobertura esperada 33%%, obtida %d%%", report.Coverage())
	}
	if len(report.Executions) != 1 || report.OpenExecutions != 1 {
		t.Errorf("contagem de execuções inesperada: %+v", report.Executions)
	}
}

func TestProjectReportHistoryIsChronological(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	// Primeira execução: um passou, um falhou → 50%.
	primeira, _ := svc.StartExecution(ctx, root, run.ID, "")
	if err := svc.RecordResult(ctx, root, primeira.ID, cases[0].ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	if err := svc.RecordResult(ctx, root, primeira.ID, cases[1].ID, service.RecordInput{Status: domain.ResultFailed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	if err := svc.CloseExecution(ctx, root, primeira.ID); err != nil {
		t.Fatalf("CloseExecution: %v", err)
	}

	// Segunda execução: os dois passaram → 100%.
	segunda, _ := svc.StartExecution(ctx, root, run.ID, "")
	for _, testCase := range cases {
		if err := svc.RecordResult(ctx, root, segunda.ID, testCase.ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
			t.Fatalf("RecordResult: %v", err)
		}
	}

	report, err := svc.ProjectReport(ctx, root, run.ProjectID, domain.ReportFilter{})
	if err != nil {
		t.Fatalf("ProjectReport: %v", err)
	}

	if len(report.History()) != 2 {
		t.Fatalf("esperados 2 pontos no histórico, obtidos %d", len(report.History()))
	}
	// Da mais antiga para a mais recente.
	if report.History()[0].Number != 1 || report.History()[1].Number != 2 {
		t.Fatalf("histórico fora de ordem: %d, %d", report.History()[0].Number, report.History()[1].Number)
	}
	if report.History()[0].PassRate() != 50 {
		t.Errorf("primeira execução esperada 50%%, obtida %d%%", report.History()[0].PassRate())
	}
	if report.History()[1].PassRate() != 100 {
		t.Errorf("segunda execução esperada 100%%, obtida %d%%", report.History()[1].PassRate())
	}
	if report.History()[0].RunName != run.Name {
		t.Errorf("o ponto deveria identificar a run, obtido %q", report.History()[0].RunName)
	}
}

func TestProjectReportBugSummary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	for _, caso := range []struct {
		severity domain.Severity
		status   domain.BugStatus
	}{
		{domain.SeverityCritical, domain.BugOpen},
		{domain.SeverityHigh, domain.BugInProgress},
		{domain.SeverityLow, domain.BugClosed},
	} {
		in := bugInput("Bug " + string(caso.severity))
		in.Severity = caso.severity
		in.Status = caso.status
		if _, err := svc.CreateBug(ctx, root, project.ID, in); err != nil {
			t.Fatalf("CreateBug: %v", err)
		}
	}

	report, err := svc.ProjectReport(ctx, root, project.ID, domain.ReportFilter{})
	if err != nil {
		t.Fatalf("ProjectReport: %v", err)
	}

	if report.Bugs.Total != 3 {
		t.Errorf("total de bugs esperado 3, obtido %d", report.Bugs.Total)
	}
	// Aberto e em correção contam como pendentes; fechado não.
	if report.Bugs.PendingCount != 2 {
		t.Errorf("pendentes esperado 2, obtido %d", report.Bugs.PendingCount)
	}
	if report.Bugs.BySeverity[domain.SeverityCritical] != 1 {
		t.Errorf("crítico esperado 1, obtido %d", report.Bugs.BySeverity[domain.SeverityCritical])
	}
	if report.Bugs.ByStatus[domain.BugInProgress] != 1 {
		t.Errorf("em correção esperado 1, obtido %d", report.Bugs.ByStatus[domain.BugInProgress])
	}

	if n := len(report.BugsPerMonth); n != 1 || report.BugsPerMonth[0].Created != 3 {
		t.Errorf("os 3 bugs são deste mês: %+v", report.BugsPerMonth)
	}
}

// Percorre o banco de verdade com os três filtros: o cálculo já é coberto no
// domínio, aqui interessa o que cada consulta traz.
func TestProjectReportFilters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	dev := newViewer(t, svc, root, project.ID)

	clock := time.Date(2026, 9, 10, 12, 0, 0, 0, time.Local)
	svc.WithClock(func() time.Time { return clock })

	newCase := func(title, tag string) domain.TestCase {
		in := caseInput(title)
		in.Tags = tag
		testCase, version, err := svc.CreateCase(ctx, root, project.ID, suite.ID, in)
		must(t, err)
		must(t, svc.MarkVersionReady(ctx, root, testCase.ID, version.ID))
		return testCase
	}
	cart := newCase("Aplicar cupom", "carrinho")
	login := newCase("Entrar", "login")

	execute := func(name, build string, results map[int64]domain.ResultStatus) {
		run, err := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: name, Build: build})
		must(t, err)
		for id := range results {
			must(t, svc.AddCaseToRun(ctx, root, run.ID, id, 0))
		}
		execution, err := svc.StartExecution(ctx, root, run.ID, build)
		must(t, err)
		for id, status := range results {
			must(t, svc.RecordResult(ctx, root, execution.ID, id, service.RecordInput{Status: status}))
		}
	}

	// Setembro, versão 1.0: o cupom falha e vira bug do dev.
	execute("Setembro", "1.0", map[int64]domain.ResultStatus{
		cart.ID: domain.ResultFailed, login.ID: domain.ResultPassed,
	})
	in := bugInput("Cupom vencido é aceito")
	in.Tags, in.FoundVersion, in.AssigneeID = "carrinho", "1.0", dev.ID
	bug, err := svc.CreateBug(ctx, root, project.ID, in)
	must(t, err)

	// Dezembro, versão 2.0: corrigido três meses depois, e o cupom passa.
	clock = time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	_, err = svc.ChangeBugStatus(ctx, root, bug.ID, domain.BugResolved, "2.0", "")
	must(t, err)
	execute("Dezembro", "2.0", map[int64]domain.ResultStatus{cart.ID: domain.ResultPassed})

	// Voltar à versão antiga não a põe na frente da nova.
	clock = clock.Add(time.Hour)
	execute("Conferência", "1.0", map[int64]domain.ResultStatus{login.ID: domain.ResultPassed})

	type numbers struct{ cases, covered, executions, passRate, bugs, fixed int }
	for name, test := range map[string]struct {
		filter domain.ReportFilter
		want   numbers
	}{
		"tudo":        {domain.ReportFilter{Period: domain.PeriodAll}, numbers{2, 2, 3, 75, 1, 1}},
		"este mês":    {domain.ReportFilter{Period: domain.PeriodThisMonth}, numbers{2, 2, 2, 100, 0, 1}},
		"versão 1.0":  {domain.ReportFilter{Version: "1.0"}, numbers{2, 2, 2, 66, 1, 1}},
		"versão 2.0":  {domain.ReportFilter{Version: "2.0"}, numbers{2, 1, 1, 100, 0, 0}},
		"carrinho":    {domain.ReportFilter{Tag: "carrinho"}, numbers{1, 1, 2, 50, 1, 1}},
		"login":       {domain.ReportFilter{Tag: "login"}, numbers{1, 1, 2, 100, 0, 0}},
		"inexistente": {domain.ReportFilter{Tag: "nada", Version: "9.9"}, numbers{2, 2, 3, 75, 1, 1}},
	} {
		report, err := svc.ProjectReport(ctx, dev, project.ID, test.filter)
		must(t, err)
		got := numbers{
			report.TotalCases, report.CoveredCases, len(report.Executions),
			report.Results.PassRate(), report.Bugs.Total, report.FixedBugs,
		}
		if got != test.want {
			t.Errorf("%s: %+v, esperado %+v", name, got, test.want)
		}
	}

	report, err := svc.ProjectReport(ctx, dev, project.ID, domain.ReportFilter{Tag: "nada", Version: "9.9"})
	must(t, err)
	if report.Filter != (domain.ReportFilter{}) {
		t.Errorf("filtro que não existe deveria ser desfeito: %+v", report.Filter)
	}
	if !slices.Equal(report.Tags, []string{"carrinho", "login"}) || !slices.Equal(report.Versions, []string{"2.0", "1.0"}) {
		t.Errorf("opções: %v e %v", report.Tags, report.Versions)
	}
	if len(report.ByAssignee) != 1 || report.ByAssignee[0].Name != dev.Name || report.ByAssignee[0].Fixed != 1 {
		t.Errorf("responsáveis: %+v", report.ByAssignee)
	}
}

func TestExecutionReportLinksFailuresToBugs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{
		Status:  domain.ResultFailed,
		Comment: "Erro 500",
	}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	if err := svc.RecordResult(ctx, root, execution.ID, cases[1].ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	// Dois bugs para o caso que falhou.
	for _, titulo := range []string{"Erro 500 ao salvar", "Mensagem de erro sem tradução"} {
		in := bugInput(titulo)
		in.CaseID = cases[0].ID
		in.ExecutionID = execution.ID
		if _, err := svc.CreateBug(ctx, root, run.ProjectID, in); err != nil {
			t.Fatalf("CreateBug: %v", err)
		}
	}

	report, err := svc.ExecutionReport(ctx, root, execution.ID)
	if err != nil {
		t.Fatalf("ExecutionReport: %v", err)
	}

	if len(report.Results) != 2 {
		t.Fatalf("esperados 2 resultados, obtidos %d", len(report.Results))
	}
	if len(report.Failures) != 1 {
		t.Fatalf("esperada 1 falha, obtidas %d", len(report.Failures))
	}
	if report.Failures[0].Result.CaseID != cases[0].ID {
		t.Error("a falha deveria ser do primeiro caso")
	}
	if len(report.Failures[0].Bugs) != 2 {
		t.Fatalf("a falha deveria ter 2 bugs ligados, obtidos %d", len(report.Failures[0].Bugs))
	}
	if report.Execution.Progress.PassRate() != 50 {
		t.Errorf("taxa esperada 50%%, obtida %d%%", report.Execution.Progress.PassRate())
	}
	if report.Project.Key != "APP" || report.Run.Name != run.Name {
		t.Error("o relatório deveria identificar projeto e run")
	}
}

func TestReportsRespectProjectAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	deFora := newMember(t, svc, root, "De fora", "fora@batata.test")

	// Leitor vê relatórios, que é o objetivo do papel.
	if _, err := svc.ProjectReport(ctx, leitor, project.ID, domain.ReportFilter{}); err != nil {
		t.Fatalf("o leitor deveria ver o relatório do projeto: %v", err)
	}
	if _, err := svc.ExecutionReport(ctx, leitor, execution.ID); err != nil {
		t.Fatalf("o leitor deveria ver o relatório da execução: %v", err)
	}

	// Quem não participa, não.
	if _, err := svc.ProjectReport(ctx, deFora, project.ID, domain.ReportFilter{}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, err := svc.ExecutionReport(ctx, deFora, execution.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}
