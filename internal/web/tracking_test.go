package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// upload envia um formulário com arquivos, como o navegador.
func (b *browser) upload(from, path string, form url.Values, field string, uploads map[string][]byte) (int, string) {
	b.t.Helper()
	_, page := b.get(from)
	if match := csrfField.FindStringSubmatch(page); match != nil {
		form.Set("_csrf", match[1])
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, values := range form {
		for _, value := range values {
			_ = writer.WriteField(key, value)
		}
	}
	for name, content := range uploads {
		part, _ := writer.CreateFormFile(field, name)
		_, _ = part.Write(content)
	}
	writer.Close()

	res, err := b.http.Post(b.base+path, writer.FormDataContentType(), &body)
	if err != nil {
		b.t.Fatalf("POST %s: %v", path, err)
	}
	defer res.Body.Close()
	content, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(content)
}

// enter cria uma pessoa com o perfil no projeto e entra com ela.
func (b *browser) enter(svc *service.Services, root domain.User, projectID int64, profile string) domain.User {
	b.t.Helper()
	ctx := context.Background()
	user, temp, err := svc.CreateUser(ctx, root, service.CreateUserInput{
		Name: "Pessoa " + profile, Email: strings.ToLower(profile) + "@batata.test",
		ProjectID: projectID, ProfileID: profileID(b.t, svc, profile),
	})
	if err != nil {
		b.t.Fatal(err)
	}
	if err := svc.ChangePassword(ctx, user.ID, temp, testPassword); err != nil {
		b.t.Fatal(err)
	}
	b.login(user.Email, testPassword)
	return user
}

var attachmentLink = regexp.MustCompile(`/attachments/\d+`)

// O caminho de um defeito: registrar com evidências, corrigir e retestar.
func TestBugWithEvidenceFromReportToRetest(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, "QA")
	bugs := fmt.Sprintf("/projects/%d/bugs", project.ID)

	video := bytes.Repeat([]byte("quadro"), 1000)
	status, page := b.upload(bugs+"/new", bugs, url.Values{
		"title": {"Cupom vencido é aceito"}, "severity": {"high"}, "status": {"open"}, "tags": {"Cupom, checkout"}, "found_version": {"3.2.0"},
	}, "files", map[string][]byte{"gravacao.mp4": video, "pedidos.csv": []byte("id\n1\n")})
	if status != http.StatusOK {
		t.Fatalf("criar bug: status %d", status)
	}
	for _, want := range []string{"<video", "gravacao.mp4", "pedidos.csv", ">cupom<", ">checkout<", "3.2.0", "Registrado", "Mudar a situação para"} {
		if !strings.Contains(page, want) {
			t.Errorf("o detalhe do bug deveria mostrar %q", want)
		}
	}

	// O navegador pede o vídeo em trechos.
	src := regexp.MustCompile(`<video[^>]*src="(/attachments/\d+)"`).FindStringSubmatch(page)
	if src == nil {
		t.Fatal("vídeo sem endereço")
	}
	req, _ := http.NewRequest(http.MethodGet, b.base+src[1], nil)
	req.Header.Set("Range", "bytes=6-11")
	res, err := b.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || string(part) != "quadro" || res.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("trecho do vídeo: status %d, %q, %s", res.StatusCode, part, res.Header.Get("Content-Type"))
	}

	bug := fmt.Sprintf("%s/%d", bugs, lastBug(t, svc, root, project.ID).ID)
	_, page = b.submit(bug, bug+"/status", url.Values{"status": {"resolved"}, "fixed_version": {"3.2.1"}})
	for _, want := range []string{"Passou: fechar o bug", "Falhou: reabrir", "3.2.1"} {
		if !strings.Contains(page, want) {
			t.Errorf("o bug resolvido deveria mostrar %q", want)
		}
	}
	if _, list := b.get(bugs); !strings.Contains(list, "Para retestar") {
		t.Error("a lista deveria levar aos bugs que esperam reteste")
	}
	_, page = b.submit(bug, bug+"/status", url.Values{"status": {"open"}, "note": {"Ainda aceita o cupom"}})
	if !strings.Contains(page, "Reaberto") || !strings.Contains(page, "Ainda aceita o cupom") {
		t.Error("o histórico deveria mostrar a reabertura e o motivo")
	}
}

func lastBug(t *testing.T, svc *service.Services, root domain.User, projectID int64) domain.Bug {
	t.Helper()
	bugs, err := svc.ListBugs(context.Background(), root, projectID, domain.BugFilter{})
	if err != nil {
		t.Fatal(err)
	}
	last := bugs[0]
	for _, bug := range bugs {
		if bug.ID > last.ID {
			last = bug
		}
	}
	return last
}

