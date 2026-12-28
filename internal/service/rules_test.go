package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// coverage escreve cada regra em uma linha: a tag, os casos que a testam e os
// bugs em aberto.
func coverage(rules []domain.RuleCoverage) []string {
	out := []string{}
	for _, rule := range rules {
		line := rule.Tag() + " ="
		for _, ref := range rule.Cases {
			line += " " + ref.Title
		}
		if rule.OpenBugs > 0 {
			line += " " + strings.Repeat("!", rule.OpenBugs)
		}
		out = append(out, line)
	}
	return out
}

func wantCoverage(t *testing.T, step string, rules []domain.RuleCoverage, want ...string) {
	t.Helper()
	if got := coverage(rules); !slices.Equal(got, want) {
		t.Errorf("%s:\nesperado %q\nobtido   %q", step, want, got)
	}
}

func TestRuleCoverageFollowsCasesBugsAndText(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)
	outsider := newMember(t, svc, root, "Fora", "fora@batata.test")

	parent, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Checkout", Tags: "checkout", Body: "RN-01 Aceita Pix."})
	must(t, err)
	coupon, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{
		Title: "Cupom", Tags: "checkout, cupom", ParentID: &parent, Body: "- **RN-01** Um por pedido.\n- **RN-02** Vencido é recusado.",
	})
	must(t, err)

	newCase := func(title, tags string) (domain.TestCase, domain.CaseVersion) {
		t.Helper()
		in := caseInput(title)
		in.Tags = tags
		testCase, version, err := svc.CreateCase(ctx, root, project.ID, suite.ID, in)
		must(t, err)
		return testCase, version
	}
	overview := func(step string, want ...string) []domain.UnknownRule {
		t.Helper()
		rules, unknown, err := svc.RuleCoverage(ctx, viewer, project.ID)
		must(t, err)
		wantCoverage(t, step, rules, want...)
		return unknown
	}
	onPage := func(step string, want ...string) {
		t.Helper()
		page, err := svc.GetDoc(ctx, viewer, project.ID, coupon)
		must(t, err)
		rules, err := svc.DocRules(ctx, viewer, page)
		must(t, err)
		wantCoverage(t, step, rules, want...)
	}

	overview("sem casos", "checkout:rn-01 =", "cupom:rn-01 =", "cupom:rn-02 =")

	expired, version := newCase("vencido", "cupom:rn-02")
	newCase("pix", "checkout:rn-01")
	if !slices.Equal(version.Tags, []string{"cupom", "cupom:rn-02"}) {
		t.Errorf("a regra traz o módulo junto, veio %q", version.Tags)
	}
	overview("rascunho já conta", "checkout:rn-01 = pix", "cupom:rn-01 =", "cupom:rn-02 = vencido")
	onPage("na página", "cupom:rn-01 =", "cupom:rn-02 = vencido")

	bug, err := svc.CreateBug(ctx, root, project.ID, service.BugInput{Title: "Aceita dois", Severity: domain.SeverityHigh, Status: domain.BugOpen, Tags: "cupom:rn-01"})
	must(t, err)
	onPage("com bug aberto", "cupom:rn-01 = !", "cupom:rn-02 = vencido")
	_, err = svc.ChangeBugStatus(ctx, root, bug.ID, domain.BugResolved, "3.2.1", "")
	must(t, err)
	onPage("bug corrigido", "cupom:rn-01 =", "cupom:rn-02 = vencido")

	// Vale a última versão do caso, e caso arquivado não testa nada.
	must(t, svc.MarkVersionReady(ctx, root, expired.ID, version.ID))
	draft, err := svc.NewDraftFrom(ctx, root, expired.ID, version.ID)
	must(t, err)
	in := caseInput("vencido")
	in.Tags = "cupom:rn-01"
	_, err = svc.UpdateCaseVersion(ctx, root, expired.ID, draft.ID, in)
	must(t, err)
	onPage("outra regra na versão nova", "cupom:rn-01 = vencido", "cupom:rn-02 =")
	must(t, svc.SetCaseArchived(ctx, root, expired.ID, true))
	onPage("caso arquivado", "cupom:rn-01 =", "cupom:rn-02 =")
	must(t, svc.SetCaseArchived(ctx, root, expired.ID, false))

	// Uma proposta não muda a conta. Aprovada, a regra que saiu do texto deixa o
	// caso sem regra.
	tags := []string{"checkout", "cupom"}
	_, err = svc.ProposeDocs(ctx, viewer, project.ID, []service.DocDraft{{Path: "Checkout / Cupom", Body: "RN-02 Vencido é recusado.\n\nRN-03 Vale para o frete.", Tags: &tags}})
	must(t, err)
	if unknown := overview("proposta esperando", "checkout:rn-01 = pix", "cupom:rn-01 = vencido", "cupom:rn-02 ="); len(unknown) != 0 {
		t.Errorf("tags sem regra: %+v", unknown)
	}
	_, proposal, err := svc.DocProposal(ctx, root, project.ID, coupon)
	must(t, err)
	must(t, svc.ApproveDoc(ctx, root, project.ID, coupon, proposal.ID))
	unknown := overview("proposta aprovada", "checkout:rn-01 = pix", "cupom:rn-02 =", "cupom:rn-03 =")
	if len(unknown) != 1 || unknown[0].Tag != "cupom:rn-01" || len(unknown[0].Cases) != 1 || unknown[0].Cases[0].ID != expired.ID {
		t.Errorf("tags sem regra: %+v", unknown)
	}

	// Página arquivada sai da conta.
	must(t, svc.SetDocArchived(ctx, root, project.ID, coupon, true))
	overview("página arquivada", "checkout:rn-01 = pix")
	onPage("a própria página arquivada")

	if _, _, err := svc.RuleCoverage(ctx, outsider, project.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("quem está fora não vê a cobertura, veio %v", err)
	}
}

