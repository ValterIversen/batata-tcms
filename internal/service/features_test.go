package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func wantField(t *testing.T, err error, field, key string) {
	t.Helper()
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields[field] != key {
		t.Fatalf("esperado %s=%s, obtido %v", field, key, err)
	}
}

func TestArchiveSuiteTakesEverythingInsideAndBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	// Relógio próprio: é o horário que separa um arquivamento do outro.
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc.WithClock(func() time.Time { return now })

	child, _ := svc.CreateSuite(ctx, root, project.ID, &suite.ID, "Desconto")
	inside, _ := readyCase(t, svc, root, project.ID, child.ID, "Dentro")
	before, _ := readyCase(t, svc, root, project.ID, child.ID, "Arquivado antes")
	if err := svc.SetCaseArchived(ctx, root, before.ID, true); err != nil {
		t.Fatalf("SetCaseArchived: %v", err)
	}

	now = now.Add(time.Hour)
	if err := svc.SetSuiteArchived(ctx, root, suite.ID, true); err != nil {
		t.Fatalf("arquivar: %v", err)
	}

	if tree, _ := svc.SuiteTree(ctx, root, project.ID, false); len(tree) != 0 {
		t.Errorf("a árvore deveria estar vazia, tem %d raízes", len(tree))
	}
	if tree, _ := svc.SuiteTree(ctx, root, project.ID, true); len(tree) != 1 || len(tree[0].Children) != 1 {
		t.Error("com os arquivados à vista, a árvore deveria estar completa")
	}
	if total, _ := svc.CountCases(ctx, root, project.ID, domain.CaseFilter{}); total != 0 {
		t.Errorf("os casos deveriam ter sido arquivados junto, sobraram %d", total)
	}

	// Nada entra nem volta para dentro de uma suíte arquivada.
	wantField(t, svc.SetCaseArchived(ctx, root, inside.ID, false), "suite_id", "err.suite_archived")
	wantField(t, svc.SetSuiteArchived(ctx, root, child.ID, false), "suite_id", "err.suite_archived")
	_, _, err := svc.CreateCase(ctx, root, project.ID, child.ID, caseInput("Novo"))
	wantField(t, err, "suite_id", "err.suite_archived")

	now = now.Add(time.Hour)
	if err := svc.SetSuiteArchived(ctx, root, suite.ID, false); err != nil {
		t.Fatalf("restaurar: %v", err)
	}
	cases, _ := svc.ListCases(ctx, root, project.ID, domain.CaseFilter{})
	if len(cases) != 1 || cases[0].Case.ID != inside.ID {
		t.Errorf("só o caso arquivado com a suíte deveria voltar, voltaram %d", len(cases))
	}
}

func TestBulkCaseActions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	target, _ := svc.CreateSuite(ctx, root, project.ID, nil, "Destino")

	ready, _ := readyCase(t, svc, root, project.ID, suite.ID, "Já pronto")
	draft, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho"))
	if err != nil {
		t.Fatalf("CreateCase: %v", err)
	}
	ids := []int64{ready.ID, draft.ID}

	if done, err := svc.MarkCasesReady(ctx, root, ids); err != nil || done != 1 {
		t.Errorf("só o rascunho deveria mudar: %d, %v", done, err)
	}
	if done, err := svc.MoveCases(ctx, root, ids, target.ID); err != nil || done != 2 {
		t.Errorf("MoveCases: %d, %v", done, err)
	}
	if total, _ := svc.CountCases(ctx, root, project.ID, domain.CaseFilter{SuiteID: target.ID, Status: domain.StatusReady}); total != 2 {
		t.Errorf("esperados 2 casos prontos no destino, obtidos %d", total)
	}

	viewer := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, viewer.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	if _, err := svc.ArchiveCases(ctx, viewer, ids); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("leitor não arquiva, obtido %v", err)
	}
	if done, err := svc.ArchiveCases(ctx, root, ids); err != nil || done != 2 {
		t.Errorf("ArchiveCases: %d, %v", done, err)
	}
}

