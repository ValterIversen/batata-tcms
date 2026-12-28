package web

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/api"
	"github.com/valteriversen/batata-tcms/internal/assets"
	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/config"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
)

const (
	testPassword = "senha-super-secreta"
	// accountPassword é a senha de uma conta de teste, que só deve aparecer onde
	// alguém lê ou executa o caso.
	accountPassword = "s3nha-da-conta"
)

// browser é um cliente com cookies, como o navegador de alguém.
type browser struct {
	t      *testing.T
	base   string
	http   *http.Client
	routes chi.Routes
}

// newSite sobe a aplicação inteira com uma organização já configurada.
func newSite(t *testing.T) (*service.Services, domain.User, *browser) {
	t.Helper()
	svc, root, b, _ := newSiteDB(t)
	return svc, root, b
}

// newSiteDB é o newSite que também entrega o banco, para quem precisa semear
// muitos dados de uma vez.
func newSiteDB(t *testing.T) (*service.Services, domain.User, *browser, *sql.DB) {
	t.Helper()
	dir := t.TempDir()

	db, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	st := store.New(db)

	storage, err := files.New(filepath.Join(dir, "attachments"))
	if err != nil {
		t.Fatalf("files: %v", err)
	}
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("i18n: %v", err)
	}
	static, err := assets.FS()
	if err != nil {
		t.Fatalf("assets: %v", err)
	}

	log := slog.New(slog.DiscardHandler)
	svc := service.New(st).WithFiles(storage)
	routes := NewServer(svc, bundle, auth.NewManager(st, time.Hour, false), static, log, config.Config{}).
		WithAPI(api.New(svc, log).Routes()).Routes()
	site := httptest.NewServer(routes)
	t.Cleanup(site.Close)

	root, err := svc.Setup(context.Background(), service.SetupInput{
		OrgName: "Batata QA", ColorPrimary: "#7c3aed", ColorSecondary: "#0f172a", ColorAccent: "#16a34a",
		Locale: "pt-BR", RootName: "Root", RootEmail: "root@batata.test", RootPassword: testPassword,
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}

	jar, _ := cookiejar.New(nil)
	return svc, root, &browser{t: t, base: site.URL, http: &http.Client{Jar: jar}, routes: routes.(chi.Routes)}, db
}

