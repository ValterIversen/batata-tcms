package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func bugInput(title string) service.BugInput {
	return service.BugInput{
		Title:       title,
		Description: "O cupom não é salvo",
		Steps:       "1. Abrir a tela\n2. Salvar",
		Actual:      "Erro 500",
		Expected:    "Cupom salvo",
		Severity:    domain.SeverityHigh,
		Status:      domain.BugOpen,
		Environment: "Staging",
	}
}

func TestCreateBug(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	bug, err := svc.CreateBug(ctx, root, project.ID, bugInput("Erro ao salvar cupom"))
	if err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	if bug.Seq != 1 {
		t.Errorf("esperado seq 1, obtido %d", bug.Seq)
	}
	if bug.ReporterID == nil || *bug.ReporterID != root.ID {
		t.Error("quem abriu o bug deveria ficar registrado")
	}
	if domain.BugKey(project.Key, bug.Seq) != "APP-B1" {
		t.Errorf("identificador inesperado: %s", domain.BugKey(project.Key, bug.Seq))
	}

	// O segundo bug do projeto recebe o número seguinte.
	segundo, err := svc.CreateBug(ctx, root, project.ID, bugInput("Outro erro"))
	if err != nil {
		t.Fatalf("CreateBug: %v", err)
	}
	if segundo.Seq != 2 {
		t.Errorf("esperado seq 2, obtido %d", segundo.Seq)
	}
}

func TestCreateBugValidates(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	in := bugInput("")
	in.Severity = "urgentíssimo"
	in.Status = "qualquer"

	_, err := svc.CreateBug(ctx, root, project.ID, in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("esperado ValidationError, obtido %v", err)
	}
	for _, field := range []string{"title", "severity", "status"} {
		if _, ok := verr.Fields[field]; !ok {
			t.Errorf("campo %q deveria estar inválido", field)
		}
	}
}

func TestBugRejectsUnsafeExternalLink(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	in := bugInput("Erro")
	in.ExternalLink = "javascript:alert(1)"

	_, err := svc.CreateBug(ctx, root, project.ID, in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["external_link"] != "err.link" {
		t.Fatalf("esperado err.link, obtido %v", err)
	}

	// Links http e https passam.
	in.ExternalLink = "https://github.com/valteriversen/batata-tcms/issues/1"
	if _, err := svc.CreateBug(ctx, root, project.ID, in); err != nil {
		t.Fatalf("link válido deveria passar: %v", err)
	}
}

func TestBugDraftFromFailedResult(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{
		Status:  domain.ResultFailed,
		Comment: "Deu erro 500 ao salvar",
	}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}

	draft, project, err := svc.BugDraftFromResult(ctx, root, execution.ID, cases[0].ID)
	if err != nil {
		t.Fatalf("BugDraftFromResult: %v", err)
	}

	if draft.Title != "Cadastrar cupom" {
		t.Errorf("o título deveria vir do caso, obtido %q", draft.Title)
	}
	// Os passos do caso viram um roteiro numerado.
	if !strings.HasPrefix(draft.Steps, "1. Abrir a tela de cupons") {
		t.Errorf("passos inesperados: %q", draft.Steps)
	}
	if draft.Actual != "Deu erro 500 ao salvar" {
		t.Errorf("o comentário da execução deveria virar o resultado atual, obtido %q", draft.Actual)
	}
	if draft.Expected != "Formulário aberto" {
		t.Errorf("esperado o resultado do último passo, obtido %q", draft.Expected)
	}
	if draft.Environment != "Staging" {
		t.Errorf("o ambiente deveria vir da run, obtido %q", draft.Environment)
	}
	if draft.CaseID != cases[0].ID || draft.ExecutionID != execution.ID {
		t.Error("o rascunho deveria já vir ligado ao caso e à execução")
	}
	if project.Key != "APP" {
		t.Errorf("projeto inesperado: %s", project.Key)
	}

	// Salvando o rascunho, as ligações são gravadas.
	bug, err := svc.CreateBug(ctx, root, project.ID, draft)
	if err != nil {
		t.Fatalf("CreateBug: %v", err)
	}
	if bug.CaseID == nil || *bug.CaseID != cases[0].ID {
		t.Error("o bug deveria ficar ligado ao caso")
	}
	if bug.ExecutionID == nil || *bug.ExecutionID != execution.ID {
		t.Error("o bug deveria ficar ligado à execução")
	}
}

func TestBugReportGroupsBySeverity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	// Três bugs com gravidades diferentes, criados fora de ordem.
	for _, caso := range []struct {
		title    string
		severity domain.Severity
		status   domain.BugStatus
	}{
		{"Bug médio", domain.SeverityMedium, domain.BugOpen},
		{"Bug crítico", domain.SeverityCritical, domain.BugOpen},
		{"Bug baixo", domain.SeverityLow, domain.BugClosed},
	} {
		in := bugInput(caso.title)
		in.Severity = caso.severity
		in.Status = caso.status
		in.ExecutionID = execution.ID
		in.CaseID = cases[0].ID
		if _, err := svc.CreateBug(ctx, root, run.ProjectID, in); err != nil {
			t.Fatalf("CreateBug(%s): %v", caso.title, err)
		}
	}

	// Um bug solto, sem execução, que não deve entrar no relatório.
	if _, err := svc.CreateBug(ctx, root, run.ProjectID, bugInput("Bug avulso")); err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	report, err := svc.BugReportFor(ctx, root, execution.ID)
	if err != nil {
		t.Fatalf("BugReportFor: %v", err)
	}

	if len(report.Bugs) != 3 {
		t.Fatalf("o relatório deveria trazer 3 bugs da execução, obtidos %d", len(report.Bugs))
	}
	// Os mais graves vêm primeiro.
	if report.Bugs[0].Severity != domain.SeverityCritical {
		t.Errorf("o crítico deveria vir primeiro, obtido %q", report.Bugs[0].Severity)
	}
	if report.Bugs[2].Severity != domain.SeverityLow {
		t.Errorf("o baixo deveria vir por último, obtido %q", report.Bugs[2].Severity)
	}

	if report.Summary.Total != 3 {
		t.Errorf("total esperado 3, obtido %d", report.Summary.Total)
	}
	if report.Summary.BySeverity[domain.SeverityCritical] != 1 {
		t.Errorf("contagem por gravidade inesperada: %v", report.Summary.BySeverity)
	}
	// Dois abertos contam como pendentes; o fechado, não.
	if report.Summary.PendingCount != 2 {
		t.Errorf("pendentes esperado 2, obtido %d", report.Summary.PendingCount)
	}
	if report.Run.Name != run.Name || report.Execution.ID != execution.ID {
		t.Error("o relatório deveria identificar a run e a execução")
	}
}

