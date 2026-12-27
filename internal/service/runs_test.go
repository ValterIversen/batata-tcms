package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// runWithCases monta um projeto com dois casos prontos e uma run com os dois.
func runWithCases(t *testing.T, svc *service.Services, root domain.User) (domain.Project, domain.Run, []domain.TestCase) {
	t.Helper()
	ctx := context.Background()

	project, suite := projectWithSuite(t, svc, root)

	primeiro, _ := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")
	segundo, _ := readyCase(t, svc, root, project.ID, suite.ID, "Consultar cupom")

	run, err := svc.CreateRun(ctx, root, project.ID, service.RunInput{
		Name:        "Regressivo v3.2",
		Environment: "Staging",
		Build:       "3.2.0",
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	for _, testCase := range []domain.TestCase{primeiro, segundo} {
		if err := svc.AddCaseToRun(ctx, root, run.ID, testCase.ID, 0); err != nil {
			t.Fatalf("AddCaseToRun: %v", err)
		}
	}

	return project, run, []domain.TestCase{primeiro, segundo}
}

func TestCreateRunRequiresName(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	_, err := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "  "})
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["name"] != "err.required" {
		t.Fatalf("esperado err.required, obtido %v", err)
	}
}

func TestRunAcceptsOnlyReadyCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	run, err := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Regressivo"})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	rascunho, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Ainda rascunho"))
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	if err := svc.AddCaseToRun(ctx, root, run.ID, rascunho.ID, 0); !errors.Is(err, service.ErrCaseNotReady) {
		t.Fatalf("esperado ErrCaseNotReady, obtido %v", err)
	}
}

func TestStartExecutionCreatesResultsForEveryCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, err := svc.StartExecution(ctx, root, run.ID, "")
	if err != nil {
		t.Fatalf("StartExecution: %v", err)
	}
	if execution.Number != 1 {
		t.Errorf("esperada execução 1, obtida %d", execution.Number)
	}
	if !execution.Open() {
		t.Error("a execução deveria nascer aberta")
	}

	_, _, results, _, err := svc.GetExecution(ctx, root, execution.ID)
	if err != nil {
		t.Fatalf("GetExecution: %v", err)
	}
	if len(results) != len(cases) {
		t.Fatalf("esperados %d resultados, obtidos %d", len(cases), len(results))
	}
	for _, result := range results {
		if result.Status != domain.ResultNotRun {
			t.Errorf("caso %d deveria começar como não executado, obtido %q", result.CaseID, result.Status)
		}
	}
}

func TestRunCanBeExecutedManyTimes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	primeira, err := svc.StartExecution(ctx, root, run.ID, "")
	if err != nil {
		t.Fatalf("StartExecution: %v", err)
	}

	// Falha na primeira execução.
	if err := svc.RecordResult(ctx, root, primeira.ID, cases[0].ID, service.RecordInput{
		Status:  domain.ResultFailed,
		Comment: "Erro ao salvar",
	}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	if err := svc.CloseExecution(ctx, root, primeira.ID); err != nil {
		t.Fatalf("CloseExecution: %v", err)
	}

	// Reexecução: nova tentativa numerada, com resultados zerados.
	segunda, err := svc.StartExecution(ctx, root, run.ID, "")
	if err != nil {
		t.Fatalf("StartExecution: %v", err)
	}
	if segunda.Number != 2 {
		t.Fatalf("esperada execução 2, obtida %d", segunda.Number)
	}

	_, _, results, _, _ := svc.GetExecution(ctx, root, segunda.ID)
	for _, result := range results {
		if result.Status != domain.ResultNotRun {
			t.Errorf("a execução nova deveria começar limpa, obtido %q", result.Status)
		}
	}

	// A primeira execução continua guardada com o resultado dela.
	_, _, antigos, _, _ := svc.GetExecution(ctx, root, primeira.ID)
	falhou := false
	for _, result := range antigos {
		if result.CaseID == cases[0].ID && result.Status == domain.ResultFailed {
			falhou = true
			if result.Comment != "Erro ao salvar" {
				t.Errorf("o comentário deveria ser preservado, obtido %q", result.Comment)
			}
		}
	}
	if !falhou {
		t.Error("o resultado da primeira execução deveria ter sido preservado")
	}

	_, _, executions, _, err := svc.GetRun(ctx, root, run.ID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if len(executions) != 2 {
		t.Fatalf("esperadas 2 execuções, obtidas %d", len(executions))
	}
}

func TestClosedExecutionIsReadOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")
	if err := svc.CloseExecution(ctx, root, execution.ID); err != nil {
		t.Fatalf("CloseExecution: %v", err)
	}

	in := service.RecordInput{Status: domain.ResultPassed}
	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, in); !errors.Is(err, service.ErrExecutionClosed) {
		t.Fatalf("esperado ErrExecutionClosed, obtido %v", err)
	}
	if err := svc.AssignResult(ctx, root, execution.ID, cases[0].ID, root.ID); !errors.Is(err, service.ErrExecutionClosed) {
		t.Fatalf("atribuir: esperado ErrExecutionClosed, obtido %v", err)
	}
	if err := svc.CloseExecution(ctx, root, execution.ID); !errors.Is(err, service.ErrExecutionClosed) {
		t.Fatalf("encerrar duas vezes: esperado ErrExecutionClosed, obtido %v", err)
	}
	if _, err := svc.AttachToResult(ctx, root, execution.ID, cases[0].ID, strings.NewReader("x"), "print.png", "image/png"); !errors.Is(err, service.ErrExecutionClosed) {
		t.Fatalf("anexar: esperado ErrExecutionClosed, obtido %v", err)
	}
}

