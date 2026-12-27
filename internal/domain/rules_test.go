package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestRuleTagsBringTheirModule(t *testing.T) {
	for raw, want := range map[string]string{
		"cupom:rn-02":                 "cupom|cupom:rn-02",
		" Cupom : RN 02 , smoke":      "cupom|cupom:rn-02|smoke",
		"cupom:rn_02, cupom:rn-02":    "cupom|cupom:rn-02",
		"cupom:rn02":                  "cupom|cupom:rn02",
		"frete grátis:br-7, cupom":    "frete grátis|frete grátis:br-7|cupom",
		"cupom, frete, frete:rn-1":    "cupom|frete|frete:rn-1",
		"http://loja, a:b, rn-02, :":  "http://loja|a:b|rn-02|:",
		"cupom:rn-02a, :rn-1, x:rn-":  "cupom:rn-02a|:rn-1|x:rn-",
		"loja:checkout:rn-3, turno:1": "loja:checkout|loja:checkout:rn-3|turno:1",
	} {
		if got := strings.Join(NormalizeTags(raw), "|"); got != want {
			t.Errorf("%q: esperado %q, obtido %q", raw, want, got)
		}
	}

	tags := []string{"cupom", "cupom:rn-02", "a:b"}
	if got := ModuleTags(tags); !slices.Equal(got, []string{"cupom", "a:b"}) || len(tags) != 3 || tags[1] != "cupom:rn-02" {
		t.Errorf("tags de módulo: %q, e a lista original ficou %q", got, tags)
	}
}

func TestRuleStatementDropsTheCode(t *testing.T) {
	for text, want := range map[string]string{
		"RN-02 O cupom vencido é recusado.":  "O cupom vencido é recusado.",
		"RN-02: Até 30%":                     "Até 30%",
		"rn 2 — Só um por pedido":            "Só um por pedido",
		"RN-04 | Frete grátis | Acima de 20": "Frete grátis | Acima de 20",
		"BR-7. One coupon":                   "One coupon",
		"RN-09":                              "",
		"RN-10 -5% no Pix":                   "-5% no Pix",
	} {
		if got := (DocRule{Text: text}).Statement(); got != want {
			t.Errorf("%q: esperado %q, obtido %q", text, want, got)
		}
	}
}

func rulesOf(id int64, tags string, codes ...string) PageRules {
	page := PageRules{Page: DocPage{ID: id, Tags: NormalizeTags(tags)}}
	for _, code := range codes {
		page.Rules = append(page.Rules, DocRule{ID: code})
	}
	return page
}

// As regras de cada página recomeçam do 1, e as páginas de um módulo costumam
// ter uma tag em comum. Cada regra precisa de uma tag que leve só a ela.
func TestEachRuleGetsItsOwnTag(t *testing.T) {
	rules := TagRules([]PageRules{
		rulesOf(1, "checkout", "rn-01"),
		rulesOf(2, "checkout, cupom", "rn-01", "rn-02"),
		rulesOf(3, "checkout, frete", "rn-01"),
		rulesOf(4, "pedido", "rn-01", "rn-02"),
		rulesOf(5, "pedido", "rn-01"),
		rulesOf(6, "", "rn-01"),
		rulesOf(7, "checkout"),
	})
	got := []string{}
	for _, rule := range rules {
		line := strings.Join(rule.Tags, "+")
		if rule.Shared {
			line += " repetida"
		}
		got = append(got, line)
	}
	want := []string{
		"checkout:rn-01",
		"cupom:rn-01",
		// Nenhuma outra página do checkout tem a RN-02, então a tag dele também vale.
		"cupom:rn-02+checkout:rn-02",
		"frete:rn-01",
		"pedido:rn-01 repetida",
		"pedido:rn-02",
		"pedido:rn-01 repetida",
		"",
	}
	if !slices.Equal(got, want) {
		t.Errorf("esperado %q\nobtido   %q", want, got)
	}
}

func TestRuleCoverage(t *testing.T) {
	rules := TagRules([]PageRules{
		rulesOf(1, "checkout, cupom", "rn-01", "rn-02", "rn-03"),
		rulesOf(2, "checkout", "rn-01"),
		rulesOf(3, "pedido", "rn-01"),
		rulesOf(4, "pedido", "rn-01"),
	})
	links := map[string]TagLinks{
		"cupom:rn-01":    {Cases: []CaseRef{{ID: 9, Seq: 9}, {ID: 2, Seq: 2}}, Bugs: []int64{1, 2}},
		"cupom:rn-02":    {Cases: []CaseRef{{ID: 2, Seq: 2}}, Bugs: []int64{3}},
		"checkout:rn-02": {Cases: []CaseRef{{ID: 1, Seq: 1}, {ID: 2, Seq: 2}}, Bugs: []int64{3}},
		"pedido:rn-01":   {Cases: []CaseRef{{ID: 5, Seq: 5}}},
		"cupom:rn-09":    {Cases: []CaseRef{{ID: 7, Seq: 7}}},
		"antiga:rn-01":   {Cases: []CaseRef{{ID: 8, Seq: 8}}},
		"antiga:rn-02":   {Bugs: []int64{4}},
	}
	LinkRules(rules, links)

	seqs := func(rule RuleCoverage) []int64 {
		out := []int64{}
		for _, ref := range rule.Cases {
			out = append(out, ref.Seq)
		}
		return out
	}
	if got := seqs(rules[0]); !slices.Equal(got, []int64{2, 9}) || rules[0].OpenBugs != 2 {
		t.Errorf("RN-01: casos %v e %d bugs", got, rules[0].OpenBugs)
	}
	// O caso e o bug que têm as duas tags contam uma vez.
	if got := seqs(rules[1]); !slices.Equal(got, []int64{1, 2}) || rules[1].OpenBugs != 1 {
		t.Errorf("RN-02: casos %v e %d bugs", got, rules[1].OpenBugs)
	}
	if rules[2].Covered() || rules[3].Covered() {
		t.Error("a RN-03 e a RN-01 do checkout não têm caso")
	}
	// Sem saber de qual página é o caso, nenhuma das duas conta.
	if !rules[4].Shared || len(rules[4].Cases) != 1 || rules[4].Covered() || rules[5].Covered() {
		t.Errorf("código repetido em duas páginas: %+v", rules[4])
	}
	if got := CountCovered(rules); got != 2 {
		t.Errorf("esperadas 2 regras cobertas, obtidas %d", got)
	}

	unknown := UnknownRules(rules, links)
	if len(unknown) != 2 || unknown[0].Tag != "antiga:rn-01" || unknown[1].Tag != "cupom:rn-09" {
		t.Errorf("tags sem regra: %+v", unknown)
	}
}
