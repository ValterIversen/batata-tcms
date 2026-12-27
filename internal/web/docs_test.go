package web

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// contains confere vários trechos de uma tela de uma vez.
func contains(t *testing.T, name, body string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(body, part) {
			t.Errorf("%s: faltou %q", name, part)
		}
	}
}

func excludes(t *testing.T, name, body string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(body, part) {
			t.Errorf("%s: não deveria ter %q", name, part)
		}
	}
}

// Escrever na documentação é uma permissão à parte: vale mesmo para quem não mexe
// em casos nem bugs. Excluir de vez fica com quem gerencia o projeto.
func TestWriterCaresForDocs(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, "Leitor")
	docs := fmt.Sprintf("/projects/%d/docs", project.ID)

	_, body := b.get(docs + "/new?template=module")
	contains(t, "modelo", body, "## Regras de negócio", "**RN-01**", `{&#34;name&#34;:&#34;login&#34;}`)

	_, body = b.submit(docs, docs, url.Values{"title": {""}, "body": {"Texto que não pode se perder"}})
	contains(t, "sem título", body, "Texto que não pode se perder", "field-error")

	_, body = b.submit(docs, docs, url.Values{"title": {"Cupom"}, "tags": {"login"}, "body": {"- **RN-01** <b>Um</b> por pedido\r\n"}})
	contains(t, "página", body, "Página publicada.", `<li id="rn-01">`, "Pessoa Leitor")
	excludes(t, "página", body, "<b>Um</b>", "/delete")

	pages, err := svc.ListDocs(ctx, root, project.ID, domain.DocFilter{})
	if err != nil {
		t.Fatal(err)
	}
	coupon := fmt.Sprintf("%s/%d", docs, pages[len(pages)-1].ID)
	b.submit(coupon, coupon+"/archive", url.Values{})
	_, body = b.get(coupon)
	contains(t, "arquivada", body, coupon+"/restore")
	excludes(t, "arquivada", body, coupon+"/delete")
	if status, _ := b.submit(coupon, coupon+"/delete", url.Values{}); status != http.StatusForbidden {
		t.Errorf("excluir de vez: %d", status)
	}
	_, body = b.submit(coupon, coupon+"/restore", url.Values{})
	contains(t, "de volta", body, coupon+"/archive")

	// O bug e o caso do mesmo módulo levam à página.
	bug := lastBug(t, svc, root, project.ID)
	_, body = b.get(fmt.Sprintf("/projects/%d/bugs/%d", project.ID, bug.ID))
	contains(t, "bug", body, `href="`+coupon+`"`)
	testCase, _ := caseByKey(t, svc, root, "APP-1")
	_, body = b.get(fmt.Sprintf("/projects/%d/cases/%d", project.ID, testCase.ID))
	contains(t, "caso", body, ">Entrada</a>")
	excludes(t, "caso", body, coupon)

	// A imagem colada no editor volta como Markdown, e quem lê a página a vê.
	status, markdown := b.upload(coupon+"/edit", docs+"/attachments", url.Values{}, "file", map[string][]byte{"tela.png": []byte("imagem")})
	if status != 200 || !strings.HasPrefix(markdown, "![tela.png](/attachments/") {
		t.Fatalf("imagem: %d %q", status, markdown)
	}
	_, body = b.submit(coupon, docs+"/preview", url.Values{"body": {markdown + "\n<script>alert(1)</script>"}})
	contains(t, "prévia", body, `<img src="/attachments/`)
	excludes(t, "prévia", body, "<script", "<html")
}

