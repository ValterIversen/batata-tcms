package service_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func TestAPITokenLifecycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	token, value, err := svc.CreateAPIToken(ctx, root, "Pipeline do CI")
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	if value == "" || len(value) < 20 {
		t.Fatalf("o token deveria ser longo e aleatório, obtido %q", value)
	}
	if token.Prefix == "" || value[:len(token.Prefix)] != token.Prefix {
		t.Errorf("o prefixo deveria ser o começo do token: %q vs %q", token.Prefix, value)
	}

	// O token autentica o dono.
	user, err := svc.AuthenticateToken(ctx, value)
	if err != nil {
		t.Fatalf("AuthenticateToken: %v", err)
	}
	if user.ID != root.ID {
		t.Fatal("autenticou o usuário errado")
	}

	// O uso fica registrado.
	tokens, err := svc.ListAPITokens(ctx, root)
	if err != nil {
		t.Fatalf("ListAPITokens: %v", err)
	}
	if len(tokens) != 1 || !tokens[0].Used() {
		t.Fatalf("o último uso deveria ter sido registrado: %+v", tokens)
	}

	// Valor errado não autentica.
	if _, err := svc.AuthenticateToken(ctx, value+"x"); !errors.Is(err, service.ErrInvalidToken) {
		t.Fatalf("esperado ErrInvalidToken, obtido %v", err)
	}

	// Revogado para de funcionar.
	if err := svc.RevokeAPIToken(ctx, root, token.ID); err != nil {
		t.Fatalf("RevokeAPIToken: %v", err)
	}
	if _, err := svc.AuthenticateToken(ctx, value); !errors.Is(err, service.ErrInvalidToken) {
		t.Fatalf("token revogado deveria falhar, obtido %v", err)
	}
}

func TestAPITokenBelongsToOwner(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")

	token, _, err := svc.CreateAPIToken(ctx, root, "Do root")
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	if err := svc.RevokeAPIToken(ctx, maria, token.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("ninguém deveria revogar token alheio, obtido %v", err)
	}

	// Cada um só enxerga os próprios tokens.
	dela, err := svc.ListAPITokens(ctx, maria)
	if err != nil {
		t.Fatalf("ListAPITokens: %v", err)
	}
	if len(dela) != 0 {
		t.Fatalf("Maria não tem tokens, obtidos %d", len(dela))
	}
}

func TestTokenOfDeactivatedUserStopsWorking(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")

	_, value, err := svc.CreateAPIToken(ctx, maria, "Pipeline")
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	if _, err := svc.AuthenticateToken(ctx, value); err != nil {
		t.Fatalf("AuthenticateToken: %v", err)
	}

	if err := svc.SetUserActive(ctx, root, maria.ID, false); err != nil {
		t.Fatalf("SetUserActive: %v", err)
	}
	if _, err := svc.AuthenticateToken(ctx, value); !errors.Is(err, service.ErrInvalidToken) {
		t.Fatalf("conta desativada deveria invalidar o token, obtido %v", err)
	}
}

func TestSubmitResultsCreatesRunAndExecution(t *testing.T) {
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

	out, err := svc.SubmitResults(ctx, root, "APP", service.SubmitResultsInput{
		Run:         "CI main",
		Plan:        "Regressivo",
		Environment: "CI",
		Build:       "1.2.3",
		Results: []service.SubmitResult{
			{Case: "APP-1", Status: domain.ResultPassed},
			{Case: "2", Status: domain.ResultFailed, Comment: "Erro 500"},
		},
	})
	if err != nil {
		t.Fatalf("SubmitResults: %v", err)
	}

	if out.Applied != 2 {
		t.Fatalf("esperados 2 resultados aplicados, obtidos %d", out.Applied)
	}
	if len(out.Ignored) != 0 {
		t.Errorf("nada deveria ser ignorado, obtido %v", out.Ignored)
	}
	if out.Run.Name != "CI main" || out.Run.Environment != "CI" || out.Run.Build != "1.2.3" {
		t.Errorf("a run deveria ter sido criada com os dados do pipeline: %+v", out.Run)
	}
	if out.Execution.Number != 1 {
		t.Errorf("esperada a execução 1, obtida %d", out.Execution.Number)
	}
	if out.Execution.Progress.Passed != 1 || out.Execution.Progress.Failed != 1 {
		t.Errorf("progresso inesperado: %+v", out.Execution.Progress)
	}

	// Segunda chamada reaproveita a run e a execução aberta.
	out2, err := svc.SubmitResults(ctx, root, "APP", service.SubmitResultsInput{
		Run:     "ci main", // o nome não diferencia maiúsculas
		Results: []service.SubmitResult{{Case: "APP-2", Status: domain.ResultPassed}},
		Close:   true,
	})
	if err != nil {
		t.Fatalf("SubmitResults: %v", err)
	}
	if out2.Run.ID != out.Run.ID {
		t.Error("a run deveria ter sido reaproveitada pelo nome")
	}
	if out2.Execution.ID != out.Execution.ID {
		t.Error("a execução aberta deveria ter sido reaproveitada")
	}
	if out2.Execution.Open() {
		t.Error("a execução deveria ter sido encerrada")
	}
	if out2.Execution.Progress.Passed != 2 {
		t.Errorf("o segundo envio deveria corrigir o resultado, obtido %+v", out2.Execution.Progress)
	}
}

func TestSubmitResultsIgnoresUnknownCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, cases := runWithCases(t, svc, root)

	out, err := svc.SubmitResults(ctx, root, "APP", service.SubmitResultsInput{
		Run: run.Name,
		Results: []service.SubmitResult{
			{Case: "APP-1", Status: domain.ResultPassed},
			{Case: "APP-999", Status: domain.ResultPassed}, // não existe
			{Case: "lixo", Status: domain.ResultPassed},    // formato inválido
			{Case: "APP-2", Status: "inventado"},           // status inválido
		},
	})
	if err != nil {
		t.Fatalf("SubmitResults: %v", err)
	}

	if out.Applied != 1 {
		t.Fatalf("apenas um resultado deveria ser aplicado, obtidos %d", out.Applied)
	}
	if len(out.Ignored) != 3 {
		t.Fatalf("esperados 3 ignorados, obtidos %v", out.Ignored)
	}
	_ = cases
}

func TestSubmitResultsForcesNewExecution(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	_, run, _ := runWithCases(t, svc, root)

	primeira, err := svc.SubmitResults(ctx, root, "APP", service.SubmitResultsInput{
		Run:     run.Name,
		Results: []service.SubmitResult{{Case: "APP-1", Status: domain.ResultPassed}},
	})
	if err != nil {
		t.Fatalf("SubmitResults: %v", err)
	}

	segunda, err := svc.SubmitResults(ctx, root, "APP", service.SubmitResultsInput{
		Run:          run.Name,
		NewExecution: true,
		Results:      []service.SubmitResult{{Case: "APP-1", Status: domain.ResultFailed}},
	})
	if err != nil {
		t.Fatalf("SubmitResults: %v", err)
	}

	if segunda.Execution.ID == primeira.Execution.ID {
		t.Fatal("deveria ter criado uma execução nova")
	}
	if segunda.Execution.Number != 2 {
		t.Errorf("esperada a execução 2, obtida %d", segunda.Execution.Number)
	}
}

func TestSubmitResultsChecksProjectAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)

	deFora := newMember(t, svc, root, "De fora", "fora@batata.test")
	leitor := newMember(t, svc, root, "Leitor", "leitor@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, leitor.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	in := service.SubmitResultsInput{
		Run:     run.Name,
		Results: []service.SubmitResult{{Case: "APP-1", Status: domain.ResultPassed}},
	}

	// Quem não participa não descobre nem que o projeto existe.
	if _, err := svc.SubmitResults(ctx, deFora, "APP", in); !errors.Is(err, service.ErrUnknownProject) {
		t.Fatalf("esperado ErrUnknownProject, obtido %v", err)
	}
	// Leitor enxerga, mas não escreve.
	if _, err := svc.SubmitResults(ctx, leitor, "APP", in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	// Prefixo inexistente.
	if _, err := svc.SubmitResults(ctx, root, "ZZZ", in); !errors.Is(err, service.ErrUnknownProject) {
		t.Fatalf("esperado ErrUnknownProject, obtido %v", err)
	}
}

func TestCreateBugsInBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	projectWithSuite(t, svc, root)

	bugs, err := svc.CreateBugs(ctx, root, "APP", []service.BugDraft{
		{BugInput: service.BugInput{Title: "Falha no login"}},
		{BugInput: service.BugInput{Title: "Timeout no checkout", Severity: domain.SeverityCritical}},
	})
	if err != nil {
		t.Fatalf("CreateBugs: %v", err)
	}

	if len(bugs) != 2 {
		t.Fatalf("esperados 2 bugs, obtidos %d", len(bugs))
	}
	// Sem gravidade informada, entra como média e aberto.
	if bugs[0].Severity != domain.SeverityMedium || bugs[0].Status != domain.BugOpen {
		t.Errorf("valores padrão não aplicados: %+v", bugs[0])
	}
	if bugs[1].Severity != domain.SeverityCritical {
		t.Errorf("a gravidade informada deveria valer, obtida %q", bugs[1].Severity)
	}
	if bugs[0].Seq != 1 || bugs[1].Seq != 2 {
		t.Errorf("numeração inesperada: %d, %d", bugs[0].Seq, bugs[1].Seq)
	}
}

// TestWebhookIsSignedAndDelivered sobe um servidor de mentira e confere o corpo
// e a assinatura enviados ao encerrar uma execução.
func TestWebhookIsSignedAndDelivered(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, cases := runWithCases(t, svc, root)

	type received struct {
		event     string
		signature string
		body      []byte
	}
	got := make(chan received, 4)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- received{
			event:     r.Header.Get("X-Batata-Event"),
			signature: r.Header.Get("X-Batata-Signature"),
			body:      body,
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	const secret = "segredo-do-webhook"
	if _, err := svc.CreateWebhook(ctx, root, project.ID, server.URL, secret, []domain.WebhookEvent{domain.EventExecutionClosed}); err != nil {
		t.Fatalf("CreateWebhook: %v", err)
	}

	svc.WithWebhooks(server.Client(), slog.New(slog.DiscardHandler))

	execution, _ := svc.StartExecution(ctx, root, run.ID, "")
	if err := svc.RecordResult(ctx, root, execution.ID, cases[0].ID, service.RecordInput{Status: domain.ResultPassed}); err != nil {
		t.Fatalf("RecordResult: %v", err)
	}
	if err := svc.CloseExecution(ctx, root, execution.ID); err != nil {
		t.Fatalf("CloseExecution: %v", err)
	}

	select {
	case delivery := <-got:
		if delivery.event != string(domain.EventExecutionClosed) {
			t.Errorf("evento inesperado: %q", delivery.event)
		}

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(delivery.body)
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if delivery.signature != want {
			t.Errorf("assinatura inválida:\n  obtida  %s\n  esperada %s", delivery.signature, want)
		}

		var payload struct {
			Event string `json:"event"`
			Data  struct {
				Run      string `json:"run"`
				Passed   int    `json:"passed"`
				PassRate int    `json:"pass_rate"`
			} `json:"data"`
		}
		if err := json.Unmarshal(delivery.body, &payload); err != nil {
			t.Fatalf("corpo inválido: %v", err)
		}
		if payload.Data.Run != run.Name || payload.Data.Passed != 1 || payload.Data.PassRate != 100 {
			t.Errorf("corpo inesperado: %+v", payload.Data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("o webhook não foi entregue")
	}
}

func TestWebhookRespectsEventFilterAndPermissions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	chamadas := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chamadas <- r.Header.Get("X-Batata-Event")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Assina apenas o encerramento de execução.
	if _, err := svc.CreateWebhook(ctx, root, project.ID, server.URL, "", []domain.WebhookEvent{domain.EventExecutionClosed}); err != nil {
		t.Fatalf("CreateWebhook: %v", err)
	}
	svc.WithWebhooks(server.Client(), slog.New(slog.DiscardHandler))

	if _, err := svc.CreateBug(ctx, root, project.ID, bugInput("Bug qualquer")); err != nil {
		t.Fatalf("CreateBug: %v", err)
	}

	select {
	case evento := <-chamadas:
		t.Fatalf("não deveria ter avisado sobre %q", evento)
	case <-time.After(300 * time.Millisecond):
		// Nada chegou, que é o esperado.
	}

	// URL inválida é recusada.
	_, err := svc.CreateWebhook(ctx, root, project.ID, "javascript:alert(1)", "", nil)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["url"] != "err.link" {
		t.Fatalf("esperado err.link, obtido %v", err)
	}

	// Membro comum não mexe em webhooks: eles guardam segredos.
	membro := newMember(t, svc, root, "Membro", "membro@batata.test")
	if err := svc.SetProjectMember(ctx, root, project.ID, membro.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	if _, err := svc.ListWebhooks(ctx, membro, project.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
	if _, err := svc.CreateWebhook(ctx, membro, project.ID, server.URL, "", nil); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}
