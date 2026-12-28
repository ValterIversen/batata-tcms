package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newViewer(t *testing.T, svc *service.Services, root domain.User, projectID int64) domain.User {
	t.Helper()
	viewer := newMember(t, svc, root, "Dev Leitor", "dev@batata.test")
	must(t, svc.SetProjectMember(context.Background(), root, projectID, viewer.ID, profileID(t, svc, "Leitor")))
	return viewer
}

func TestBugHistoryFollowsFixRetestAndReopen(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)

	in := bugInput("Cupom vencido é aceito")
	// Bug aberto não tem versão de correção, mesmo que alguém informe.
	in.FixedVersion = "9.9"
	bug, err := svc.CreateBug(ctx, root, project.ID, in)
	must(t, err)
	if bug.FixedVersion != "" {
		t.Errorf("bug aberto com versão de correção %q", bug.FixedVersion)
	}

	if _, err := svc.ChangeBugStatus(ctx, viewer, bug.ID, domain.BugResolved, "3.2.1", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Leitor não muda a situação, veio %v", err)
	}

	agent := root
	agent.Via = "Agente"
	bug, err = svc.ChangeBugStatus(ctx, root, bug.ID, domain.BugResolved, "3.2.1", "Corrigido no cálculo")
	must(t, err)
	if bug.FixedVersion != "3.2.1" {
		t.Errorf("versão da correção: %q", bug.FixedVersion)
	}
	bug, err = svc.ChangeBugStatus(ctx, agent, bug.ID, domain.BugOpen, "", "Ainda aceita")
	must(t, err)
	if bug.FixedVersion != "" {
		t.Errorf("reaberto, o bug deveria perder a versão da correção, tem %q", bug.FixedVersion)
	}
	// Editar sem mudar a situação não é um evento.
	same := service.InputFromBug(bug)
	same.Title = "Cupom vencido ainda é aceito"
	_, err = svc.UpdateBug(ctx, root, bug.ID, same)
	must(t, err)

	events, err := svc.BugHistory(ctx, viewer, bug.ID)
	must(t, err)
	if len(events) != 3 {
		t.Fatalf("esperados 3 eventos, obtidos %+v", events)
	}
	// Do mais recente para o mais antigo, como na tela.
	slices.Reverse(events)
	if !events[0].Created() || events[1].To != domain.BugResolved || events[1].Note != "Corrigido no cálculo" {
		t.Errorf("histórico inesperado: %+v", events)
	}
	if last := events[2]; !last.Reopened() || last.Via != "Agente" || last.UserName != root.Name {
		t.Errorf("o reteste deveria aparecer como reaberto pelo agente: %+v", last)
	}
}

func TestBugTakesVersionAndTagsFromExecution(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, cases := runWithCases(t, svc, root)
	execution, err := svc.StartExecution(ctx, root, run.ID, "3.2.0")
	must(t, err)

	draft, _, err := svc.BugDraftFromResult(ctx, root, execution.ID, cases[0].ID)
	must(t, err)
	if draft.FoundVersion != "3.2.0" || draft.Tags != "cupom, regressão" {
		t.Errorf("rascunho da tela sem versão ou tags: %q %q", draft.FoundVersion, draft.Tags)
	}

	bugs, err := svc.CreateBugs(ctx, root, "APP", []service.BugDraft{{
		BugInput: service.BugInput{Title: "Erro 500", ExecutionID: execution.ID}, Case: domain.CaseKey("APP", cases[0].Seq),
	}})
	must(t, err)
	if bugs[0].FoundVersion != "3.2.0" || !slices.Equal(bugs[0].Tags, []string{"cupom", "regressão"}) {
		t.Errorf("bug da API sem versão ou tags: %+v", bugs[0])
	}

	for name, filter := range map[string]domain.BugFilter{"tag": {Tag: "cupom"}, "versão": {Version: "3.2.0"}, "caso": {CaseID: cases[0].ID}} {
		if found, err := svc.ListBugs(ctx, root, project.ID, filter); err != nil || len(found) != 1 {
			t.Errorf("filtro por %s: %d bugs (%v)", name, len(found), err)
		}
	}
	if found, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{Tag: "checkout"}); len(found) != 0 {
		t.Errorf("a tag errada trouxe %d bugs", len(found))
	}
}

// Uma lista com um bug inválido não pode deixar os outros pela metade: quem
// corrige e reenvia criaria tudo em dobro.
func TestCreateBugsIsAllOrNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	_, err := svc.CreateBugs(ctx, root, "APP", []service.BugDraft{
		{BugInput: service.BugInput{Title: "Certo"}},
		{BugInput: service.BugInput{Title: "Caso errado"}, Case: "APP-99"},
		{BugInput: service.BugInput{Title: "Pessoa errada"}, Assignee: "Ninguém"},
	})
	wantField(t, err, "bugs[1].case", "err.not_found")
	wantField(t, err, "bugs[2].assignee", "err.not_found")
	if bugs, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{}); len(bugs) != 0 {
		t.Errorf("%d bugs criados apesar do erro", len(bugs))
	}
}

func TestTestAccountsArePartOfTheCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)
	other, err := svc.CreateProject(ctx, root, "WEB", "Site", "")
	must(t, err)

	in := service.AccountInput{Name: "Assinante", Login: "assinante@exemplo.test", Password: " com espaço "}
	if _, err := svc.CreateTestAccount(ctx, viewer, project.ID, in); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Leitor não cadastra conta, veio %v", err)
	}
	account, err := svc.CreateTestAccount(ctx, root, project.ID, in)
	must(t, err)
	in.Name = "ASSINANTE"
	_, err = svc.CreateTestAccount(ctx, root, project.ID, in)
	wantField(t, err, "name", "err.account_name_taken")

	foreign, err := svc.CreateTestAccount(ctx, root, other.ID, in)
	must(t, err)
	if err := svc.DeleteTestAccount(ctx, root, project.ID, foreign.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("conta de outro projeto, veio %v", err)
	}

	withAccount := caseInput("Renovar assinatura")
	withAccount.AccountIDs = []int64{account.ID, foreign.ID}
	_, _, err = svc.CreateCase(ctx, root, project.ID, suite.ID, withAccount)
	wantField(t, err, "accounts", "err.not_found")

	withAccount.AccountIDs = []int64{account.ID}
	withAccount.Description, withAccount.TestData = "Confere a renovação", "Plano anual"
	testCase, version, err := svc.CreateCase(ctx, root, project.ID, suite.ID, withAccount)
	must(t, err)
	must(t, svc.MarkVersionReady(ctx, root, testCase.ID, version.ID))

	// A senha muda no cadastro e vale até para versões já congeladas.
	in.Name, in.Password = "Assinante", "nova"
	_, err = svc.UpdateTestAccount(ctx, root, project.ID, account.ID, in)
	must(t, err)
	_, read, _, err := svc.GetCase(ctx, viewer, testCase.ID, 0)
	must(t, err)
	if len(read.Accounts) != 1 || read.Accounts[0].Password != "nova" || read.Description != "Confere a renovação" || read.TestData != "Plano anual" {
		t.Errorf("o Leitor deveria ver a conta com a senha nova: %+v", read)
	}

	// A cópia e o rascunho novo levam a conta junto.
	draft, err := svc.NewDraftFrom(ctx, root, testCase.ID, version.ID)
	must(t, err)
	if _, again, _, _ := svc.GetCase(ctx, root, testCase.ID, draft.ID); len(again.Accounts) != 1 || again.TestData != "Plano anual" {
		t.Errorf("o rascunho novo perdeu dados: %+v", again)
	}

	must(t, svc.DeleteTestAccount(ctx, root, project.ID, account.ID))
	if _, read, _, _ := svc.GetCase(ctx, root, testCase.ID, 0); len(read.Accounts) != 0 {
		t.Error("a conta excluída continua no caso")
	}
}

func TestCreateCasesFromOutside(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)
	_, err := svc.CreateTestAccount(ctx, root, project.ID, service.AccountInput{Name: "Assinante", Login: "a"})
	must(t, err)

	steps := []domain.Step{{Action: "Aplicar", Expected: "Desconto"}}
	drafts := []service.CaseDraft{
		{CaseInput: service.CaseInput{Title: "Cupom válido", Steps: steps, Tags: "cupom"}, Suite: []string{"produto", "Cupom"}, Accounts: []string{"assinante"}},
		{CaseInput: service.CaseInput{Title: "Cupom vencido", Steps: steps}, Suite: []string{"Produto", "Cupom"}},
	}

	bad := append(slices.Clone(drafts), service.CaseDraft{CaseInput: service.CaseInput{Title: "Sem passos"}, Type: "Inexistente"})
	_, err = svc.CreateCases(ctx, root, project.ID, bad)
	for field, key := range map[string]string{"cases[2].steps": "err.steps_required", "cases[2].suite": "err.required", "cases[2].type": "err.not_found"} {
		wantField(t, err, field, key)
	}
	if total, _ := svc.CountCases(ctx, root, project.ID, domain.CaseFilter{}); total != 0 {
		t.Fatalf("%d casos criados apesar do erro", total)
	}
	if _, err := svc.CreateCases(ctx, viewer, project.ID, drafts); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Leitor não cria casos, veio %v", err)
	}

	results, err := svc.CreateCases(ctx, root, project.ID, drafts)
	must(t, err)
	if len(results) != 2 || results[0].Version.Status != domain.StatusDraft || results[0].Version.Priority != domain.PriorityMedium {
		t.Fatalf("casos inesperados: %+v", results)
	}
	// A suíte existente é aproveitada, sem ligar para maiúsculas.
	suites, _ := svc.ListSuitesFlat(ctx, root, project.ID)
	if len(suites) != 2 {
		t.Errorf("esperadas 2 suítes, obtidas %d", len(suites))
	}

	again, err := svc.CreateCases(ctx, root, project.ID, drafts)
	must(t, err)
	if !again[0].Existing || !again[1].Existing || again[0].Case.ID != results[0].Case.ID {
		t.Errorf("reenviar deveria devolver os mesmos casos: %+v", again)
	}

	// Mudar um caso pronto cria um rascunho e preserva a versão aprovada.
	must(t, svc.MarkVersionReady(ctx, root, results[0].Case.ID, results[0].Version.ID))
	_, version, err := svc.SaveCaseDraft(ctx, root, "APP", "APP-1", service.CaseDraft{CaseInput: service.CaseInput{Title: "Cupom válido e ativo", Steps: steps}})
	must(t, err)
	if version.Status != domain.StatusDraft || version.Version != 2 {
		t.Errorf("esperado rascunho na versão 2: %+v", version)
	}
	if _, ready, _, _ := svc.GetCase(ctx, root, results[0].Case.ID, results[0].Version.ID); ready.Title != "Cupom válido" || ready.Status != domain.StatusReady {
		t.Errorf("a versão aprovada mudou: %+v", ready)
	}
}