func TestListBugsFilters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	maria := newMember(t, svc, root, "Maria", "maria@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, maria.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	critico := bugInput("Erro crítico no checkout")
	critico.Severity = domain.SeverityCritical
	critico.AssigneeID = maria.ID
	if _, err := svc.CreateBug(ctx, root, project.ID, critico); err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	resolvido := bugInput("Texto do botão errado")
	resolvido.Severity = domain.SeverityLow
	resolvido.Status = domain.BugResolved
	if _, err := svc.CreateBug(ctx, root, project.ID, resolvido); err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	todos, err := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{})
	if err != nil {
		t.Fatalf("ListBugs: %v", err)
	}
	if len(todos) != 2 {
		t.Fatalf("esperados 2 bugs, obtidos %d", len(todos))
	}
	// Abertos vêm antes de resolvidos.
	if todos[0].Status != domain.BugOpen {
		t.Errorf("o aberto deveria vir primeiro, obtido %q", todos[0].Status)
	}

	porStatus, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{Status: domain.BugResolved})
	if len(porStatus) != 1 {
		t.Errorf("filtro por status falhou: %d resultados", len(porStatus))
	}

	porGravidade, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{Severity: domain.SeverityCritical})
	if len(porGravidade) != 1 {
		t.Errorf("filtro por gravidade falhou: %d resultados", len(porGravidade))
	}

	porResponsavel, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{AssigneeID: maria.ID})
	if len(porResponsavel) != 1 || porResponsavel[0].AssigneeName != "Maria" {
		t.Errorf("filtro por responsável falhou: %d resultados", len(porResponsavel))
	}

	porTexto, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{Query: "checkout"})
	if len(porTexto) != 1 {
		t.Errorf("busca por texto falhou: %d resultados", len(porTexto))
	}

	porNumero, _ := svc.ListBugs(ctx, root, project.ID, domain.BugFilter{Query: "2"})
	if len(porNumero) != 1 || porNumero[0].Seq != 2 {
		t.Errorf("busca pelo número falhou: %d resultados", len(porNumero))
	}
}

func TestBugPermissions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	membro := newMember(t, svc, root, "QA", "membro@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, membro.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	bug, err := svc.CreateBug(ctx, membro, project.ID, bugInput("Erro encontrado pelo QA"))
	if err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	// Leitor não abre nem edita, mas consulta.
	if _, err := svc.CreateBug(ctx, leitor, project.ID, bugInput("Tentativa")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, err := svc.UpdateBug(ctx, leitor, bug.ID, bugInput("Alterado")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, _, err := svc.GetBug(ctx, leitor, bug.ID); err != nil {
		t.Fatalf("o leitor deveria conseguir ver o bug: %v", err)
	}

	// Excluir de vez é de quem gerencia o projeto.
	if err := svc.DeleteBug(ctx, membro, bug.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("QA não deveria excluir, obtido %v", err)
	}
	if err := svc.DeleteBug(ctx, root, bug.ID); err != nil {
		t.Fatalf("DeleteBug: %v", err)
	}

	// Quem não participa do projeto não enxerga nada.
	deFora := newMember(t, svc, root, "De fora", "fora@batata.test")
	if _, err := svc.ListBugs(ctx, deFora, project.ID, domain.BugFilter{}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}

func TestUpdateBugKeepsLinks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")

	in := bugInput("Erro ao salvar")
	in.CaseID = cases[0].ID
	in.ExecutionID = execution.ID
	bug, err := svc.CreateBug(ctx, root, run.ProjectID, in)
	if err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	// Ao editar, o formulário não manda as ligações — elas devem permanecer.
	atualizado := bugInput("Erro ao salvar cupom por valor")
	atualizado.Status = domain.BugResolved
	if _, err := svc.UpdateBug(ctx, root, bug.ID, atualizado); err != nil {
		t.Fatalf("UpdateBug: %v", err)
	}

	recarregado, _, err := svc.GetBug(ctx, root, bug.ID)
	if err != nil {
		t.Fatalf("GetBug: %v", err)
	}
	if recarregado.Status != domain.BugResolved {
		t.Errorf("status não atualizado: %q", recarregado.Status)
	}
	if recarregado.CaseID == nil || *recarregado.CaseID != cases[0].ID {
		t.Error("a ligação com o caso deveria ser preservada")
	}
	if recarregado.ExecutionID == nil || *recarregado.ExecutionID != execution.ID {
		t.Error("a ligação com a execução deveria ser preservada")
	}
}