func TestAddCasesByFilter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	child, _ := svc.CreateSuite(ctx, root, project.ID, &suite.ID, "Desconto")
	other, _ := svc.CreateSuite(ctx, root, project.ID, nil, "Outra")

	readyCase(t, svc, root, project.ID, suite.ID, "Na raiz")
	readyCase(t, svc, root, project.ID, child.ID, "Na subsuíte")
	readyCase(t, svc, root, project.ID, other.ID, "Fora")

	run, _ := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Ciclo"})
	if added, err := svc.AddCasesToRun(ctx, root, run.ID, domain.CaseFilter{SuiteID: suite.ID}); err != nil || added != 2 {
		t.Errorf("a suíte deveria trazer as subsuítes: %d, %v", added, err)
	}
	if added, err := svc.AddCasesToRun(ctx, root, run.ID, domain.CaseFilter{Tag: "cupom"}); err != nil || added != 1 {
		t.Errorf("pela tag, só faltava um: %d, %v", added, err)
	}

	plan, _ := svc.CreateTestPlan(ctx, root, project.ID, "Plano", "")
	if added, err := svc.AddCasesToPlan(ctx, root, plan.ID, domain.CaseFilter{Query: "APP-2"}); err != nil || added != 1 {
		t.Errorf("AddCasesToPlan: %d, %v", added, err)
	}
}

func TestExecutedCaseCannotBeDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)
	if _, err := svc.StartExecution(ctx, root, run.ID, ""); err != nil {
		t.Fatalf("StartExecution: %v", err)
	}
	if err := svc.SetCaseArchived(ctx, root, cases[0].ID, true); err != nil {
		t.Fatalf("SetCaseArchived: %v", err)
	}
	wantField(t, svc.DeleteCase(ctx, root, cases[0].ID), "case", "err.case_has_results")
}

func TestRunAssigneesShareTheCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)

	ana := newMember(t, svc, root, "Ana", "ana@batata.test")
	bia := newMember(t, svc, root, "Bia", "bia@batata.test")
	viewer := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	for user, profile := range map[int64]string{ana.ID: "QA", bia.ID: "QA", viewer.ID: "Leitor"} {
		if err := svc.SetProjectMember(ctx, root, project.ID, user, profileID(t, svc, profile)); err != nil {
			t.Fatalf("SetProjectMember: %v", err)
		}
	}

	in := service.RunInput{Name: run.Name, AssigneeIDs: []int64{viewer.ID}}
	_, err := svc.UpdateRun(ctx, root, run.ID, in)
	wantField(t, err, "assignee_id", "err.assignee_cannot_run")

	in.AssigneeIDs = []int64{ana.ID, bia.ID}
	if _, err := svc.UpdateRun(ctx, root, run.ID, in); err != nil {
		t.Fatalf("UpdateRun: %v", err)
	}
	execution, err := svc.StartExecution(ctx, root, run.ID, "")
	if err != nil {
		t.Fatalf("StartExecution: %v", err)
	}
	_, _, results, _, _ := svc.GetExecution(ctx, root, execution.ID)
	if results[0].AssigneeName != "Ana" || results[1].AssigneeName != "Bia" {
		t.Errorf("esperado Ana e Bia, obtido %q e %q", results[0].AssigneeName, results[1].AssigneeName)
	}

	data, err := svc.Dashboard(ctx, bia)
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if len(data.Executions) != 1 || data.Executions[0].Mine != 1 || data.Executions[0].Execution.Progress.Total != 2 {
		t.Errorf("início inesperado: %+v", data.Executions)
	}
}

// O início mostra só o que a pessoa enxerga.
func TestDashboardRespectsAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)
	if _, err := svc.StartExecution(ctx, root, run.ID, ""); err != nil {
		t.Fatalf("StartExecution: %v", err)
	}
	if _, err := svc.CreateBug(ctx, root, project.ID, bugInput("Erro 500")); err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	outsider := newMember(t, svc, root, "De fora", "fora@batata.test")
	data, err := svc.Dashboard(ctx, outsider)
	if err != nil || len(data.Executions) != 0 || len(data.Bugs) != 0 || len(data.Projects) != 0 {
		t.Errorf("quem está de fora não deveria ver nada: %+v, %v", data, err)
	}
	if data, _ = svc.Dashboard(ctx, root); len(data.Executions) != 1 || len(data.Bugs) != 1 {
		t.Errorf("o Root deveria ver tudo: %+v", data)
	}
}