func TestRuleTagsInSuggestionsDocsAndReports(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	long := "RN-02 " + strings.Repeat("palavra ", 40)
	page, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Cupom", Tags: "cupom, cupom:rn-01", Body: "- RN-01: Um por pedido.\n- " + long})
	must(t, err)
	_, err = svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Sem tag", Body: "RN-01 Solta."})
	must(t, err)
	in := caseInput("Dois cupons")
	in.Tags = "smoke, cupom:rn-01"
	_, _, err = svc.CreateCase(ctx, root, project.ID, suite.ID, in)
	must(t, err)

	suggestions, err := svc.TagSuggestions(ctx, root, project.ID)
	must(t, err)
	names := []string{}
	for _, suggestion := range suggestions {
		names = append(names, suggestion.Name)
	}
	// Os módulos vêm antes, e cada regra aparece uma vez, mesmo já em uso.
	if want := []string{"cupom", "smoke", "cupom:rn-01", "cupom:rn-02"}; !slices.Equal(names, want) {
		t.Fatalf("sugestões: esperado %q, obtido %q", want, names)
	}
	if hint := suggestions[2].Hint; hint != "Um por pedido." {
		t.Errorf("explicação da RN-01: %q", hint)
	}
	if hint := suggestions[3].Hint; !strings.HasSuffix(hint, "palavra…") || len([]rune(hint)) > 121 {
		t.Errorf("explicação longa: %q", hint)
	}

	// A página é do módulo, e não de uma regra.
	doc, err := svc.GetDoc(ctx, root, project.ID, page)
	must(t, err)
	if !slices.Equal(doc.Tags, []string{"cupom"}) {
		t.Errorf("tags da página: %q", doc.Tags)
	}

	related, err := svc.DocsForTags(ctx, root, project.ID, []string{"cupom", "cupom:rn-01", "smoke"})
	must(t, err)
	if len(related.Pages) != 1 || len(related.Rules) != 1 || related.Rules[0].Statement() != "Um por pedido." || related.Rules[0].Page.ID != page {
		t.Errorf("documentação do caso: %+v", related)
	}

	report, err := svc.ProjectReport(ctx, root, project.ID, domain.ReportFilter{Period: domain.PeriodYear})
	must(t, err)
	modules := []string{}
	for _, row := range report.ByModule {
		modules = append(modules, row.Tag)
	}
	if want := []string{"cupom", "smoke"}; !slices.Equal(modules, want) || !slices.Equal(report.Tags, want) {
		t.Errorf("módulos do relatório: %q, filtro: %q", modules, report.Tags)
	}
}