// O desenvolvedor entra como Leitor: vê as evidências e as contas de teste, mas
// não muda nada, nem chamando o endereço direto.
func TestViewerReadsEverythingAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, pages := demo(t, svc, root)
	bug := lastBug(t, svc, root, project.ID)
	attachment, err := svc.AttachToBug(ctx, root, bug.ID, strings.NewReader("imagem"), "tela.png", "")
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := svc.ListTestAccounts(ctx, root, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	b.enter(svc, root, project.ID, "Leitor")
	p := fmt.Sprintf("/projects/%d", project.ID)

	_, page := b.get(fmt.Sprintf("%s/bugs/%d", p, bug.ID))
	if !attachmentLink.MatchString(page) || strings.Contains(page, "Reteste</h3>") || strings.Contains(page, "/delete") {
		t.Error("o Leitor deveria ver a evidência e nenhuma ação")
	}
	if _, page := b.get(p + "/accounts"); !strings.Contains(page, accountPassword) || strings.Contains(page, `name="login"`) {
		t.Error("o Leitor deveria ver as contas sem o formulário")
	}

	account := fmt.Sprintf("%s/accounts/%d", p, accounts[0].ID)
	for path, form := range map[string]url.Values{
		fmt.Sprintf("/attachments/%d/delete", attachment.ID): {},
		fmt.Sprintf("%s/bugs/%d/status", p, bug.ID):          {"status": {"closed"}},
		p + "/accounts":     {"name": {"Nova"}, "login": {"nova"}},
		account:             {"name": {"Trocada"}, "login": {"trocada"}},
		account + "/delete": {},
	} {
		if status, _ := b.submit("/account", path, form); status != http.StatusForbidden && status != http.StatusNotFound {
			t.Errorf("%s: o Leitor deveria ser barrado, veio %d", path, status)
		}
	}
	if after := lastBug(t, svc, root, project.ID); after.Status != bug.Status {
		t.Error("o Leitor mudou a situação do bug")
	}

	// A senha aparece para quem lê ou executa, e não vai para o que se exporta.
	for _, path := range pages {
		if strings.HasSuffix(path, "/report") || strings.Contains(path, "/summary") || strings.HasSuffix(path, ".csv") {
			if _, body := b.get(path); strings.Contains(body, accountPassword) {
				t.Errorf("%s: mostra a senha da conta de teste", path)
			}
		}
	}
}

