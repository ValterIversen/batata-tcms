package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/agentkit"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func TestImportSpreadsheet(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, "QA")
	path := fmt.Sprintf("/projects/%d/cases/import", project.ID)
	count := func() int {
		total, err := svc.CountCases(ctx, root, project.ID, domain.CaseFilter{})
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	before := count()

	// O modelo que o sistema entrega precisa entrar sem nenhum ajuste.
	status, template := b.get(path + "/template.csv")
	if status != 200 || !strings.Contains(template, "Suíte;Título;") {
		t.Fatalf("modelo: status %d, %q", status, template)
	}
	_, page := b.upload(path, path, url.Values{}, "file", map[string][]byte{"casos.csv": []byte(template)})
	for _, want := range []string{"Recusar cupom vencido", "Casos novos: 1", "Importar 1 caso(s)", "Suítes que serão criadas: Checkout / Cupom"} {
		if !strings.Contains(page, want) {
			t.Errorf("a prévia deveria mostrar %q", want)
		}
	}
	if strings.Contains(page, "Colunas ignoradas") || count() != before {
		t.Error("a prévia não pode gravar nada nem ignorar colunas do modelo")
	}

	content := regexp.MustCompile(`(?s)<textarea name="content"[^>]*>\n(.*?)</textarea>`).FindStringSubmatch(page)
	if content == nil {
		t.Fatal("a prévia não traz a planilha para confirmar")
	}
	csv := strings.NewReplacer("&#34;", `"`, "&#39;", "'", "&amp;", "&", "&lt;", "<", "&gt;", ">").Replace(content[1])
	_, page = b.upload(path, path, url.Values{"content": {csv}}, "file", nil)
	if !strings.Contains(page, "1 caso(s) importado(s) como rascunho") || count() != before+1 {
		t.Errorf("importação: %d casos, eram %d", count(), before)
	}
	if _, version := caseByKey(t, svc, root, "APP-2"); len(version.Steps) != 2 || version.Steps[1].Expected != "O valor cobrado é o cheio" {
		t.Errorf("passos do modelo: %+v", version.Steps)
	}

	_, page = b.upload(path, path, url.Values{}, "file", map[string][]byte{"casos.csv": []byte("titulo;passos;prioridade\nSem passos;;urgente\n")})
	if !strings.Contains(page, "Linha 2, Passos: Informe ao menos um passo.") || strings.Contains(page, "Importar 1 caso(s)") {
		t.Error("a prévia com problema deveria apontar a linha e não deixar importar")
	}
	if _, page = b.upload(path, path, url.Values{}, "file", map[string][]byte{"foto.csv": []byte("\x89PNG\x00")}); !strings.Contains(page, "Não encontrei a coluna Título") {
		t.Error("um arquivo que não é planilha deveria ser explicado")
	}
}

