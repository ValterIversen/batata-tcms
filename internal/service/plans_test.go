package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// readyCase cria um caso já com a primeira versão marcada como pronta.
func readyCase(t *testing.T, svc *service.Services, actor domain.User, projectID, suiteID int64, title string) (domain.TestCase, domain.CaseVersion) {
	t.Helper()
	ctx := context.Background()

	testCase, version, err := svc.CreateCase(ctx, actor, projectID, suiteID, caseInput(title))
	if err != nil {
		t.Fatalf("CreateCase(%s): %v", title, err)
	}
	if err := svc.MarkVersionReady(ctx, actor, testCase.ID, version.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	return testCase, version
}

func TestCreateTestPlan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	plan, err := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo v3.2", "Ciclo completo")
	if err != nil {
		t.Fatalf("CreateTestPlan: %v", err)
	}
	if !plan.Active {
		t.Error("o plano deveria nascer ativo")
	}

	// Nome repetido no mesmo projeto é recusado, ignorando a caixa.
	_, err = svc.CreateTestPlan(ctx, root, project.ID, "regressivo v3.2", "")
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["name"] != "err.plan_name_taken" {
		t.Fatalf("esperado err.plan_name_taken, obtido %v", err)
	}

	// Em outro projeto, o mesmo nome pode.
	outro, _ := svc.CreateProject(ctx, root, "WEB", "Portal", "")
	if _, err := svc.CreateTestPlan(ctx, root, outro.ID, "Regressivo v3.2", ""); err != nil {
		t.Fatalf("o nome deveria ser livre em outro projeto: %v", err)
	}
}

func TestPlanAcceptsOnlyReadyVersions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")

	// Caso em rascunho não entra.
	rascunho, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Ainda em rascunho"))
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	if err := svc.AddCaseToPlan(ctx, root, plan.ID, rascunho.ID, 0); !errors.Is(err, service.ErrCaseNotReady) {
		t.Fatalf("esperado ErrCaseNotReady, obtido %v", err)
	}

	// Depois de pronto, entra.
	pronto, versao := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")
	if err := svc.AddCaseToPlan(ctx, root, plan.ID, pronto.ID, 0); err != nil {
		t.Fatalf("AddCaseToPlan: %v", err)
	}

	_, items, _, err := svc.GetTestPlan(ctx, root, plan.ID)
	if err != nil {
		t.Fatalf("GetTestPlan: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("esperado 1 item, obtidos %d", len(items))
	}
	if items[0].VersionID != versao.ID {
		t.Errorf("deveria fixar a última versão pronta, obtida %d", items[0].Version)
	}
}

func TestPlanKeepsPinnedVersionWhenCaseChanges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	testCase, v1 := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")

	if err := svc.AddCaseToPlan(ctx, root, plan.ID, testCase.ID, 0); err != nil {
		t.Fatalf("AddCaseToPlan: %v", err)
	}

	// O caso evolui para a versão 2, mas o plano continua na 1.
	v2, err := svc.NewDraftFrom(ctx, root, testCase.ID, v1.ID)
	if err != nil {
		t.Fatalf("NewDraftFrom: %v", err)
	}
	if _, err := svc.UpdateCaseVersion(ctx, root, testCase.ID, v2.ID, caseInput("Cadastrar cupom por valor")); err != nil {
		t.Fatalf("UpdateCaseVersion: %v", err)
	}
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, v2.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	_, items, _, _ := svc.GetTestPlan(ctx, root, plan.ID)
	if items[0].Version != 1 {
		t.Fatalf("o plano deveria seguir na versão 1, obtida %d", items[0].Version)
	}
	if items[0].Title != "Cadastrar cupom" {
		t.Errorf("o conteúdo deveria ser o da versão fixada, obtido %q", items[0].Title)
	}
	if !items[0].Outdated() {
		t.Error("o item deveria ser marcado como desatualizado")
	}

	// Sincronizar leva o item para a versão nova.
	if err := svc.SyncPlanItem(ctx, root, plan.ID, testCase.ID); err != nil {
		t.Fatalf("SyncPlanItem: %v", err)
	}

	_, items, _, _ = svc.GetTestPlan(ctx, root, plan.ID)
	if items[0].Version != 2 {
		t.Fatalf("depois de sincronizar, esperada a versão 2, obtida %d", items[0].Version)
	}
	if items[0].Outdated() {
		t.Error("o item não deveria mais estar desatualizado")
	}
	if len(items) != 1 {
		t.Errorf("sincronizar não pode duplicar o item, obtidos %d", len(items))
	}
}

func TestAddCaseWithExplicitVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	testCase, v1 := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")

	v2, _ := svc.NewDraftFrom(ctx, root, testCase.ID, v1.ID)
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, v2.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	// Fixar de propósito a versão antiga, que agora está obsoleta.
	if err := svc.AddCaseToPlan(ctx, root, plan.ID, testCase.ID, v1.ID); err != nil {
		t.Fatalf("AddCaseToPlan: %v", err)
	}

	_, items, _, _ := svc.GetTestPlan(ctx, root, plan.ID)
	if items[0].Version != 1 {
		t.Fatalf("esperada a versão 1 fixada, obtida %d", items[0].Version)
	}

	// Versão de outro caso não pode ser fixada.
	outro, _ := readyCase(t, svc, root, project.ID, suite.ID, "Consultar cupom")
	if err := svc.AddCaseToPlan(ctx, root, plan.ID, outro.ID, v1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("esperado ErrNotFound, obtido %v", err)
	}
}

func TestRemoveCaseFromPlan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	testCase, _ := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")

	if err := svc.AddCaseToPlan(ctx, root, plan.ID, testCase.ID, 0); err != nil {
		t.Fatalf("AddCaseToPlan: %v", err)
	}
	if err := svc.RemoveCaseFromPlan(ctx, root, plan.ID, testCase.ID); err != nil {
		t.Fatalf("RemoveCaseFromPlan: %v", err)
	}

	_, items, _, _ := svc.GetTestPlan(ctx, root, plan.ID)
	if len(items) != 0 {
		t.Fatalf("o plano deveria ficar vazio, obtidos %d itens", len(items))
	}
}

func TestReadyCasesForPlanExcludesAlreadyAdded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")

	primeiro, _ := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")
	readyCase(t, svc, root, project.ID, suite.ID, "Consultar cupom")
	// Um rascunho, que não deve aparecer.
	if _, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho")); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	disponiveis, err := svc.ReadyCasesForPlan(ctx, root, plan.ID)
	if err != nil {
		t.Fatalf("ReadyCasesForPlan: %v", err)
	}
	if disponiveis.Total != 2 {
		t.Fatalf("esperados 2 casos prontos, obtidos %d", disponiveis.Total)
	}

	if err := svc.AddCaseToPlan(ctx, root, plan.ID, primeiro.ID, 0); err != nil {
		t.Fatalf("AddCaseToPlan: %v", err)
	}

	disponiveis, _ = svc.ReadyCasesForPlan(ctx, root, plan.ID)
	if disponiveis.Total != 1 {
		t.Fatalf("o caso já incluído não deveria aparecer, obtidos %d", disponiveis.Total)
	}
}

func TestPlanPermissions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	membro := newMember(t, svc, root, "Membro", "membro@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, membro.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	testCase, _ := readyCase(t, svc, root, project.ID, suite.ID, "Cadastrar cupom")

	// Leitor só lê.
	if _, err := svc.CreateTestPlan(ctx, leitor, project.ID, "Outro", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if err := svc.AddCaseToPlan(ctx, leitor, plan.ID, testCase.ID, 0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, _, _, err := svc.GetTestPlan(ctx, leitor, plan.ID); err != nil {
		t.Fatalf("o leitor deveria conseguir abrir o plano: %v", err)
	}

	// Membro monta o plano, mas não o exclui.
	if err := svc.AddCaseToPlan(ctx, membro, plan.ID, testCase.ID, 0); err != nil {
		t.Fatalf("AddCaseToPlan: %v", err)
	}
	if err := svc.DeleteTestPlan(ctx, membro, plan.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("excluir deveria ser só do Admin, obtido %v", err)
	}
	if err := svc.DeleteTestPlan(ctx, root, plan.ID); err != nil {
		t.Fatalf("DeleteTestPlan: %v", err)
	}
}

func TestInactivePlansAreFiltered(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	if _, err := svc.UpdateTestPlan(ctx, root, plan.ID, "Regressivo", "Ciclo antigo", false); err != nil {
		t.Fatalf("UpdateTestPlan: %v", err)
	}

	ativos, err := svc.ListTestPlans(ctx, root, project.ID, true)
	if err != nil {
		t.Fatalf("ListTestPlans: %v", err)
	}
	if len(ativos) != 0 {
		t.Errorf("plano inativo não deveria aparecer entre os ativos, obtidos %d", len(ativos))
	}

	todos, _ := svc.ListTestPlans(ctx, root, project.ID, false)
	if len(todos) != 1 {
		t.Errorf("o plano deveria continuar cadastrado, obtidos %d", len(todos))
	}
}