func TestDocEditConflictKeepsTheText(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.login(root.Email, testPassword)
	id, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Frete", Body: "Grátis acima de 100"})
	if err != nil {
		t.Fatal(err)
	}
	page := fmt.Sprintf("/projects/%d/docs/%d", project.ID, id)

	// Alguém publica enquanto o formulário está aberto.
	if err := svc.UpdateDoc(ctx, root, project.ID, id, service.DocInput{Title: "Frete", Body: "Grátis acima de 150", Base: 1}); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"title": {"Frete"}, "body": {"Grátis acima de 200"}, "base": {"1"}}
	_, body := b.submit(page, page+"/edit", form)
	contains(t, "conflito", body, "Alguém publicou esta página", "Grátis acima de 150", "Grátis acima de 200</textarea>", `name="base" value="2"`)

	form.Set("base", "2")
	form.Set("note", "Novo valor")
	_, body = b.submit(page, page+"/edit", form)
	contains(t, "publicada", body, "Grátis acima de 200", "Versão 3")

	_, body = b.get(page + "/history?version=2")
	contains(t, "histórico", body, "Novo valor", "Grátis acima de 100", "Grátis acima de 150", page+"/history/2/restore")
	_, body = b.submit(page, page+"/history/1/restore", url.Values{})
	contains(t, "restaurada", body, "A versão antiga voltou a valer.", "Grátis acima de 100", "Versão 4")
	if status, _ := b.get(page + "/history?version=9"); status != http.StatusNotFound {
		t.Errorf("versão inexistente: %d", status)
	}
}