func TestProgressReflectsResults(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	atual, _, _, _, _ := svc.GetExecution(ctx, root, execution.ID)
	if atual.Progress.Passed != 1 || atual.Progress.NotRun != 1 || atual.Progress.Total != 2 {
		t.Fatalf("progresso inesperado: %+v", atual.Progress)
	}
	if atual.Progress.PassRate() != 100 {
		t.Errorf("taxa esperada 100, obtida %d", atual.Progress.PassRate())
	}

	if err := svc.RecordResult(ctx, root, execution.ID, cases[1].ID, service.RecordInput{Status: domain.ResultFailed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	atual, _, _, _, _ = svc.GetExecution(ctx, root, execution.ID)
	if !atual.Progress.Done() {
		t.Error("com todos os casos marcados, deveria estar concluída")
	}
	if atual.Progress.PassRate() != 50 {
		t.Errorf("taxa esperada 50, obtida %d", atual.Progress.PassRate())
	}
}

func TestRecordResultWithSteps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{
		Status:  domain.ResultFailed,
		Comment: "O segundo passo falhou",
		Steps: []domain.StepResult{
			{Position: 0, Status: domain.ResultPassed},
			{Position: 1, Status: domain.ResultFailed},
		},
	}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	result, version, err := svc.GetResultForCase(ctx, root, execution.ID, cases[0].ID)
	if err != nil {
		t.Fatalf("GetResultForCase: %v", err)
	}
	if len(result.Steps) != 2 {
		t.Fatalf("esperados 2 passos marcados, obtidos %d", len(result.Steps))
	}
	if result.Steps[1].Status != domain.ResultFailed {
		t.Errorf("o segundo passo deveria estar como falhou, obtido %q", result.Steps[1].Status)
	}
	// A versão executada acompanha o resultado, com os passos originais.
	if len(version.Steps) != 2 {
		t.Errorf("a versão executada deveria trazer os passos, obtidos %d", len(version.Steps))
	}

	// Remarcar substitui os passos, em vez de acumular.
	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{
		Status: domain.ResultPassed,
		Steps:  []domain.StepResult{{Position: 0, Status: domain.ResultPassed}},
	}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	result, _, _ = svc.GetResultForCase(ctx, root, execution.ID, cases[0].ID)
	if len(result.Steps) != 1 {
		t.Fatalf("os passos deveriam ter sido substituídos, obtidos %d", len(result.Steps))
	}
}

// TestResultCarriesCaseDetails cobre o que a tela de execução precisa mostrar:
// número, título e prioridade do caso vêm junto do resultado.
func TestResultCarriesCaseDetails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	// Antes de executar, os dados do caso já devem estar ali.
	result, _, err := svc.GetResultForCase(ctx, root, execution.ID, cases[0].ID)
	if err != nil {
		t.Fatalf("GetResultForCase: %v", err)
	}
	if result.Seq != cases[0].Seq {
		t.Errorf("número do caso esperado %d, obtido %d", cases[0].Seq, result.Seq)
	}
	if result.Title != "Cadastrar cupom" {
		t.Errorf("título esperado \"Cadastrar cupom\", obtido %q", result.Title)
	}
	if result.Priority != domain.PriorityHigh {
		t.Errorf("prioridade esperada high, obtida %q", result.Priority)
	}
	if result.Version != 1 {
		t.Errorf("versão esperada 1, obtida %d", result.Version)
	}

	// Depois de executar, o nome de quem executou também.
	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	result, _, _ = svc.GetResultForCase(ctx, root, execution.ID, cases[0].ID)
	if result.ExecutedByName != root.Name {
		t.Errorf("executado por esperado %q, obtido %q", root.Name, result.ExecutedByName)
	}
}

func TestAddPlanToRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	primeiro, _ := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")
	segundo, _ := readyCase(t, svc, root, project.ID, suite.ID, "Consultar cupom")

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	for _, testCase := range []domain.TestCase{primeiro, segundo} {
		if err := svc.AddCaseToPlan(ctx, root, plan.ID, testCase.ID, 0); err != nil {
			t.Fatalf("AddCaseToPlan: %v", err)
		}
	}

	run, _ := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Ciclo do plano"})

	added, err := svc.AddPlanToRun(ctx, root, run.ID, plan.ID)
	if err != nil {
		t.Fatalf("AddPlanToRun: %v", err)
	}
	if added != 2 {
		t.Fatalf("esperados 2 casos adicionados, obtidos %d", added)
	}

	_, runCases, _, _, _ := svc.GetRun(ctx, root, run.ID)
	if len(runCases) != 2 {
		t.Fatalf("a run deveria ter 2 casos, obtidos %d", len(runCases))
	}

	// Adicionar o mesmo plano de novo não duplica.
	if _, err := svc.AddPlanToRun(ctx, root, run.ID, plan.ID); err != nil {
		t.Fatalf("AddPlanToRun: %v", err)
	}
	_, runCases, _, _, _ = svc.GetRun(ctx, root, run.ID)
	if len(runCases) != 2 {
		t.Fatalf("não deveria duplicar, obtidos %d casos", len(runCases))
	}
}