// Quem é responsável pelo bug, sem gerenciar os outros: na tela ou com o token
// dele, só avisa que começou e que corrigiu.
func TestAssigneeMarksOwnBugAsResolved(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	dev := b.enter(svc, root, project.ID, "Leitor")
	_, token, err := svc.CreateAPIToken(ctx, dev, "Agente do dev")
	if err != nil {
		t.Fatal(err)
	}
	agent := apiClient{t: t, base: b.base, token: token}

	for range 2 {
		if _, err := svc.CreateBug(ctx, root, project.ID, service.BugInput{
			Title: "Cupom vencido é aceito", Severity: domain.SeverityHigh, Status: domain.BugOpen, AssigneeID: dev.ID, Tags: "cupom",
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Pela tela: os dois botões, e nenhum link de edição.
	bug := lastBug(t, svc, root, project.ID)
	path := fmt.Sprintf("/projects/%d/bugs/%d", project.ID, bug.ID)
	_, page := b.get(path)
	if strings.Count(page, `name="status"`) != 2 || !strings.Contains(page, `value="in_progress"`) || !strings.Contains(page, `value="resolved"`) || strings.Contains(page, path+"/edit") {
		t.Error("o dev deveria ver só os botões Em andamento e Resolvido")
	}
	b.submit(path, path+"/status", url.Values{"status": {"resolved"}, "fixed_version": {"3.2.1"}})
	if bug = lastBug(t, svc, root, project.ID); bug.Status != domain.BugResolved || bug.FixedVersion != "3.2.1" {
		t.Errorf("pela tela: %s, versão %q", bug.Status, bug.FixedVersion)
	}
	if _, page = b.get(path); strings.Contains(page, `name="status"`) {
		t.Error("o reteste é do QA")
	}

	// Pela API, a mesma regra.
	agent.call("PATCH", "/projects/APP/bugs/APP-B2", map[string]any{"status": "resolved", "severity": "low"}, 403)
	agent.call("PATCH", "/projects/APP/bugs/APP-B2", map[string]any{"status": "resolved", "fixed_version": "3.2.1", "note": "Corrigido"}, 200)
	agent.call("PATCH", "/projects/APP/bugs/APP-B2", map[string]any{"status": "closed"}, 403)
}

func TestTestAccountForm(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, "QA")
	path := fmt.Sprintf("/projects/%d/accounts", project.ID)

	_, page := b.submit(path, path, url.Values{"name": {"CLIENTE"}, "login": {"outro@exemplo.test"}, "password": {"x"}})
	if !strings.Contains(page, "Já existe uma conta de teste com este nome.") || !strings.Contains(page, "outro@exemplo.test") {
		t.Error("nome repetido deveria reabrir o formulário com o erro e o que foi digitado")
	}
	_, page = b.submit(path, path, url.Values{"name": {"Administrador"}, "login": {"admin@exemplo.test"}, "password": {" com espaço "}})
	if !strings.Contains(page, "admin@exemplo.test") || !strings.Contains(page, "> com espaço <") {
		t.Error("a conta nova deveria aparecer com a senha como foi digitada")
	}
}

// Sem entrar, ninguém ocupa o servidor com arquivos grandes.
func TestUploadLimits(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	bug := fmt.Sprintf("/projects/%d/bugs/%d", project.ID, lastBug(t, svc, root, project.ID).ID)

	big := map[string][]byte{"video.mp4": make([]byte, 5<<20)}
	if status, _ := b.upload("/login", bug+"/attachments", url.Values{}, "file", big); status != http.StatusRequestEntityTooLarge {
		t.Errorf("envio sem sessão: status %d", status)
	}
	b.login(root.Email, testPassword)
	if status, page := b.upload(bug, bug+"/attachments", url.Values{}, "file", big); status != http.StatusOK || !strings.Contains(page, "video.mp4") {
		t.Errorf("envio com sessão: status %d", status)
	}
	big["video.mp4"] = make([]byte, files.MaxSize+2<<20)
	if status, _ := b.upload(bug, bug+"/attachments", url.Values{}, "file", big); status != http.StatusRequestEntityTooLarge {
		t.Errorf("acima do limite: status %d", status)
	}
}

// apiClient fala com a API como um agente de IA.
type apiClient struct {
	t     *testing.T
	base  string
	token string
}

func (c apiClient) call(method, path string, body any, want int) map[string]any {
	c.t.Helper()
	encoded, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.base+"/api/v1"+path, bytes.NewReader(encoded))
	return c.do(req, want)
}

func (c apiClient) attach(path, name string, content []byte, want int) map[string]any {
	c.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", name)
	_, _ = part.Write(content)
	writer.Close()
	req, _ := http.NewRequest(http.MethodPost, c.base+"/api/v1"+path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return c.do(req, want)
}

func (c apiClient) do(req *http.Request, want int) map[string]any {
	c.t.Helper()
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	content, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		c.t.Fatalf("%s %s: esperado %d, veio %d: %s", req.Method, req.URL.Path, want, res.StatusCode, content)
	}
	var out map[string]any
	_ = json.Unmarshal(content, &out)
	return out
}

// dig anda pelo JSON: dig(x, "bugs", 0, "key").
func dig(value any, path ...any) any {
	for _, step := range path {
		switch step := step.(type) {
		case string:
			m, _ := value.(map[string]any)
			value = m[step]
		case int:
			list, _ := value.([]any)
			if step >= len(list) {
				return nil
			}
			value = list[step]
		}
	}
	return value
}

// O caminho inteiro de um agente de IA: ler o projeto, propor um caso, executar
// depois que alguém aprova, registrar o bug com evidência e retestar.
func TestAgentTestsThroughTheAPI(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	editor := b.enter(svc, root, project.ID, "QA")
	_, token, err := svc.CreateAPIToken(ctx, editor, "Agente de IA")
	if err != nil {
		t.Fatal(err)
	}
	agent := apiClient{t: t, base: b.base, token: token}

	overview := agent.call("GET", "/projects/APP", nil, 200)
	if dig(overview, "profile") != "QA" || dig(overview, "permissions", 0) != "cases.manage" || dig(overview, "suites", 0, "path") != "Login" || dig(overview, "plans", 0, "name") != "Regressivo" {
		t.Errorf("resumo do projeto: %v", overview)
	}
	if accounts := agent.call("GET", "/projects/APP/accounts", nil, 200); dig(accounts, "accounts", 0, "password") != accountPassword {
		t.Errorf("contas de teste: %v", accounts)
	}

	created := agent.call("POST", "/projects/APP/cases", map[string]any{
		"suite": "Produto / Cupom", "title": "Cupom vencido", "description": "O cupom não vale depois da data",
		"tags": []string{"cupom"}, "accounts": []string{"Cliente"},
		"steps": []map[string]string{{"action": "Aplicar o cupom", "expected": "Recusa com aviso"}, {"action": "Pagar", "expected": "Cobra o valor cheio"}},
	}, 201)
	key, _ := dig(created, "cases", 0, "key").(string)
	if key != "APP-2" || dig(created, "cases", 0, "status") != "draft" {
		t.Fatalf("caso criado: %v", created)
	}
	if found := agent.call("GET", "/projects/APP/cases?tag=cupom&suite=produto", nil, 200); dig(found, "cases", 0, "key") != key {
		t.Errorf("busca por tag e suíte: %v", found)
	}

	// Enquanto ninguém aprova, o caso não entra em run nenhuma.
	open := map[string]any{"name": "Cupom", "build": "3.3.0", "environment": "Staging", "tag": "cupom"}
	agent.call("POST", "/projects/APP/runs", open, 422)
	testCase, version := caseByKey(t, svc, root, key)
	if err := svc.MarkVersionReady(ctx, root, testCase.ID, version.ID); err != nil {
		t.Fatal(err)
	}
	run := agent.call("POST", "/projects/APP/runs", open, 200)
	execution := fmt.Sprintf("/projects/APP/executions/%v", dig(run, "execution", "id"))

	detail := agent.call("GET", execution+"/cases/"+key, nil, 200)
	if dig(detail, "steps", 1, "action") != "Pagar" || dig(detail, "accounts", 0, "login") != "cliente@exemplo.test" || dig(detail, "result", "status") != "not_run" {
		t.Errorf("caso da execução: %v", detail)
	}
	agent.call("PUT", execution+"/cases/"+key, map[string]any{"status": "failed", "comment": "Aceitou", "steps": []string{"failed", "blocked"}}, 200)
	agent.attach(execution+"/cases/"+key+"/attachments", "gravacao.webm", []byte("video"), 201)

	report := agent.call("POST", "/projects/APP/bugs", map[string]any{
		"title": "Cupom vencido é aceito", "severity": "high", "case": key, "execution_id": dig(run, "execution", "id"), "assignee": editor.Name,
	}, 201)
	bug := "/projects/APP/bugs/" + dig(report, "bugs", 0, "key").(string)
	if dig(report, "bugs", 0, "found_version") != "3.3.0" || dig(report, "bugs", 0, "tags", 0) != "cupom" {
		t.Errorf("o bug deveria herdar versão e tags: %v", report)
	}
	evidence := agent.attach(bug+"/attachments", "tela.png", []byte("imagem"), 201)
	if evidence["mime"] != "image/png" {
		t.Errorf("tipo da evidência: %v", evidence)
	}
	req, _ := http.NewRequest("GET", b.base+evidence["download"].(string), nil)
	agent.do(req, 200)
	if again := agent.call("GET", execution+"/cases/"+key, nil, 200); dig(again, "bugs", 0, "title") != "Cupom vencido é aceito" || dig(again, "result", "steps", 1) != "blocked" {
		t.Errorf("o caso deveria trazer o resultado e o bug já aberto: %v", again)
	}

	agent.call("PATCH", bug, map[string]any{"status": "resolved", "fixed_version": "3.3.1", "assignee": ""}, 200)
	if list := agent.call("GET", "/projects/APP/bugs?status=resolved&tag=cupom", nil, 200); dig(list, "bugs", 0, "title") == nil {
		t.Errorf("bugs para retestar: %v", list)
	}
	closed := agent.call("PATCH", bug, map[string]any{"status": "closed", "note": "Recusou o cupom"}, 200)
	if closed["fixed_version"] != "3.3.1" || closed["assignee"] != "" || dig(closed, "history", 0, "via") != "Agente de IA" || dig(closed, "history", 0, "note") != "Recusou o cupom" {
		t.Errorf("bug fechado: %v", closed)
	}
	agent.call("POST", execution+"/close", nil, 200)
	agent.call("PUT", execution+"/cases/"+key, map[string]any{"status": "passed"}, 409)

	// Na tela, fica claro o que foi feito com o token.
	address, _ := url.Parse(closed["url"].(string))
	if _, page := b.get(address.Path); !strings.Contains(page, "via Agente de IA") {
		t.Error("o histórico do bug deveria citar o token")
	}

	// Erros que o agente precisa entender sozinho.
	problem := agent.call("POST", "/projects/APP/bugs", map[string]any{"title": "Solto", "case": "APP-999"}, 422)
	if dig(problem, "fields", "case") == nil {
		t.Errorf("caso inexistente: %v", problem)
	}
	agent.call("PATCH", bug, map[string]any{"assignee": "Ninguém"}, 422)
	agent.call("POST", "/projects/APP/cases", map[string]any{"titulo": "Campo errado"}, 400)
	agent.call("GET", "/projects/ZZZ", nil, 404)
}

func caseByKey(t *testing.T, svc *service.Services, root domain.User, key string) (domain.TestCase, domain.CaseVersion) {
	t.Helper()
	_, testCase, version, err := svc.CaseByKey(context.Background(), root, "APP", key)
	if err != nil {
		t.Fatal(err)
	}
	return testCase, version
}