// O caminho de um texto da IA: ela lê, propõe, uma pessoa compara e aprova.
func TestAgentProposesAndPersonApproves(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	// O token é de um Leitor: propor texto não exige editar o projeto.
	dev := b.enter(svc, root, project.ID, "Leitor")
	_, token, err := svc.CreateAPIToken(ctx, dev, "Agente")
	if err != nil {
		t.Fatal(err)
	}
	agent := apiClient{t: t, base: b.base, token: token}

	out := agent.call("GET", "/projects/APP/docs?path=entrada&body=true", nil, 200)
	if dig(out, "total") != 2.0 || dig(out, "docs", 0, "path") != "Entrada" || dig(out, "docs", 0, "pending") != true || dig(out, "docs", 1, "version") != 0.0 || dig(out, "docs", 1, "body") != "" {
		t.Errorf("lista: %v", out)
	}
	out = agent.call("GET", "/projects/APP/docs?q=TENTATIVAS", nil, 200)
	if dig(out, "total") != 1.0 || !strings.Contains(fmt.Sprint(dig(out, "docs", 0, "snippet")), "Cinco tentativas") {
		t.Errorf("busca: %v", out)
	}
	if out = agent.call("GET", "/projects/APP/docs?tag=nada", nil, 200); dig(out, "total") != 0.0 {
		t.Errorf("tag sem páginas: %v", out)
	}

	image := agent.attach("/projects/APP/docs/attachments", "tela.png", []byte("imagem"), 201)
	out = agent.call("POST", "/projects/APP/docs", map[string]any{
		"path": "Checkout / Cupom", "tags": []string{"cupom"}, "note": "Li o código",
		"body": "# Cupom\n\nRN-01 Um por pedido\n\n" + fmt.Sprint(dig(image, "markdown")),
	}, 201)
	if dig(out, "proposed") != 1.0 || dig(out, "docs", 0, "status") != "proposed" {
		t.Fatalf("proposta: %v", out)
	}
	page := fmt.Sprint(dig(out, "docs", 0, "link"))
	id := fmt.Sprint(dig(out, "docs", 0, "id"))
	if got := agent.call("GET", "/projects/APP/docs/"+id, nil, 200); dig(got, "version") != 0.0 || dig(got, "proposal", "via") != "Agente" {
		t.Errorf("página com proposta: %v", got)
	}
	// Outra pessoa não passa por cima da proposta que está esperando.
	out = agent.call("POST", "/projects/APP/docs", map[string]any{"docs": []any{map[string]any{"path": "Entrada", "body": "Outra ideia"}}}, 422)
	if dig(out, "fields", "path") != "err.doc_pending" {
		t.Errorf("proposta de outra pessoa: %v", out)
	}

	_, body := b.get(fmt.Sprintf("/projects/%d/docs", project.ID))
	contains(t, "entrada", body, "Aguardando aprovação", "Checkout / Cupom", "Li o código", "via Agente")
	_, body = b.get(page + "/proposal")
	contains(t, "proposta", body, `<p id="rn-01">`, `<img src="/attachments/`, `value="`)
	proposal := strings.Split(strings.Split(body, `name="proposal" value="`)[1], `"`)[0]

	_, body = b.submit(page, page+"/proposal/approve", url.Values{"proposal": {"999"}})
	contains(t, "proposta trocada", body, "já foi resolvida")
	_, body = b.submit(page, page+"/proposal/approve", url.Values{"proposal": {proposal}})
	contains(t, "aprovada", body, "Proposta aprovada.", "via Agente", "Conferida por Pessoa Leitor", `href="/projects/1/docs/`)
	// Quem volta para uma proposta já resolvida cai na página.
	_, body = b.get(page + "/proposal")
	contains(t, "resolvida", body, "Versão 1")

	out = agent.call("POST", "/projects/APP/docs", map[string]any{"path": "Checkout/Cupom", "body": "RN-01 Um por pedido\n\n" + fmt.Sprint(dig(image, "markdown"))}, 201)
	if dig(out, "unchanged") != 1.0 {
		t.Errorf("texto igual: %v", out)
	}
	agent.call("GET", "/projects/APP/docs/999", nil, 404)
	agent.call("GET", "/projects/APP/docs/xyz", nil, 404)

	req, _ := http.NewRequest("GET", b.base+"/api/v1/projects/APP/docs/export.zip", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	contains(t, "zip", strings.Join(names, "\n"), "entrada.md", "checkout/cupom.md", "anexos/", "README.md")
}

// Uma regra muda no sistema: quem edita marca a mudança, a linha do tempo e o
// histórico mostram o que mudou, o caso escrito antes ganha um aviso, e a IA lê
// tudo pela API.
func TestDocChangeReachesTimelineCaseAndAPI(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	// O relógio anda à mão, para a mudança ficar depois da última edição do caso.
	var ahead atomic.Int64
	svc.WithClock(func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) })
	project, _ := demo(t, svc, root)
	b.login(root.Email, testPassword)
	docs := fmt.Sprintf("/projects/%d/docs", project.ID)
	pages, err := svc.ListDocs(ctx, root, project.ID, domain.DocFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var entry domain.DocPage
	for _, page := range pages {
		if page.Title == "Entrada" {
			entry = page
		}
	}
	page := fmt.Sprintf("%s/%d", docs, entry.ID)

	_, body := b.get(docs + "/changes")
	contains(t, "linha do tempo vazia", body, "Nenhuma mudança registrada")
	_, body = b.get(page + "/edit")
	contains(t, "editor", body, `name="behavior"`, "O sistema passou a funcionar de outro jeito", `<option value="3.2.0">`)

	form := url.Values{
		"title": {"Entrada"}, "tags": {"fumaça"}, "base": {"2"}, "behavior": {"1"}, "system_version": {"3.3.0"},
		"body": {"Como entrar.\n\n## Regras\n\n- **RN-01** Seis tentativas.\n- **RN-02** Bloqueio de 15 minutos."},
	}
	_, body = b.submit(page, page+"/edit", form)
	contains(t, "sem dizer o que mudou", body, "Diga o que mudou no sistema", "Seis tentativas", `value="1" class="mt-0.5 rounded border-line" x-model="behavior" checked`)

	ahead.Store(int64(time.Hour))
	form.Set("note", "Agora são seis tentativas")
	_, body = b.submit(page, page+"/edit", form)
	contains(t, "publicada", body, "Página publicada.", "Mudou no sistema em 3.3.0", page+"/history?version=3")

	// O caso do mesmo módulo foi escrito antes da mudança.
	testCase, version := caseByKey(t, svc, root, "APP-1")
	casePage := fmt.Sprintf("/projects/%d/cases/%d", project.ID, testCase.ID)
	_, body = b.get(casePage)
	contains(t, "caso", body, "mudou em 3.3.0", "Confira se ele continua certo", "Continua certo")
	// Quem conferiu e viu que o caso continua certo tira o aviso.
	_, body = b.submit(casePage, fmt.Sprintf("%s/versions/%d/docs-checked", casePage, version.ID), url.Values{})
	contains(t, "caso conferido", body, "Caso conferido.")
	excludes(t, "caso conferido", body, "mudou em 3.3.0")

	_, body = b.get(docs + "/changes")
	contains(t, "linha do tempo", body, ">3.3.0</span>", "Agora são seis tentativas", "RN-01 alterada", "RN-02 nova", page+"/history?rule=rn-02")
	_, body = b.get(docs + "/changes?version=9.9")
	contains(t, "filtro sem resultado", body, "Nenhuma mudança com estes filtros")
	_, body = b.get(docs)
	contains(t, "entrada da documentação", body, "Mudanças no sistema", "Agora são seis tentativas")

	_, body = b.get(page + "/history?version=3&compare=1")
	contains(t, "comparação livre", body, "Da versão 1 para a 3", "Três tentativas", "Seis tentativas", `<option value="1" selected>`)
	_, body = b.get(page + "/history?rule=rn-01")
	contains(t, "história da regra", body, "Como a RN-01 mudou", "Mudou na versão 3", "Mudou na versão 2", "Entrou na versão 1", "Cinco tentativas")
	if status, _ := b.get(page + "/history?rule=rn-99"); status != http.StatusNotFound {
		t.Errorf("regra inexistente: %d", status)
	}

	dev := b.enter(svc, root, project.ID, "Leitor")
	_, token, err := svc.CreateAPIToken(ctx, dev, "Agente")
	if err != nil {
		t.Fatal(err)
	}
	agent := apiClient{t: t, base: b.base, token: token}
	id := fmt.Sprint(entry.ID)

	out := agent.call("GET", "/projects/APP/docs/changes?tag=fumaça", nil, 200)
	if dig(out, "total") != 1.0 || dig(out, "changes", 0, "system_version") != "3.3.0" || dig(out, "changes", 0, "rules", 1, "code") != "RN-02" || dig(out, "changes", 0, "rules", 1, "change") != "added" {
		t.Errorf("linha do tempo na API: %v", out)
	}
	if out = agent.call("GET", "/projects/APP/docs/changes?since=2999-01-01", nil, 200); dig(out, "total") != 0.0 {
		t.Errorf("período sem mudanças: %v", out)
	}
	out = agent.call("GET", "/projects/APP/docs/changes?until=ontem", nil, 422)
	if dig(out, "fields", "until") != "err.invalid_date" {
		t.Errorf("data inválida: %v", out)
	}
	out = agent.call("GET", "/projects/APP/docs/"+id+"/versions", nil, 200)
	if dig(out, "total") != 3.0 || dig(out, "versions", 0, "behavior") != true || dig(out, "versions", 0, "body") != nil || dig(out, "versions", 2, "rules", 0, "change") != "added" {
		t.Errorf("versões: %v", out)
	}
	out = agent.call("GET", "/projects/APP/docs/"+id+"/versions/1", nil, 200)
	if !strings.Contains(fmt.Sprint(dig(out, "body")), "Três tentativas") || dig(out, "behavior") != false {
		t.Errorf("versão antiga: %v", out)
	}
	agent.call("GET", "/projects/APP/docs/"+id+"/versions/9", nil, 404)
	if out = agent.call("GET", "/projects/APP/docs/"+id, nil, 200); dig(out, "last_change", "system_version") != "3.3.0" || dig(out, "last_change", "version") != 3.0 {
		t.Errorf("página: %v", out)
	}

	// A IA propõe uma mudança no sistema; quem aprova vê a marca.
	out = agent.call("POST", "/projects/APP/docs", map[string]any{
		"path": "Frete", "body": "RN-01 Grátis acima de 200.", "behavior": true, "system_version": "3.4.0", "note": "Frete grátis novo",
	}, 201)
	shipping := fmt.Sprint(dig(out, "docs", 0, "link"))
	_, body = b.get(shipping + "/proposal")
	contains(t, "proposta com mudança", body, "Mudança no sistema", "· 3.4.0")
	_, body = b.get(shipping + "/edit?proposal=1")
	contains(t, "ajustar proposta", body, `x-data="{ preview: false, behavior: true }"`, `value="3.4.0"`)
}
