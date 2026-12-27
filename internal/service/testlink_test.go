package service_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func TestImportTestLink(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	content, err := os.ReadFile("testdata/testlink.xml")
	must(t, err)

	sheet, err := svc.PreviewCaseSheet(ctx, root, project.ID, content, "Importados")
	must(t, err)
	if len(sheet.Problems) > 0 || sheet.NewCases() != 4 {
		t.Fatalf("prévia inesperada: %d casos, problemas %+v", sheet.NewCases(), sheet.Problems)
	}
	if notes := *sheet.TestLink; notes.NoSteps != 1 || notes.Obsolete != 1 || notes.NoKeywords ||
		!slices.Equal(notes.LeftOut, []string{"suites", "images", "attachments", "duration", "relations"}) {
		t.Errorf("avisos: %+v", notes)
	}
	// A barra faz parte do nome da suíte, e não separa dois níveis.
	if !slices.Equal(sheet.NewSuites, []string{"Checkout / Cupom/Vale-presente", "Frete"}) || sheet.Cases[0].Line != 13 {
		t.Errorf("suítes novas %v, primeiro caso na linha %d", sheet.NewSuites, sheet.Cases[0].Line)
	}

	created, err := svc.ImportCaseSheet(ctx, root, project.ID, content, "Importados")
	must(t, err)
	if created != 4 {
		t.Fatalf("esperados 4 casos, criados %d", created)
	}
	suites, err := svc.ListSuitesFlat(ctx, root, project.ID)
	must(t, err)
	names := []string{}
	for _, node := range suites {
		names = append(names, strings.Repeat("-", node.Depth)+node.Suite.Name)
	}
	if !slices.Equal(names, []string{"Produto", "Checkout", "-Cupom/Vale-presente", "Frete"}) {
		t.Errorf("árvore de suítes: %q", names)
	}

	_, _, first, err := svc.CaseByKey(ctx, root, "APP", "APP-1")
	must(t, err)
	if first.Title != "Recusar cupom vencido & avisar" || first.Status != domain.StatusDraft || first.Priority != domain.PriorityHigh || !first.Automated {
		t.Errorf("caso importado: %+v", first)
	}
	if want := "O cupom não vale depois da data.\n\nNavegador: Chrome\nREQ-2: Validade do cupom\nTestLink: LOJA-7"; first.Description != want {
		t.Errorf("descrição: %q", first.Description)
	}
	if want := "- Carrinho com um produto\n- Cupom VERAO23, vencido"; first.Preconditions != want {
		t.Errorf("pré-condições: %q", first.Preconditions)
	}
	if !slices.Equal(first.Tags, []string{"cupom", "regressão completa"}) {
		t.Errorf("tags: %q", first.Tags)
	}
	if want := []domain.Step{
		{Position: 0, Action: "Aplicar o cupom VERAO23", Expected: "Aparece o aviso:\n\"Cupom vencido\"\n[img]"},
		{Position: 1, Action: "Concluir a compra"},
	}; !slices.Equal(first.Steps, want) {
		t.Errorf("passos: %+v", first.Steps)
	}

	for key, want := range map[string]struct {
		title, description string
		priority           domain.Priority
		automated          bool
		step               domain.Step
	}{
		"APP-2": {"Cupom em dobro", "TestLink: 8", domain.PriorityLow, false, domain.Step{Action: "Cupom em dobro"}},
		// O TestLink deixa dois casos da mesma suíte com o mesmo título.
		"APP-3": {"Cupom em dobro (2)", "Texto do editor simples\nem duas linhas\n\nTestLink: 9", domain.PriorityMedium, false, domain.Step{Action: "Aplicar dois cupons", Expected: "Só vale o primeiro"}},
		// Antes da versão 1.9 os passos eram um texto só.
		"APP-4": {"Calcular o frete", "TestLink: 11", domain.PriorityMedium, true, domain.Step{Action: "1. Informar o CEP\n2. Escolher a entrega", Expected: "O total muda"}},
	} {
		_, _, version, err := svc.CaseByKey(ctx, root, "APP", key)
		must(t, err)
		if version.Title != want.title || version.Description != want.description || version.Priority != want.priority ||
			version.Automated != want.automated || !slices.Equal(version.Steps, []domain.Step{want.step}) {
			t.Errorf("%s: %+v", key, version)
		}
	}

	again, err := svc.ImportCaseSheet(ctx, root, project.ID, content, "Importados")
	must(t, err)
	if again != 0 {
		t.Errorf("importar de novo duplicou %d casos", again)
	}
}