func TestAddSuiteToRunTakesOnlyReadyCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	readyCase(t, svc, root, project.ID, suite.ID, "Pronto 1")
	readyCase(t, svc, root, project.ID, suite.ID, "Pronto 2")
	if _, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho")); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	run, _ := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Ciclo da suíte"})

	added, err := svc.AddCasesToRun(ctx, root, run.ID, domain.CaseFilter{SuiteID: suite.ID})
	if err != nil {
		t.Fatalf("AddCasesToRun: %v", err)
	}
	if added != 2 {
		t.Fatalf("só os 2 casos prontos deveriam entrar, obtidos %d", added)
	}
}

func TestStartExecutionRequiresCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	run, _ := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Run vazia"})

	if _, err := svc.StartExecution(ctx, root, run.ID, ""); !errors.Is(err, service.ErrRunEmpty) {
		t.Fatalf("esperado ErrRunEmpty, obtido %v", err)
	}
}

func TestExecutionUsesPinnedVersionEvenAfterCaseChanges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	testCase, v1 := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")

	run, _ := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Regressivo"})
	if err := svc.AddCaseToRun(ctx, root, run.ID, testCase.ID, 0); err != nil {
		t.Fatalf("AddCaseToRun: %v", err)
	}

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	// O caso evolui depois da execução começar.
	v2, err := svc.NewDraftFrom(ctx, root, testCase.ID, v1.ID)
	if err != nil {
		t.Fatalf("NewDraftFrom: %v", err)
	}
	if _, err := svc.UpdateCaseVersion(ctx, root, testCase.ID, v2.ID, caseInput("Título novo")); err != nil {
		t.Fatalf("UpdateCaseVersion: %v", err)
	}
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, v2.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	// A execução segue com o conteúdo da versão que ela pegou.
	_, version, err := svc.GetResultForCase(ctx, root, execution.ID, testCase.ID)
	if err != nil {
		t.Fatalf("GetResultForCase: %v", err)
	}
	if version.ID != v1.ID || version.Title != "Cadastrar cupom" {
		t.Fatalf("a execução deveria manter a versão original, obtida v%d %q", version.Version, version.Title)
	}
}

func TestAssignResultRequiresProjectMember(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	deFora := newMember(t, svc, root, "De fora", "fora@batata.test")
	err := svc.AssignResult(ctx, root, execution.ID, cases[0].ID, deFora.ID)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["assignee_id"] != "err.assignee_cannot_run" {
		t.Fatalf("esperado err.assignee_cannot_run, obtido %v", err)
	}

	// Depois de entrar no projeto como Membro, pode receber casos.
	if err := svc.SetProjectMember(ctx, root, project.ID, deFora.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	if err := svc.AssignResult(ctx, root, execution.ID, cases[0].ID, deFora.ID); err != nil {
		t.Fatalf("AssignResult: %v", err)
	}

	_, _, results, _, _ := svc.GetExecution(ctx, root, execution.ID)
	for _, result := range results {
		if result.CaseID == cases[0].ID {
			if result.AssigneeID == nil || *result.AssigneeID != deFora.ID {
				t.Fatalf("a atribuição não foi gravada: %+v", result.AssigneeID)
			}
		}
	}

	// Leitor não pode receber casos, porque não executa.
	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	if err := svc.AssignResult(ctx, root, execution.ID, cases[0].ID, leitor.ID); !errors.As(err, &verr) {
		t.Fatalf("esperado erro de validação para leitor, obtido %v", err)
	}
}

func TestViewerCannotRecordResults(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	if err := svc.RecordResult(ctx, leitor, execution.ID, cases[0].ID, service.RecordInput{Status: domain.ResultPassed}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}

	// Mas consegue acompanhar a execução.
	if _, _, _, _, err := svc.GetExecution(ctx, leitor, execution.ID); err != nil {
		t.Fatalf("o leitor deveria conseguir ver a execução: %v", err)
	}
}

func TestDeleteRunRequiresArchiveAndAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)

	membro := newMember(t, svc, root, "Membro", "membro@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, membro.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	err := svc.DeleteRun(ctx, root, run.ID)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["run"] != "err.archive_first" {
		t.Fatalf("esperado err.archive_first, obtido %v", err)
	}

	if err := svc.SetRunArchived(ctx, root, run.ID, true); err != nil {
		t.Fatalf("SetRunArchived: %v", err)
	}
	if err := svc.DeleteRun(ctx, membro, run.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("membro não deveria excluir, obtido %v", err)
	}
	if err := svc.DeleteRun(ctx, root, run.ID); err != nil {
		t.Fatalf("DeleteRun: %v", err)
	}
}