func TestSubmitResultsWithoutPlan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	readyCase(t, svc, root, project.ID, suite.ID, "Um")
	readyCase(t, svc, root, project.ID, suite.ID, "Dois")
	if _, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Rascunho")); err != nil {
		t.Fatalf("CreateCase: %v", err)
	}

	send := func(keys ...string) service.SubmitResultsOutput {
		t.Helper()
		in := service.SubmitResultsInput{Run: "CI"}
		for _, key := range keys {
			in.Results = append(in.Results, service.SubmitResult{Case: key, Status: domain.ResultPassed})
		}
		out, err := svc.SubmitResults(ctx, root, "APP", in)
		if err != nil {
			t.Fatalf("SubmitResults: %v", err)
		}
		return out
	}

	if out := send("APP-1"); out.Applied != 1 || out.Execution.Progress.Total != 1 {
		t.Errorf("primeiro envio: %+v", out)
	}
	// Um caso novo entra na execução que já estava aberta; o rascunho, não.
	out := send("APP-1", "APP-2", "APP-3")
	if out.Applied != 2 || out.Execution.Number != 1 || out.Execution.Progress.Total != 2 {
		t.Errorf("segundo envio: %+v", out)
	}
	if len(out.Ignored) != 1 || out.Ignored[0] != "APP-3" {
		t.Errorf("o rascunho deveria voltar como ignorado: %v", out.Ignored)
	}
}

// rewriteHost leva qualquer endereço ao servidor de teste, para simular o Slack.
type rewriteHost struct{ target string }

func (r rewriteHost) RoundTrip(req *http.Request) (*http.Response, error) {
	req.URL.Scheme, req.URL.Host = "http", r.target
	return http.DefaultTransport.RoundTrip(req)
}

func TestChatWebhooksUseEachAppFormat(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("i18n: %v", err)
	}

	for hook, field := range map[string]string{
		"https://hooks.slack.com/services/x":     "text",
		"https://discord.com/api/webhooks/1/abc": "content",
	} {
		svc, root := setupWithRoot(t)
		project, _ := projectWithSuite(t, svc, root)

		got := make(chan []byte, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got <- body
		}))
		defer server.Close()

		svc.WithMessages(bundle, "https://tcms.exemplo.com").
			WithWebhooks(&http.Client{Transport: rewriteHost{strings.TrimPrefix(server.URL, "http://")}}, slog.New(slog.DiscardHandler))
		if _, err := svc.CreateWebhook(ctx, root, project.ID, hook, "", nil); err != nil {
			t.Fatalf("CreateWebhook: %v", err)
		}
		if _, err := svc.CreateBug(ctx, root, project.ID, bugInput("<!channel> caiu")); err != nil {
			t.Fatalf("CreateBug: %v", err)
		}

		select {
		case body := <-got:
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatalf("corpo inválido: %v", err)
			}
			text, _ := payload[field].(string)
			if !strings.Contains(text, "APP-B1") || !strings.Contains(text, "https://tcms.exemplo.com/projects/") {
				t.Errorf("%s: texto inesperado %q", hook, text)
			}
			if payload["data"] != nil {
				t.Errorf("%s: o corpo genérico não deveria ir para o chat", hook)
			}
			if field == "text" && strings.Contains(text, "<!channel>") {
				t.Errorf("o título não pode notificar o canal inteiro: %q", text)
			}
			if field == "content" && payload["allowed_mentions"] == nil {
				t.Error("o Discord precisa do bloqueio de menções")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("o webhook não foi entregue")
		}
	}
}

type fakeMailer chan string

func (m fakeMailer) Send(to, _, body string) error {
	m <- to + "\n" + body
	return nil
}

func TestRecoverPasswordByEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	now := time.Now().UTC()
	svc.WithClock(func() time.Time { return now })
	bundle, _ := i18n.Load()
	sent := make(fakeMailer, 10)

	if svc.WithMailer(sent).CanRecoverByEmail() {
		t.Error("sem URL pública, não dá para montar o link")
	}
	svc.WithMessages(bundle, "https://tcms.exemplo.com")

	request := func() string {
		t.Helper()
		if err := svc.RequestPasswordReset(ctx, root.Email); err != nil {
			t.Fatalf("RequestPasswordReset: %v", err)
		}
		select {
		case mail := <-sent:
			match := regexp.MustCompile(`https://tcms\.exemplo\.com/reset-password\?token=(\S+)`).FindStringSubmatch(mail)
			if match == nil {
				t.Fatalf("e-mail sem o link: %q", mail)
			}
			return match[1]
		case <-time.After(3 * time.Second):
			t.Fatal("o e-mail não saiu")
			return ""
		}
	}

	// Conta inexistente: mesma resposta, nenhum envio.
	if err := svc.RequestPasswordReset(ctx, "ninguem@batata.test"); err != nil {
		t.Errorf("a resposta não pode revelar quais contas existem: %v", err)
	}

	expired := request()
	now = now.Add(2 * time.Hour)
	if err := svc.ResetPasswordWithLink(ctx, expired, "outra-senha-boa"); !errors.Is(err, service.ErrInvalidResetLink) {
		t.Errorf("link vencido deveria falhar, obtido %v", err)
	}

	token := request()
	wantField(t, svc.ResetPasswordWithLink(ctx, token, "curta"), "new_password", "err.password_min")
	if err := svc.ResetPasswordWithLink(ctx, token, "outra-senha-boa"); err != nil {
		t.Fatalf("ResetPasswordWithLink: %v", err)
	}
	if _, err := svc.Authenticate(ctx, root.Email, "outra-senha-boa", "127.0.0.1"); err != nil {
		t.Errorf("a senha nova deveria funcionar: %v", err)
	}
	if err := svc.ResetPasswordWithLink(ctx, token, "mais-uma-senha"); !errors.Is(err, service.ErrInvalidResetLink) {
		t.Errorf("o link só vale uma vez, obtido %v", err)
	}

	// No quarto pedido seguido, nada é enviado.
	for range 3 {
		request()
	}
	if err := svc.RequestPasswordReset(ctx, root.Email); err != nil {
		t.Fatalf("RequestPasswordReset: %v", err)
	}
	select {
	case <-sent:
		t.Error("o limite de pedidos não foi respeitado")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestDeletingProjectRemovesFiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	dir := t.TempDir()
	storage, err := files.New(dir)
	if err != nil {
		t.Fatalf("files.New: %v", err)
	}
	svc.WithFiles(storage)

	project, run, cases := runWithCases(t, svc, root)
	execution, _ := svc.StartExecution(ctx, root, run.ID, "")
	if _, err := svc.AttachToResult(ctx, root, execution.ID, cases[0].ID, strings.NewReader("a"), "a.txt", "text/plain"); err != nil {
		t.Fatalf("AttachToResult: %v", err)
	}
	if _, err := svc.CreateBug(ctx, root, project.ID, bugInput("Com anexo")); err != nil {
		t.Fatalf("CreateBug: %v", err)
	}
	if _, err := svc.AttachToBugByKey(ctx, root, "APP", "APP-B1", strings.NewReader("b"), "b.txt", "text/plain"); err != nil {
		t.Fatalf("AttachToBugByKey: %v", err)
	}

	count := func() (total int) {
		_ = filepath.WalkDir(dir, func(_ string, entry os.DirEntry, _ error) error {
			if !entry.IsDir() {
				total++
			}
			return nil
		})
		return total
	}
	if got := count(); got != 2 {
		t.Fatalf("esperados 2 arquivos, obtidos %d", got)
	}

	if err := svc.SetProjectArchived(ctx, root, project.ID, true); err != nil {
		t.Fatalf("SetProjectArchived: %v", err)
	}
	if err := svc.DeleteProject(ctx, root, project.ID); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if got := count(); got != 0 {
		t.Errorf("sobraram %d arquivos sem dono", got)
	}
}

// Quem instala costuma usar o sistema sozinho: o Root precisa aparecer entre os
// responsáveis mesmo sem ser membro do projeto.
func TestAssigneesIncludeRoot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	viewer := newMember(t, svc, root, "Desenvolvedor", "dev@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, viewer.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	newMember(t, svc, root, "De fora", "fora@batata.test")

	if people, err := svc.CaseAssignees(ctx, root, project.ID); err != nil || len(people) != 1 || people[0].ID != root.ID {
		t.Errorf("para executar, só o Root: %+v, %v", people, err)
	}
	if people, err := svc.BugAssignees(ctx, viewer, project.ID); err != nil || len(people) != 2 {
		t.Errorf("para bugs, o Root e o leitor: %+v, %v", people, err)
	}
}
