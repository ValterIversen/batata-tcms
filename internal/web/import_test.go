package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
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
	b.enter(svc, root, project.ID, domain.RoleMember)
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

func TestViewerCannotImport(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, domain.RoleViewer)
	path := fmt.Sprintf("/projects/%d/cases/import", project.ID)
	if status, _ := b.get(path); status != 403 {
		t.Errorf("tela: status %d", status)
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
			if len(calls) != 12 {
				t.Fatalf("esperadas 12 chamadas na skill, encontradas %d", len(calls))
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
