package web

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// Da regra sem caso ao caso que a testa, passando pela página, pela visão do
// projeto e pela API.
func TestRuleCoverageScreens(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	coupon, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{
		Title: "Cupom", Tags: "cupom", Body: "- **RN-01** Um cupom por pedido.\n- **RN-02** O cupom vencido é recusado.",
	})
	must(err)
	loose, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Frete", Body: "RN-01 Grátis acima de 200."})
	must(err)
	b.login(root.Email, testPassword)
	p := fmt.Sprintf("/projects/%d", project.ID)
	page := fmt.Sprintf("%s/docs/%d", p, coupon)

	// A página lista as regras e leva a criar o caso já com a tag.
	_, body := b.get(page)
	contains(t, "página", body, "Cobertura das regras", "0 de 2 com caso de teste", "Sem caso", p+"/cases/new?tags=cupom%3Arn-02")
	_, body = b.get(p + "/cases/new?tags=cupom%3Arn-02")
	contains(t, "caso novo", body, `value="cupom, cupom:rn-02"`,
		`{&#34;name&#34;:&#34;cupom:rn-01&#34;,&#34;hint&#34;:&#34;Um cupom por pedido.&#34;}`)

	suites, err := svc.ListSuitesFlat(ctx, root, project.ID)
	must(err)
	_, body = b.submit(p+"/cases/new", p+"/cases", url.Values{
		"title": {"Recusar cupom vencido"}, "priority": {"high"}, "suite_id": {id(suites[0].Suite.ID)}, "tags": {"cupom:rn-02"},
		"step_action": {"Aplicar o cupom"}, "step_expected": {"Aparece o aviso"},
	})
	contains(t, "caso", body, "O cupom vencido é recusado.", page+"#rn-02", ">Cupom</a>")

	_, err = svc.CreateBug(ctx, root, project.ID, service.BugInput{Title: "Aceita vencido", Severity: domain.SeverityHigh, Status: domain.BugOpen, Tags: "cupom:rn-02"})
	must(err)
	_, body = b.get(page)
	contains(t, "página com caso", body, "1 de 2 com caso de teste", ">APP-2<", `title="Recusar cupom vencido"`, "1 bug em aberto", p+"/bugs?tag=cupom%3Arn-02")

	// O filtro da lista aceita a regra, mas não oferece todas.
	_, body = b.get(p + "/cases?tag=cupom%3Arn-02")
	contains(t, "casos da regra", body, "Recusar cupom vencido", `<option value="cupom:rn-02" selected>`)
	_, body = b.get(p + "/cases")
	excludes(t, "todos os casos", body, `<option value="cupom:rn-02"`)

	// A visão do projeto mostra o que pede atenção: o que não tem caso, o que tem
	// bug, a página sem tag e a tag que não leva a regra nenhuma.
	_, _, err = svc.CreateCase(ctx, root, project.ID, suites[0].Suite.ID, service.CaseInput{
		Title: "Regra que saiu", Priority: domain.PriorityLow, Tags: "cupom:rn-09", Steps: []domain.Step{{Action: "A", Expected: "B"}},
	})
	must(err)
	_, body = b.get(p + "/docs/rules")
	contains(t, "visão do projeto", body, "1 de 4 com caso de teste", "Um cupom por pedido.", "Cinco tentativas.",
		"Esta página não tem tag", fmt.Sprintf("%s/docs/%d/edit", p, loose), "Tags que não levam a nenhuma regra", ">cupom:rn-09<", ">APP-3<")
	_, body = b.get(p + "/docs/rules?tag=cupom")
	contains(t, "visão por tag", body, "1 de 2 com caso de teste", ">cupom:rn-09<")
	excludes(t, "visão por tag", body, "Cinco tentativas", "Esta página não tem tag")

	// Quem só lê vê o que falta, sem o atalho para criar.
	dev := b.enter(svc, root, project.ID, domain.RoleViewer)
	_, body = b.get(page)
	contains(t, "página para o leitor", body, "1 de 2 com caso de teste", "Sem caso")
	excludes(t, "página para o leitor", body, "Criar caso")

	_, token, err := svc.CreateAPIToken(ctx, dev, "Agente")
	must(err)
	agent := apiClient{t: t, base: b.base, token: token}
	out := agent.call("GET", "/projects/APP/docs/rules?tag=cupom&covered=false", nil, 200)
	if rules, _ := out["rules"].([]any); len(rules) != 1 || dig(out, "rules", 0, "tag") != "cupom:rn-01" || dig(out, "rules", 0, "text") != "Um cupom por pedido." ||
		dig(out, "total") != 2.0 || dig(out, "covered") != 1.0 || dig(out, "unknown_tags", 0, "cases", 0) != "APP-3" {
		t.Errorf("regras sem caso na API: %v", out)
	}
	out = agent.call("GET", "/projects/APP/docs/rules?covered=true", nil, 200)
	if dig(out, "rules", 0, "cases", 0) != "APP-2" || dig(out, "rules", 0, "open_bugs") != 1.0 || dig(out, "total") != 4.0 ||
		!strings.HasSuffix(fmt.Sprint(dig(out, "rules", 0, "page", "url")), page+"#rn-02") {
		t.Errorf("regras cobertas na API: %v", out)
	}
}

// Duas páginas com a mesma tag e a mesma numeração não podem dividir a cobertura.
func TestRepeatedRuleCodeIsNotCovered(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	var first int64
	for _, title := range []string{"Cupom", "Frete"} {
		pageID, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: title, Tags: "checkout", Body: "RN-01 Regra de " + title + "."})
		if err != nil {
			t.Fatal(err)
		}
		if first == 0 {
			first = pageID
		}
	}
	suites, err := svc.ListSuitesFlat(ctx, root, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	testCase, _, err := svc.CreateCase(ctx, root, project.ID, suites[0].Suite.ID, service.CaseInput{
		Title: "Total", Priority: domain.PriorityLow, Tags: "checkout:rn-01", Steps: []domain.Step{{Action: "A", Expected: "B"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	b.login(root.Email, testPassword)
	p := fmt.Sprintf("/projects/%d", project.ID)

	_, body := b.get(fmt.Sprintf("%s/docs/%d", p, first))
	contains(t, "página", body, "0 de 1 com caso de teste", "Outra página também leva à tag checkout:rn-01", ">APP-2<")
	_, body = b.get(fmt.Sprintf("%s/cases/%d", p, testCase.ID))
	contains(t, "caso", body, "Regra de Cupom.", "Regra de Frete.")
}
