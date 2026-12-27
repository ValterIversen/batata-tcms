package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// projectWithSuite prepara um projeto com uma suíte raiz para os testes.
func projectWithSuite(t *testing.T, svc *service.Services, root domain.User) (domain.Project, domain.Suite) {
	t.Helper()
	ctx := context.Background()

	project, err := svc.CreateProject(ctx, root, "APP", "App Mobile", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	suite, err := svc.CreateSuite(ctx, root, project.ID, nil, "Produto")
	if err != nil {
		t.Fatalf("CreateSuite: %v", err)
	}

	return project, suite
}

func caseInput(title string) service.CaseInput {
	return service.CaseInput{
		Title:         title,
		Preconditions: "Usuário logado",
		Priority:      domain.PriorityHigh,
		Tags:          "regressão, cupom",
		Steps: []domain.Step{
			{Action: "Abrir a tela de cupons", Expected: "Lista carregada"},
			{Action: "Clicar em novo", Expected: "Formulário aberto"},
		},
	}
}

func TestCreateCaseStartsAsDraft(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	testCase, version, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Cadastrar cupom por valor"))
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	if version.Status != domain.StatusDraft {
		t.Errorf("a primeira versão deveria nascer como rascunho, obtido %q", version.Status)
	}
	if version.Version != 1 {
		t.Errorf("esperada versão 1, obtida %d", version.Version)
	}
	if testCase.Seq != 1 {
		t.Errorf("esperado seq 1, obtido %d", testCase.Seq)
	}
	if len(version.Steps) != 2 {
		t.Errorf("esperados 2 passos, obtidos %d", len(version.Steps))
	}
	if len(version.Tags) != 2 {
		t.Errorf("esperadas 2 tags, obtidas %v", version.Tags)
	}

	// O segundo caso do projeto recebe o número seguinte.
	segundo, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Consultar cupom"))
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	if segundo.Seq != 2 {
		t.Errorf("esperado seq 2, obtido %d", segundo.Seq)
	}
}

func TestCreateCaseValidatesContent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	in := caseInput("")
	in.Steps = nil

	_, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("esperado ValidationError, obtido %v", err)
	}
	if verr.Fields["title"] != "err.required" {
		t.Error("o título é obrigatório")
	}
	if verr.Fields["steps"] != "err.steps_required" {
		t.Error("o caso precisa de ao menos um passo")
	}
}

func TestReadyVersionIsImmutable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	testCase, version, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Cadastrar cupom"))
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	// Em rascunho, editar funciona.
	if _, err := svc.UpdateCaseVersion(ctx, root, testCase.ID, version.ID, caseInput("Cadastrar cupom por valor")); err != nil {
		t.Fatalf("UpdateCaseVersion: %v", err)
	}

	if err := svc.MarkVersionReady(ctx, root, testCase.ID, version.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	// Depois de pronta, não.
	if _, err := svc.UpdateCaseVersion(ctx, root, testCase.ID, version.ID, caseInput("Outro título")); !errors.Is(err, service.ErrVersionLocked) {
		t.Fatalf("esperado ErrVersionLocked, obtido %v", err)
	}
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, version.ID); !errors.Is(err, service.ErrVersionLocked) {
		t.Fatalf("marcar como pronta duas vezes deveria falhar, obtido %v", err)
	}
}

// TestVersionActionsRejectMismatchedCase cobre a troca de ids na URL: a versão
// informada precisa pertencer ao caso informado.
func TestVersionActionsRejectMismatchedCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	primeiro, v1, _ := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Primeiro caso"))
	segundo, _, _ := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Segundo caso"))

	// A versão do primeiro caso não pode ser tocada informando o segundo.
	if _, err := svc.UpdateCaseVersion(ctx, root, segundo.ID, v1.ID, caseInput("Invasão")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("editar: esperado ErrNotFound, obtido %v", err)
	}
	if err := svc.MarkVersionReady(ctx, root, segundo.ID, v1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("marcar pronta: esperado ErrNotFound, obtido %v", err)
	}
	if _, err := svc.NewDraftFrom(ctx, root, segundo.ID, v1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("nova versão: esperado ErrNotFound, obtido %v", err)
	}

	// O conteúdo do primeiro caso segue intacto.
	_, version, _, err := svc.GetCase(ctx, root, primeiro.ID, 0)
	if err != nil {
		t.Fatalf("GetCase: %v", err)
	}
	if version.Title != "Primeiro caso" || version.Status != domain.StatusDraft {
		t.Fatalf("o caso não deveria ter sido alterado: %q/%s", version.Title, version.Status)
	}
}

func TestNewDraftFromReadyVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	testCase, v1, _ := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Cadastrar cupom"))
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, v1.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	v2, err := svc.NewDraftFrom(ctx, root, testCase.ID, v1.ID)
	if err != nil {
		t.Fatalf("NewDraftFrom: %v", err)
	}

	if v2.Version != 2 || v2.Status != domain.StatusDraft {
		t.Fatalf("esperada versão 2 em rascunho, obtida %d/%s", v2.Version, v2.Status)
	}
	// O conteúdo é copiado da versão anterior.
	if v2.Title != "Cadastrar cupom" || len(v2.Steps) != 2 || len(v2.Tags) != 2 {
		t.Errorf("a cópia não trouxe o conteúdo: %+v", v2)
	}

	// Pedir outro rascunho devolve o mesmo, em vez de criar a versão 3.
	again, err := svc.NewDraftFrom(ctx, root, testCase.ID, v1.ID)
	if err != nil {
		t.Fatalf("NewDraftFrom: %v", err)
	}
	if again.ID != v2.ID {
		t.Errorf("deveria reaproveitar o rascunho aberto, obtida versão %d", again.Version)
	}

	// O histórico guarda as duas versões.
	_, _, history, err := svc.GetCase(ctx, root, testCase.ID, 0)
	if err != nil {
		t.Fatalf("GetCase: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("esperadas 2 versões no histórico, obtidas %d", len(history))
	}
}

func TestMarkingReadyRetiresPreviousReady(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	testCase, v1, _ := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Cadastrar cupom"))
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, v1.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	v2, _ := svc.NewDraftFrom(ctx, root, testCase.ID, v1.ID)
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, v2.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	_, _, history, _ := svc.GetCase(ctx, root, testCase.ID, 0)

	byNumber := map[int64]domain.CaseStatus{}
	for _, v := range history {
		byNumber[v.Version] = v.Status
	}

	if byNumber[1] != domain.StatusObsolete {
		t.Errorf("a versão 1 deveria ficar obsoleta, obtido %q", byNumber[1])
	}
	if byNumber[2] != domain.StatusReady {
		t.Errorf("a versão 2 deveria ficar pronta, obtido %q", byNumber[2])
	}
}

func TestViewerCannotEditCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	if _, _, err := svc.CreateCase(ctx, leitor, project.ID, suite.ID, caseInput("Tentativa")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, err := svc.CreateSuite(ctx, leitor, project.ID, nil, "Tentativa"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}

	// Mas consegue ler.
	if _, err := svc.ListCases(ctx, leitor, project.ID, domain.CaseFilter{}); err != nil {
		t.Fatalf("o leitor deveria conseguir listar: %v", err)
	}
}

func TestListCasesFilters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	outra, err := svc.CreateSuite(ctx, root, project.ID, &suite.ID, "Desconto")
	if err != nil {
		t.Fatalf("CreateSuite: %v", err)
	}

	alta := caseInput("Cadastrar cupom por valor")
	if _, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, alta); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	baixa := caseInput("Consultar cupom por ID")
	baixa.Priority = domain.PriorityLow
	baixa.Tags = "consulta"
	pronto, versao, err := svc.CreateCase(ctx, root, project.ID, outra.ID, baixa)
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	if err := svc.MarkVersionReady(ctx, root, pronto.ID, versao.ID); err != nil {
		t.Fatalf("MarkVersionReady: %v", err)
	}

	casos, err := svc.ListCases(ctx, root, project.ID, domain.CaseFilter{})
	if err != nil {
		t.Fatalf("ListCases: %v", err)
	}
	if len(casos) != 2 {
		t.Fatalf("esperados 2 casos, obtidos %d", len(casos))
	}

	// Por suíte.
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{SuiteID: outra.ID})
	if len(casos) != 1 || casos[0].Case.ID != pronto.ID {
		t.Errorf("o filtro por suíte falhou: %d resultados", len(casos))
	}

	// Por status.
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{Status: domain.StatusReady})
	if len(casos) != 1 || casos[0].Version.Status != domain.StatusReady {
		t.Errorf("o filtro por status falhou: %d resultados", len(casos))
	}

	// Por prioridade.
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{Priority: domain.PriorityLow})
	if len(casos) != 1 {
		t.Errorf("o filtro por prioridade falhou: %d resultados", len(casos))
	}

	// Por tag.
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{Tag: "consulta"})
	if len(casos) != 1 {
		t.Errorf("o filtro por tag falhou: %d resultados", len(casos))
	}

	// Por texto no título.
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{Query: "valor"})
	if len(casos) != 1 {
		t.Errorf("a busca por texto falhou: %d resultados", len(casos))
	}

	// Pelo número do caso.
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{Query: "2"})
	if len(casos) != 1 || casos[0].Case.Seq != 2 {
		t.Errorf("a busca pelo número falhou: %d resultados", len(casos))
	}
}

func TestArchiveAndDeleteCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	testCase, _, _ := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Cadastrar cupom"))

	// Excluir antes de arquivar é bloqueado.
	err := svc.DeleteCase(ctx, root, testCase.ID)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["case"] != "err.archive_first" {
		t.Fatalf("esperado err.archive_first, obtido %v", err)
	}

	if err := svc.SetCaseArchived(ctx, root, testCase.ID, true); err != nil {
		t.Fatalf("SetCaseArchived: %v", err)
	}

	casos, _ := svc.ListCases(ctx, root, project.ID, domain.CaseFilter{})
	if len(casos) != 0 {
		t.Errorf("caso arquivado não deveria aparecer, obtidos %d", len(casos))
	}
	casos, _ = svc.ListCases(ctx, root, project.ID, domain.CaseFilter{IncludeArchived: true})
	if len(casos) != 1 {
		t.Errorf("o filtro deveria trazer o arquivado, obtidos %d", len(casos))
	}

	if err := svc.DeleteCase(ctx, root, testCase.ID); err != nil {
		t.Fatalf("DeleteCase: %v", err)
	}
}

func TestMoveCaseBetweenSuites(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	destino, _ := svc.CreateSuite(ctx, root, project.ID, nil, "Checkout")
	testCase, _, _ := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Cadastrar cupom"))

	if err := svc.MoveCase(ctx, root, testCase.ID, destino.ID); err != nil {
		t.Fatalf("MoveCase: %v", err)
	}

	casos, _ := svc.ListCases(ctx, root, project.ID, domain.CaseFilter{SuiteID: destino.ID})
	if len(casos) != 1 {
		t.Fatalf("o caso deveria estar na suíte de destino, obtidos %d", len(casos))
	}

	// Mover para a suíte de outro projeto é barrado.
	outroProjeto, _ := svc.CreateProject(ctx, root, "WEB", "Portal", "")
	suiteDeOutro, _ := svc.CreateSuite(ctx, root, outroProjeto.ID, nil, "Raiz")
	if err := svc.MoveCase(ctx, root, testCase.ID, suiteDeOutro.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}

func TestSuiteRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	filha, _ := svc.CreateSuite(ctx, root, project.ID, &suite.ID, "Desconto")
	neta, _ := svc.CreateSuite(ctx, root, project.ID, &filha.ID, "Cupom")

	// Mover uma suíte para dentro da própria descendência criaria um ciclo.
	err := svc.MoveSuite(ctx, root, suite.ID, &neta.ID)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["parent_id"] != "err.suite_cycle" {
		t.Fatalf("esperado err.suite_cycle, obtido %v", err)
	}

	// Excluir pasta com conteúdo é bloqueado.
	err = svc.DeleteSuite(ctx, root, filha.ID)
	if !errors.As(err, &verr) || verr.Fields["suite"] != "err.suite_not_empty" {
		t.Fatalf("esperado err.suite_not_empty, obtido %v", err)
	}

	// Vazia, pode.
	if err := svc.DeleteSuite(ctx, root, neta.ID); err != nil {
		t.Fatalf("DeleteSuite: %v", err)
	}

	tree, err := svc.SuiteTree(ctx, root, project.ID, false)
	if err != nil {
		t.Fatalf("SuiteTree: %v", err)
	}
	if len(tree) != 1 || len(tree[0].Children) != 1 {
		t.Fatalf("árvore inesperada: %d raízes", len(tree))
	}
}

func TestCaseTypesAreRootOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	membro := newMember(t, svc, root, "Maria", "maria@batata.test")

	tipo, err := svc.CreateCaseType(ctx, root, "End-to-end")
	if err != nil {
		t.Fatalf("CreateCaseType: %v", err)
	}

	if _, err := svc.CreateCaseType(ctx, membro, "Carga"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}

	// Nome repetido, ignorando a caixa, é recusado.
	_, err = svc.CreateCaseType(ctx, root, "end-to-end")
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["name"] != "err.case_type_taken" {
		t.Fatalf("esperado err.case_type_taken, obtido %v", err)
	}

	// Inativar tira da lista de ativos, mas mantém no cadastro.
	if _, err := svc.UpdateCaseType(ctx, root, tipo.ID, "End-to-end", false); err != nil {
		t.Fatalf("UpdateCaseType: %v", err)
	}
	ativos, _ := svc.ListCaseTypes(ctx, true)
	if len(ativos) != 0 {
		t.Errorf("o tipo inativo não deveria aparecer entre os ativos, obtidos %d", len(ativos))
	}
	todos, _ := svc.ListCaseTypes(ctx, false)
	if len(todos) != 1 {
		t.Errorf("o tipo deveria continuar cadastrado, obtidos %d", len(todos))
	}
}