func (b *browser) get(path string) (int, string) {
	b.t.Helper()
	res, err := b.http.Get(b.base + path)
	if err != nil {
		b.t.Fatalf("GET %s: %v", path, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

var csrfField = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

// submit abre a tela em from e envia o formulário para path.
func (b *browser) submit(from, path string, form url.Values) (int, string) {
	b.t.Helper()
	_, page := b.get(from)
	if match := csrfField.FindStringSubmatch(page); match != nil {
		form.Set("_csrf", match[1])
	}
	res, err := b.http.PostForm(b.base+path, form)
	if err != nil {
		b.t.Fatalf("POST %s: %v", path, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func (b *browser) login(email, password string) {
	b.t.Helper()
	if _, body := b.submit("/login", "/login", url.Values{"email": {email}, "password": {password}}); strings.Contains(body, `name="password"`) {
		b.t.Fatalf("login de %s falhou", email)
	}
}

// demo cria um projeto com um pouco de tudo e devolve os endereços das telas.
func demo(t *testing.T, svc *service.Services, root domain.User) (domain.Project, []string) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	project, err := svc.CreateProject(ctx, root, "APP", "Aplicativo", "")
	must(err)
	suite, err := svc.CreateSuite(ctx, root, project.ID, nil, "Login")
	must(err)
	account, err := svc.CreateTestAccount(ctx, root, project.ID, service.AccountInput{
		Name: "Cliente", Login: "cliente@exemplo.test", Password: accountPassword, Environment: "Staging", Notes: "Assinatura ativa",
	})
	must(err)
	testCase, version, err := svc.CreateCase(ctx, root, project.ID, suite.ID, service.CaseInput{
		Title: "Entrar com senha válida", Priority: domain.PriorityHigh, Tags: "fumaça",
		Description: "Confere a entrada", TestData: "Pedido 1001", AccountIDs: []int64{account.ID},
		Steps: []domain.Step{{Action: "Informar e-mail e senha", Expected: "Abre o início"}},
	})
	must(err)
	must(svc.MarkVersionReady(ctx, root, testCase.ID, version.ID))
	plan, err := svc.CreateTestPlan(ctx, root, project.ID, "Regressivo", "")
	must(err)
	_, err = svc.AddCasesToPlan(ctx, root, plan.ID, domain.CaseFilter{})
	must(err)
	run, err := svc.CreateRun(ctx, root, project.ID, service.RunInput{Name: "Sprint 1"})
	must(err)
	_, err = svc.AddPlanToRun(ctx, root, run.ID, plan.ID)
	must(err)
	execution, err := svc.StartExecution(ctx, root, run.ID, "3.2.0")
	must(err)
	must(svc.RecordResult(ctx, root, execution.ID, testCase.ID, service.RecordInput{Status: domain.ResultFailed}))
	bug, err := svc.CreateBug(ctx, root, project.ID, service.BugInput{
		Title: "Erro 500 ao entrar", Severity: domain.SeverityHigh, Status: domain.BugOpen, CaseID: testCase.ID, ExecutionID: execution.ID,
		FoundVersion: "3.2.0", Tags: "login",
	})
	must(err)
	_, err = svc.ChangeBugStatus(ctx, root, bug.ID, domain.BugResolved, "3.2.1", "Corrigido")
	must(err)

	docID, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{
		Title: "Entrada", Tags: "fumaça, login", Body: "Como entrar.\n\n## Regras de negócio\n\n- **RN-01** Três tentativas.\n\n## Dúvidas em aberto\n\n| a | b |\n| --- | --- |\n| 1 | 2 |",
	})
	must(err)
	must(svc.UpdateDoc(ctx, root, project.ID, docID, service.DocInput{Title: "Entrada", Tags: "fumaça", Body: "Como entrar.\n\n## Regras\n\n- **RN-01** Cinco tentativas.", Base: 1}))
	agent := root
	agent.Via = "Agente"
	proposals, err := svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{Path: "Entrada", Body: "Outro texto"}, {Path: "Entrada / Senha", Body: "Página nova"}})
	must(err)
	oldID, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Antiga", Body: "x"})
	must(err)
	must(svc.SetDocArchived(ctx, root, project.ID, oldID, true))

	p := fmt.Sprintf("/projects/%d", project.ID)
	d := fmt.Sprintf("%s/docs/%d", p, docID)
	draft := fmt.Sprintf("%s/docs/%d", p, proposals[1].Page.ID)
	e := fmt.Sprintf("%s/runs/%d/executions/%d", p, run.ID, execution.ID)
	return project, []string{
		"/", "/projects", "/projects/new", "/account", "/account/password", "/account/tokens", "/api/docs",
		"/organization", "/users", "/users/new", "/profiles", "/profiles/new", "/profiles/1/edit", "/case-types",
		p, p + "/edit", p + "/webhooks", p + "/reports", p + "/reports?period=1m&version=3.2.0&tag=login", p + "/reports/export.csv",
		p + "/cases", p + "/cases?archived=1&q=APP-1", p + "/cases/new",
		fmt.Sprintf("%s/cases?suite=%d", p, suite.ID),
		fmt.Sprintf("%s/cases/%d", p, testCase.ID),
		p + "/plans", p + "/plans/new", fmt.Sprintf("%s/plans/%d", p, plan.ID), fmt.Sprintf("%s/plans/%d/edit", p, plan.ID),
		p + "/runs", p + "/runs/new", fmt.Sprintf("%s/runs/%d", p, run.ID), fmt.Sprintf("%s/runs/%d/edit", p, run.ID),
		e, e + "/report", e + "/summary", e + "/summary/export.csv",
		p + "/accounts", p + "/tags", p + "/agent", p + "/cases/import", p + "/bugs?tag=login&version=3.2.0",
		fmt.Sprintf("%s?case=%d", e, testCase.ID), fmt.Sprintf("%s/bugs/new?execution=%d&case=%d", p, execution.ID, testCase.ID),
		p + "/docs", p + "/docs?q=tentativas", p + "/docs?tag=nada", p + "/docs?archived=1", p + "/docs/new?template=module", p + "/docs/export.zip", p + "/docs/rules", p + "/docs/rules?tag=fumaça", p + "/cases/new?tags=login:rn-01",
		d, d + "/edit", d + "/edit?proposal=1", d + "/history", d + "/history?version=1", d + "/proposal", draft, draft + "/proposal", draft + "/history",
		fmt.Sprintf("%s/docs/%d", p, oldID),
		p + "/bugs", p + "/bugs/new", fmt.Sprintf("%s/bugs/%d", p, bug.ID), fmt.Sprintf("%s/bugs/%d/edit", p, bug.ID),
	}
}

// Chave de tradução que escapou para a tela, como "cases.title".
var rawKey = regexp.MustCompile(`>\s*(month|count|cases|suites|runs|plans|bugs|bugstatus|exec|docs|reports|common|nav|dashboard|err|login|account|accounts|agent|import|sheet|status|event|tags|rules|perm|profiles|twofactor)\.[a-z_.]+\s*<`)

func TestEveryPageRenders(t *testing.T) {
	svc, root, b := newSite(t)
	_, pages := demo(t, svc, root)
	b.login(root.Email, testPassword)

	for _, path := range pages {
		status, body := b.get(path)
		if status != http.StatusOK {
			t.Errorf("%s: status %d", path, status)
		}
		// Código do template que foi parar no HTML em vez de ser executado.
		if strings.Contains(body, "@templ.") || strings.Contains(body, "{ p.") {
			t.Errorf("%s: trecho de template não avaliado", path)
		}
		if key := rawKey.FindString(body); key != "" {
			t.Errorf("%s: texto sem tradução %q", path, key)
		}
	}

	_, home := b.get("/")
	if !strings.Contains(home, "--org-primary:#7c3aed") {
		t.Error("a paleta da organização não foi aplicada")
	}
	if !strings.Contains(home, "prefers-color-scheme: dark") {
		t.Error("o script do tema não foi incluído")
	}
}

// Quem está fora do projeto recebe 404 em tudo, sem saber se ele existe.
func TestOutsiderSeesNothing(t *testing.T) {
	svc, root, b := newSite(t)
	_, pages := demo(t, svc, root)
	outsider, temp, err := svc.CreateUser(context.Background(), root, service.CreateUserInput{Name: "De fora", Email: "fora@batata.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangePassword(context.Background(), outsider.ID, temp, testPassword); err != nil {
		t.Fatal(err)
	}
	b.login(outsider.Email, testPassword)

	for _, path := range pages {
		if !strings.HasPrefix(path, "/projects/") && path != "/organization" && path != "/case-types" && !strings.HasPrefix(path, "/users") {
			continue
		}
		if status, _ := b.get(path); status != http.StatusNotFound && status != http.StatusForbidden {
			t.Errorf("%s: deveria ser negado, veio %d", path, status)
		}
	}
}

func TestRequestsNeedLoginAndCSRF(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	path := fmt.Sprintf("/projects/%d/suites", project.ID)

	if _, body := b.get("/projects"); !strings.Contains(body, `action="/login"`) {
		t.Error("sem sessão, deveria cair no login")
	}
	b.login(root.Email, testPassword)
	res, err := b.http.PostForm(b.base+path, url.Values{"name": {"Intrusa"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("sem o token CSRF, esperado 403, veio %d", res.StatusCode)
	}
}

// Trocar a senha tira a conta dos outros aparelhos, sem derrubar quem trocou. E o
// banco não guarda o que abriria uma sessão.
func TestChangingPasswordEndsOtherSessions(t *testing.T) {
	_, root, here, db := newSiteDB(t)
	jar, _ := cookiejar.New(nil)
	there := &browser{t: t, base: here.base, http: &http.Client{Jar: jar}}
	here.login(root.Email, testPassword)
	there.login(root.Email, testPassword)

	site, _ := url.Parse(here.base)
	for _, cookie := range jar.Cookies(site) {
		var found int
		if err := db.QueryRow("SELECT count(*) FROM sessions WHERE id = ?", cookie.Value).Scan(&found); err != nil || found != 0 {
			t.Errorf("o cookie %s está legível no banco (%v)", cookie.Name, err)
		}
	}

	next := "outra-senha-secreta"
	_, page := here.submit("/account/password", "/account/password", url.Values{
		"current_password": {testPassword}, "new_password": {next}, "confirm_password": {next},
	})
	contains(t, "quem trocou", page, "Senha alterada", root.Email)
	if _, page := there.get("/account"); !strings.Contains(page, `action="/login"`) {
		t.Error("o outro aparelho continuou dentro da conta")
	}
	there.login(root.Email, next)
}

func TestCaseListPagesAndBulkActions(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	suite, err := svc.CreateSuite(ctx, root, project.ID, nil, "Volume")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range casesPerPage + 5 {
		testCase, _, err := svc.CreateCase(ctx, root, project.ID, suite.ID, service.CaseInput{
			Title: fmt.Sprintf("Caso de volume %03d", i), Priority: domain.PriorityLow,
			Steps: []domain.Step{{Action: "Abrir", Expected: "Abre"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, fmt.Sprint(testCase.ID))
	}
	b.login(root.Email, testPassword)

	list := fmt.Sprintf("/projects/%d/cases?suite=%d", project.ID, suite.ID)
	count := func(path string) int {
		_, body := b.get(path)
		return strings.Count(body, "Caso de volume ")
	}
	first, second := count(list), count(list+"&page=2")
	if first < casesPerPage || second < 5 || second >= first {
		t.Errorf("paginação inesperada: %d e %d", first, second)
	}

	status, _ := b.submit(list, fmt.Sprintf("/projects/%d/cases/bulk", project.ID), url.Values{"action": {"archive"}, "case_ids": ids})
	if status != http.StatusOK {
		t.Errorf("ação em lote: status %d", status)
	}
	if left := count(list); left != 0 {
		t.Errorf("sobraram %d casos depois de arquivar", left)
	}
}

// O pipeline cria o bug e anexa o print em seguida, como faria o curl.
func TestAPIAttachesFileToBug(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	demo(t, svc, root)
	_, token, err := svc.CreateAPIToken(ctx, root, "CI")
	if err != nil {
		t.Fatal(err)
	}

	send := func(bug, field string, content []byte) int {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile(field, "tela.png")
		_, _ = part.Write(content)
		form.Close()
		req, _ := http.NewRequest(http.MethodPost, b.base+"/api/v1/projects/APP/bugs/"+bug+"/attachments", &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", form.FormDataContentType())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if status := send("APP-B1", "file", []byte("imagem")); status != http.StatusCreated {
		t.Errorf("anexo: status %d", status)
	}
	if status := send("APP-B99", "file", []byte("imagem")); status != http.StatusNotFound {
		t.Errorf("bug inexistente: status %d", status)
	}
	if status := send("APP-B1", "outro", []byte("imagem")); status != http.StatusBadRequest {
		t.Errorf("campo errado: status %d", status)
	}
	if status := send("APP-B1", "file", make([]byte, files.MaxSize+2<<20)); status != http.StatusRequestEntityTooLarge {
		t.Errorf("arquivo grande demais: status %d", status)
	}
}

// A documentação e as rotas da API precisam contar a mesma história.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	_, _, b := newSite(t)
	_, body := b.get("/api/v1/openapi.json")
	var spec struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]any `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
		Components map[string]map[string]any `json:"components"`
	}
	if err := json.Unmarshal([]byte(body), &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Paths) == 0 {
		t.Fatal("OpenAPI sem endpoints")
	}
	for _, ref := range regexp.MustCompile(`"\$ref": "#/components/(\w+)/(\w+)"`).FindAllStringSubmatch(body, -1) {
		if spec.Components[ref[1]][ref[2]] == nil {
			t.Errorf("a referência %s/%s não existe", ref[1], ref[2])
		}
	}
	// Sem o formato da resposta, quem lê a documentação adivinha os campos.
	for path, methods := range spec.Paths {
		for method, operation := range methods {
			for code, response := range operation.Responses {
				if strings.HasPrefix(code, "2") && len(response.Content) == 0 {
					t.Errorf("%s %s: a resposta %s não diz o que devolve", method, path, code)
				}
			}
		}
	}

	routes := map[string]bool{}
	err := chi.Walk(api.New(nil, nil).Routes().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route = strings.TrimSuffix(route, "/"); route != "/openapi.json" {
			routes[method+" "+route] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, methods := range spec.Paths {
		for method := range methods {
			delete(routes, strings.ToUpper(method)+" "+path)
		}
	}
	for route := range routes {
		t.Errorf("%s não está na documentação", route)
	}

	for path, methods := range spec.Paths {
		for method := range methods {
			url := b.base + "/api/v1" + regexp.MustCompile(`\{\w+\}`).ReplaceAllString(path, "1")
			req, _ := http.NewRequest(strings.ToUpper(method), url, nil)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			// Sem token, uma rota que existe responde 401.
			if res.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s %s está na documentação, mas respondeu %d", method, path, res.StatusCode)
			}
		}
	}
}