func TestImportFromTestLink(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, "QA")
	path := fmt.Sprintf("/projects/%d/cases/import", project.ID)
	upload := func(from, content string) string {
		_, page := b.upload(path, path, url.Values{"from": {from}}, "file", map[string][]byte{"loja.testsuite-deep.xml": []byte(content)})
		return page
	}

	content, err := os.ReadFile("../service/testdata/testlink.xml")
	if err != nil {
		t.Fatal(err)
	}
	page := upload("testlink", string(content))
	contains(t, "prévia", page, "Casos novos: 4", "Suítes que serão criadas: Checkout / Cupom/Vale-presente, Frete",
		"Sem passos no TestLink: 1.", "Obsoletos no TestLink, que ficam de fora: 1", "Fica de fora: descrição das suítes, imagens dos textos (marcadas com [img]), anexos, duração estimada, relações entre casos",
		"Recusar cupom vencido &amp; avisar", "Cupom em dobro (2)", "Importar 4 caso(s)")
	excludes(t, "prévia", page, "O arquivo não traz palavras-chave")
	_, table, _ := strings.Cut(page, "<tbody")
	excludes(t, "tabela", table, "Cupom em papel")

	// O XML volta pelo formulário e precisa chegar igual.
	hidden := regexp.MustCompile(`(?s)<textarea name="content"[^>]*>\n(.*?)</textarea>`).FindStringSubmatch(page)
	if hidden == nil || html.UnescapeString(hidden[1]) != string(content) {
		t.Fatal("a prévia não devolve o arquivo como veio")
	}
	_, page = b.upload(path, path, url.Values{"content": {html.UnescapeString(hidden[1])}}, "file", nil)
	contains(t, "importação", page, "4 caso(s) importado(s) como rascunho")
	if _, version := caseByKey(t, svc, root, "APP-2"); version.Title != "Recusar cupom vencido & avisar" || !strings.HasSuffix(version.Description, "TestLink: LOJA-7") {
		t.Errorf("caso importado: %+v", version)
	}
	if registry, err := svc.ListTags(ctx, root, project.ID); err != nil || !slices.Contains(registry, "regressão completa") {
		t.Errorf("a palavra-chave deveria estar no registro de tags: %+v (%v)", registry, err)
	}

	contains(t, "sem palavras-chave", upload("testlink", `<testcases><testcase name="Sem nada"/></testcases>`), "O arquivo não traz palavras-chave")
	// O erro aparece no cartão de onde o arquivo saiu.
	junit := `<testsuite name="cart" tests="1"><testcase classname="cart" name="total"/></testsuite>`
	for from, other := range map[string]string{"testlink": "csv", "csv": "testlink"} {
		page := upload(from, junit)
		card := func(name string) string {
			_, rest, _ := strings.Cut(page, `name="from" value="`+name+`"`)
			form, _, _ := strings.Cut(rest, "</form>")
			return form
		}
		contains(t, "cartão "+from, card(from), "Não encontrei casos de teste do TestLink neste XML")
		excludes(t, "cartão "+other, card(other), "Não encontrei casos de teste")
	}
}

func TestViewerCannotImport(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, "Leitor")
	path := fmt.Sprintf("/projects/%d/cases/import", project.ID)
	if status, _ := b.get(path); status != 403 {
		t.Errorf("tela: status %d", status)
	}
	if status, _ := b.upload("/account", path, url.Values{}, "file", map[string][]byte{"casos.csv": []byte("titulo;passos\nA;B\n")}); status != 403 {
		t.Errorf("prévia: status %d", status)
	}
	if status, _ := b.upload("/account", path, url.Values{"content": {"titulo;passos\nA;B\n"}}, "file", nil); status != 403 {
		t.Errorf("envio: status %d", status)
	}
}

func TestSkillDownload(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.login(root.Email, testPassword)
	status, content := b.get(fmt.Sprintf("/projects/%d/agent/skill.zip", project.ID))
	if status != 200 {
		t.Fatalf("status %d", status)
	}
	archive, err := zip.NewReader(strings.NewReader(content), int64(len(content)))
	if err != nil || len(archive.File) != 1 || archive.File[0].Name != "batata-app/SKILL.md" {
		t.Fatalf("arquivo inesperado: %v", err)
	}
	file, _ := archive.File[0].Open()
	skill, _ := io.ReadAll(file)
	if !bytes.Contains(skill, []byte(b.base+"/api/v1")) || !bytes.Contains(skill, []byte("name: batata-app\n")) {
		t.Error("a skill deveria vir com o endereço e o projeto")
	}
}

var (
	curlCall   = regexp.MustCompile(`(?s)curl -sS (?:-X (\w+) )?"[^"]*/api/v1(/[^"]+)"(.*?)(?:\n\n|\n` + "```" + `)`)
	inlineBody = regexp.MustCompile(`(?s)-d '(.*?)'`)
	heredoc    = regexp.MustCompile(`(?s)<<'JSON'\n(.*?)\nJSON`)
	mention    = regexp.MustCompile("`GET (/projects/[^`]+)`")
)

