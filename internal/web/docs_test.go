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
	"testing"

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

// O desenvolvedor entra como Leitor e é quem mais sabe do módulo: ele escreve,
// mas não arquiva nem exclui.
func TestViewerWritesDocs(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, domain.RoleViewer)
	docs := fmt.Sprintf("/projects/%d/docs", project.ID)

	_, body := b.get(docs + "/new?template=module")
	contains(t, "modelo", body, "## Regras de negócio", "**RN-01**", `data-doc-tag="login"`)

	_, body = b.submit(docs, docs, url.Values{"title": {""}, "body": {"Texto que não pode se perder"}})
	contains(t, "sem título", body, "Texto que não pode se perder", "field-error")

	_, body = b.submit(docs, docs, url.Values{"title": {"Cupom"}, "tags": {"login"}, "body": {"- **RN-01** <b>Um</b> por pedido\r\n"}})
	contains(t, "página", body, "Página publicada.", `<li id="rn-01">`, "Pessoa viewer")
	excludes(t, "página", body, "<b>Um</b>", "/archive")

	pages, err := svc.ListDocs(ctx, root, project.ID, domain.DocFilter{})
	if err != nil {
		t.Fatal(err)
	}
	coupon := fmt.Sprintf("%s/%d", docs, pages[len(pages)-1].ID)
	if status, _ := b.submit(coupon, coupon+"/archive", url.Values{}); status != http.StatusForbidden {
		t.Errorf("Leitor não arquiva: %d", status)
	}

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
	dev := b.enter(svc, root, project.ID, domain.RoleViewer)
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
	contains(t, "aprovada", body, "Proposta aprovada.", "via Agente", "Conferida por Pessoa viewer", `href="/projects/1/docs/`)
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