func TestImportTestLinkVariations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	one := func(name, body string) string {
		return `<testcases><testcase internalid="1" name="` + name + `">` + body + `</testcase></testcases>`
	}
	for name, test := range map[string]struct{ content, title, description string }{
		// Só os casos de uma suíte: ela não vem no arquivo.
		"sem suíte":              {"\n" + one("Sem suíte", "<summary/>"), "Sem suíte", ""},
		"codificação do Windows": {`<?xml version="1.0" encoding="ISO-8859-1"?>` + one("A\xe7\xe3o", "<summary>Pre\xe7o em \x80</summary>"), "Ação", "Preço em €"},
		"byte estragado":         {`<?xml version="1.0" encoding="UTF-8"?>` + one("Ação válida", "<summary>até aqui \xc3</summary>"), "Ação válida", "até aqui \ufffd"},
		"colado do Word":         {one("Ação", "<summary><![CDATA[<p>Um\x0bdois\x02</p>]]></summary>"), "Ação", "Umdois"},
		"entidade fora do CDATA": {one("Ação", "<summary>Um&nbsp;dois &eacute;</summary>"), "Ação", "Um dois é"},
		"imagem embutida":        {one("Ação", "<summary><![CDATA[Veja [tlInlineImage]12[/tlInlineImage]]]></summary>"), "Ação", "Veja [img]"},
	} {
		sheet, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(test.content), "Importados")
		if err != nil || len(sheet.Cases) != 1 {
			t.Errorf("%s: %d casos (%v)", name, len(sheet.Cases), err)
			continue
		}
		if row := sheet.Cases[0]; row.Title != test.title || row.Description != test.description || !slices.Equal(row.Suite, []string{"Importados"}) {
			t.Errorf("%s: %q, %q em %q", name, row.Title, row.Description, row.Suite)
		}
		if !sheet.TestLink.NoKeywords {
			t.Errorf("%s: faltou avisar que não há palavras-chave", name)
		}
	}

	// Tudo obsoleto não é um arquivo errado: a prévia explica.
	sheet, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(one("Velho", "<status>5</status>")), "Importados")
	if err != nil || len(sheet.Cases) != 0 || sheet.TestLink.Obsolete != 1 {
		t.Errorf("só obsoletos: %+v (%v)", sheet, err)
	}

	// Um título repetido não se perde, nem quando o número dele já tem dono.
	sheet, err = svc.PreviewCaseSheet(ctx, root, project.ID, []byte(`<testcases><testcase name="A"/><testcase name="A"/><testcase name="A (2)"/><testcase name="a"/></testcases>`), "Importados")
	must(t, err)
	titles := []string{}
	for _, row := range sheet.Cases {
		titles = append(titles, row.Title)
	}
	if !slices.Equal(titles, []string{"A", "A (2)", "A (2) (2)", "a (3)"}) || sheet.NewCases() != 4 {
		t.Errorf("títulos repetidos: %q, %d novos", titles, sheet.NewCases())
	}

	deep := strings.Repeat(`<testsuite name="a">`, 31) + `<testcase name="b"/>` + strings.Repeat(`</testsuite>`, 31)
	for name, test := range map[string]struct{ content, key string }{
		"cortado":          {`<testsuite name="Checkout"><testcase name="A">`, "err.testlink_unreadable"},
		"página HTML":      {"<!DOCTYPE html><html><body><br></body></html>", "err.testlink_unreadable"},
		"entidade externa": {`<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd">]>` + one("A", "<summary>&x;</summary>"), "err.testlink_unreadable"},
		"sem casos":        {`<testsuite name="Checkout"><details/></testsuite>`, "err.testlink_empty"},
		"outro XML":        {`<requirement-specification><requirement/></requirement-specification>`, "err.testlink_empty"},
		"resultado JUnit":  {`<testsuites><testsuite name="cart"><testcase classname="cart" name="total" time="0.1"/></testsuite></testsuites>`, "err.testlink_empty"},
		"fundo demais":     {deep, "err.suite_depth"},
		"casos demais":     {"<testcases>" + strings.Repeat(`<testcase name="a"/>`, 5001) + "</testcases>", "err.sheet_too_many"},
	} {
		_, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(test.content), "Importados")
		if err == nil {
			t.Errorf("%s: esperado %s, passou", name, test.key)
			continue
		}
		wantField(t, err, "file", test.key)
	}
}

// O limite de níveis vale também para a planilha e para a API.
func TestSuiteDepthLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	content := "titulo;suite;passos\nFundo;" + strings.Repeat("a/", 31) + ";Abrir\n"
	sheet, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(content), "Importados")
	must(t, err)
	if want := []service.SheetProblem{{Line: 2, Field: "suite", Key: "err.suite_depth"}}; !slices.Equal(sheet.Problems, want) {
		t.Errorf("problemas: %+v", sheet.Problems)
	}
	_, err = svc.CreateCases(ctx, root, project.ID, []service.CaseDraft{{
		CaseInput: service.CaseInput{Title: "Fundo", Steps: []domain.Step{{Action: "Abrir"}}}, Suite: slices.Repeat([]string{"a"}, 31),
	}})
	wantField(t, err, "suite", "err.suite_depth")
}
