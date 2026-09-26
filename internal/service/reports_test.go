package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func TestProjectReportCountsCasesAndCoverage(t *testing.T) {
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	// Dois casos prontos e um rascunho.
	pronto, _ := readyCase(t, svc, root, project.ID, suite.ID, "Pronto 1")
	readyCase(t, svc, root, project.ID, suite.ID, "Pronto 2")
	if _, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho")); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	report, err := svc.ProjectReport(ctx, root, project.ID)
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
	execution, _ := svc.StartExecution(ctx, root, run.ID)
	if err := svc.RecordResult(ctx, root, execution.ID, pronto.ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	report, _ = svc.ProjectReport(ctx, root, project.ID)
	if report.CoveredCases != 1 {
		t.Fatalf("cobertura esperada 1 caso, obtida %d", report.CoveredCases)
	}
	if report.Coverage() != 33 {
		t.Errorf("cobertura esperada 33%%, obtida %d%%", report.Coverage())
	}
	if report.TotalRuns != 1 || report.TotalExecutions != 1 || report.OpenExecutions != 1 {
		t.Errorf("contagem de runs/execuções inesperada: %+v", report)
	}
}

func TestProjectReportHistoryIsChronological(t *testing.T) {
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	// Primeira execução: um passou, um falhou → 50%.
	primeira, _ := svc.StartExecution(ctx, root, run.ID)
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
	segunda, _ := svc.StartExecution(ctx, root, run.ID)
	for _, testCase := range cases {
		if err := svc.RecordResult(ctx, root, segunda.ID, testCase.ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
			t.Fatalf("RecordResult: %v", err)
		}
	}

	report, err := svc.ProjectReport(ctx, root, run.ProjectID)
	if err != nil {
		t.Fatalf("ProjectReport: %v", err)
	}

	if len(report.History) != 2 {
		t.Fatalf("esperados 2 pontos no histórico, obtidos %d", len(report.History))
	}
	// Da mais antiga para a mais recente.
	if report.History[0].Number != 1 || report.History[1].Number != 2 {
		t.Fatalf("histórico fora de ordem: %d, %d", report.History[0].Number, report.History[1].Number)
	}
	if report.History[0].PassRate() != 50 {
		t.Errorf("primeira execução esperada 50%%, obtida %d%%", report.History[0].PassRate())
	}
	if report.History[1].PassRate() != 100 {
		t.Errorf("segunda execução esperada 100%%, obtida %d%%", report.History[1].PassRate())
	}
	if report.History[0].RunName != run.Name {
		t.Errorf("o ponto deveria identificar a run, obtido %q", report.History[0].RunName)
	}
}

func TestProjectReportBugSummary(t *testing.T) {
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

	report, err := svc.ProjectReport(ctx, root, project.ID)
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

	// A série semanal cobre as 8 últimas semanas e soma os 3 bugs de hoje.
	if len(report.BugsPerWeek) != 8 {
		t.Fatalf("esperadas 8 semanas, obtidas %d", len(report.BugsPerWeek))
	}
	if ultima := report.BugsPerWeek[7]; ultima.Count != 3 {
		t.Errorf("a semana atual deveria ter 3 bugs, obtida %d", ultima.Count)
	}
}

func TestExecutionReportLinksFailuresToBugs(t *testing.T) {
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID)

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
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID)

	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, domain.RoleViewer); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	deFora := newMember(t, svc, root, "De fora", "fora@batata.test")

	// Leitor vê relatórios, que é o objetivo do papel.
	if _, err := svc.ProjectReport(ctx, leitor, project.ID); err != nil {
		t.Fatalf("o leitor deveria ver o relatório do projeto: %v", err)
	}
	if _, err := svc.ExecutionReport(ctx, leitor, execution.ID); err != nil {
		t.Fatalf("o leitor deveria ver o relatório da execução: %v", err)
	}

	// Quem não participa, não.
	if _, err := svc.ProjectReport(ctx, deFora, project.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, err := svc.ExecutionReport(ctx, deFora, execution.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}