func TestOpenRunContinuesUntilTheBuildChanges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	readyCase(t, svc, root, project.ID, suite.ID, "Pronto")
	_, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho"))
	must(t, err)

	_, err = svc.OpenRun(ctx, root, "APP", service.OpenRunInput{Name: "Vazia", Cases: []string{"APP-2"}})
	if !errors.Is(err, service.ErrRunEmpty) {
		t.Errorf("run só com rascunho, veio %v", err)
	}

	open := func(build string) service.SubmitResultsOutput {
		t.Helper()
		out, err := svc.OpenRun(ctx, root, "APP", service.OpenRunInput{Name: "Cupom", Build: build, Cases: []string{"APP-1", "APP-2"}})
		must(t, err)
		return out
	}
	first := open("3.2.0")
	if !slices.Equal(first.Ignored, []string{"APP-2"}) || first.Execution.Build != "3.2.0" {
		t.Errorf("abertura inesperada: %+v", first)
	}
	if again := open("3.2.0"); again.Execution.ID != first.Execution.ID {
		t.Error("a mesma versão deveria continuar a execução aberta")
	}
	if next := open("3.2.1"); next.Execution.ID == first.Execution.ID || next.Run.ID != first.Run.ID || next.Execution.Build != "3.2.1" {
		t.Errorf("versão nova deveria abrir outra execução na mesma run: %+v", next.Execution)
	}
	if versions, _ := svc.ListVersions(ctx, root, project.ID); !strings.Contains(strings.Join(versions, " "), "3.2.1") {
		t.Errorf("versões sugeridas: %v", versions)
	}
}

// Quem não gerencia bugs cuida só do que está com ele: avisa que começou e que
// corrigiu.
func TestAssigneeMovesOnlyOwnBug(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	dev := newViewer(t, svc, root, project.ID)
	outsider := newMember(t, svc, root, "De fora", "fora@batata.test")

	in := bugInput("Cupom vencido é aceito")
	in.Tags = "cupom, checkout"
	other, err := svc.CreateBug(ctx, root, project.ID, in)
	must(t, err)
	in.AssigneeID = dev.ID
	bug, err := svc.CreateBug(ctx, root, project.ID, in)
	must(t, err)

	forbidden := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s deveria ser barrado, veio %v", what, err)
		}
	}
	move := func(actor domain.User, id int64, status domain.BugStatus) error {
		_, err := svc.ChangeBugStatus(ctx, actor, id, status, "3.2.1", "")
		return err
	}

	forbidden("resolver o bug de outro", move(dev, other.ID, domain.BugResolved))
	forbidden("resolver sem participar do projeto", move(outsider, bug.ID, domain.BugResolved))
	for _, status := range []domain.BugStatus{domain.BugClosed, domain.BugNotABug} {
		forbidden("ir para "+string(status), move(dev, bug.ID, status))
	}
	// Nem levando outra mudança junto com a situação.
	edited := service.InputFromBug(bug)
	edited.Status, edited.Severity = domain.BugResolved, domain.SeverityLow
	_, err = svc.UpdateBug(ctx, dev, bug.ID, edited)
	forbidden("mudar a gravidade", err)

	must(t, move(dev, bug.ID, domain.BugInProgress))
	bug, err = svc.ChangeBugStatus(ctx, dev, bug.ID, domain.BugResolved, "3.2.1", "Corrigido")
	must(t, err)
	if bug.Status != domain.BugResolved || bug.FixedVersion != "3.2.1" {
		t.Errorf("situação %s, versão %q", bug.Status, bug.FixedVersion)
	}
	history, err := svc.BugHistory(ctx, dev, bug.ID)
	must(t, err)
	if history[0].UserName != dev.Name || history[0].Note != "Corrigido" {
		t.Errorf("histórico: %+v", history[0])
	}

	// Daqui em diante é reteste, que é do QA.
	forbidden("fechar", move(dev, bug.ID, domain.BugClosed))
	forbidden("reabrir", move(dev, bug.ID, domain.BugOpen))
	forbidden("mexer de novo no resolvido", move(dev, bug.ID, domain.BugResolved))
}