// Os exemplos da skill são o que o agente copia: rodam aqui de verdade, na
// ordem em que aparecem.
func TestSkillExamplesWork(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		t.Run(locale, func(t *testing.T) {
			ctx := context.Background()
			svc, root, b := newSite(t)
			project, _ := demo(t, svc, root)
			for _, name := range []string{"Cliente novo", "New customer"} {
				if _, err := svc.CreateTestAccount(ctx, root, project.ID, service.AccountInput{Name: name, Login: "novo"}); err != nil {
					t.Fatal(err)
				}
			}
			plan, err := svc.CreateTestPlan(ctx, root, project.ID, "Regression", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.AddCasesToPlan(ctx, root, plan.ID, domain.CaseFilter{}); err != nil {
				t.Fatal(err)
			}
			_, token, err := svc.CreateAPIToken(ctx, root, "Agente")
			if err != nil {
				t.Fatal(err)
			}
			agent := apiClient{t: t, base: b.base, token: token}

			skill, err := agentkit.Skill(locale, agentkit.Project{BaseURL: b.base, ID: project.ID, Key: "APP", Name: "Aplicativo \"novo\""})
			if err != nil {
				t.Fatal(err)
			}
			text := string(skill)
			if strings.Contains(text, "{{") || strings.Contains(text, "<no value>") {
				t.Error("sobrou marcação do modelo")
			}
			if !strings.Contains(text, `description: "`) {
				t.Error("a descrição precisa ir entre aspas")
			}

			execution := "1"
			real := func(value string) string {
				return strings.NewReplacer("APP-12", "APP-1", "APP-B7", "APP-B1", "executions/ID", "executions/"+execution, `"execution_id": 34`, `"execution_id": `+execution).Replace(value)
			}
			calls := curlCall.FindAllStringSubmatch(text, -1)
			if len(calls) != 13 {
				t.Fatalf("esperadas 13 chamadas na skill, encontradas %d", len(calls))
			}
			for _, call := range calls {
				method, path, rest := call[1], real(call[2]), call[3]
				if strings.Contains(rest, "-F ") {
					agent.attach(path, "evidencia.mp4", []byte("video"), 201)
					continue
				}
				if method == "" {
					method = "GET"
				}
				var body any
				raw := inlineBody.FindStringSubmatch(rest)
				if raw == nil {
					raw = heredoc.FindStringSubmatch(rest)
				}
				if raw != nil {
					if err := json.Unmarshal([]byte(real(raw[1])), &body); err != nil {
						t.Fatalf("%s %s: JSON inválido: %v", method, path, err)
					}
				}
				want := 200
				if method == "POST" && !strings.HasSuffix(path, "/runs") {
					want = 201
				}
				out := agent.call(method, path, body, want)
				if strings.HasSuffix(path, "/runs") {
					execution = fmt.Sprint(dig(out, "execution", "id"))
				}
			}

			for _, match := range mention.FindAllStringSubmatch(text, -1) {
				agent.call("GET", real(match[1]), nil, 200)
			}
			agent.call("POST", real("/projects/APP/executions/ID/close"), nil, 200)
		})
	}
}

// A resposta de um chat com o pedido pronto precisa entrar pela importação.
func TestCSVPromptMatchesTheImporter(t *testing.T) {
	svc, root, _ := newSite(t)
	project, _ := demo(t, svc, root)
	for locale, row := range map[string]string{
		"pt-BR": "Checkout / Cupom;Cupom;Confere;Carrinho;VERAO23;Alta;cupom;\"1. A\n2. B\";\"1. C\n2. D\"",
		"en":    "Checkout / Coupon,Coupon,Checks,Cart,SUMMER23,High,coupon,\"1. A\n2. B\",\"1. C\n2. D\"",
	} {
		header := strings.Split(agentkit.CSVPrompt(locale), "\n")[2]
		sheet, err := svc.PreviewCaseSheet(context.Background(), root, project.ID, []byte(header+"\n"+row), "Importados")
		if err != nil || len(sheet.Problems) > 0 || len(sheet.Ignored) > 0 || sheet.NewCases() != 1 {
			t.Errorf("%s: %+v (%v)", locale, sheet, err)
		}
	}
}
