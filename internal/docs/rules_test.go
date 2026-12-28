package docs

import (
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

func TestRulesAreFoundWhereverTheAnchorIs(t *testing.T) {
	rules := Rules(strings.Join([]string{
		"O cupom dá desconto. RN-09 no meio do texto não é regra.",
		"",
		"- **RN-01** Um cupom por pedido.",
		"- **RN-02** Desconto máximo de",
		"  30% do total.",
		"  - Vale também no aplicativo.",
		"- Item comum",
		"  - **RN-03** Regra dentro de um item comum.",
		"",
		"| Código | Regra |",
		"| --- | --- |",
		"| RN-04 | Frete grátis acima de R$ 200 |",
		"",
		"RN-05 Um parágrafo solto também vale.",
		"",
		"### RN-10 Cupom vencido",
		"",
		"É recusado com o aviso \"Cupom vencido\".",
		"",
		"### Outro assunto",
		"",
		"- **RN-01** Repetida, fica a primeira.",
		"- **rn 6** Escrita de outro jeito.",
	}, "\n"))

	want := []domain.DocRule{
		{ID: "rn-01", Code: "RN-01", Number: 1, Text: "RN-01 Um cupom por pedido."},
		{ID: "rn-02", Code: "RN-02", Number: 2, Text: "RN-02 Desconto máximo de 30% do total. Vale também no aplicativo."},
		{ID: "rn-03", Code: "RN-03", Number: 3, Text: "RN-03 Regra dentro de um item comum."},
		{ID: "rn-04", Code: "RN-04", Number: 4, Text: "RN-04 | Frete grátis acima de R$ 200"},
		{ID: "rn-05", Code: "RN-05", Number: 5, Text: "RN-05 Um parágrafo solto também vale."},
		{ID: "rn-10", Code: "RN-10", Number: 10, Text: "RN-10 Cupom vencido É recusado com o aviso \"Cupom vencido\"."},
		{ID: "rn-6", Code: "RN-6", Number: 6, Text: "rn 6 Escrita de outro jeito."},
	}
	if len(rules) != len(want) {
		t.Fatalf("regras: %+v", rules)
	}
	for i := range want {
		if rules[i] != want[i] {
			t.Errorf("regra %d:\n veio %+v\nquero %+v", i, rules[i], want[i])
		}
	}
	if got := Rules("Sem regras aqui.\n\n- item"); len(got) != 0 {
		t.Errorf("texto sem regras: %+v", got)
	}
}

func TestRuleChangesAndHistory(t *testing.T) {
	v1 := "- **RN-01** Um cupom por pedido.\n- **RN-02** Desconto de até 30%."
	// Só a formatação mudou na RN-01: o texto da regra é o mesmo.
	v2 := "- RN-01 Um cupom por pedido.\n- **RN-02** Desconto de até 40%.\n- **RN-03** Não vale no frete."
	v3 := "- **RN-02** Desconto de até 40%.\n- **RN-03** Não vale no frete."

	changes := RuleChanges(v1, v2)
	want := []domain.DocRuleChange{
		{ID: "rn-02", Code: "RN-02", Kind: domain.RuleChanged, Before: "RN-02 Desconto de até 30%.", After: "RN-02 Desconto de até 40%."},
		{ID: "rn-03", Code: "RN-03", Kind: domain.RuleAdded, After: "RN-03 Não vale no frete."},
	}
	if len(changes) != len(want) || changes[0] != want[0] || changes[1] != want[1] {
		t.Errorf("mudanças: %+v", changes)
	}
	if changes := RuleChanges(v2, v3); len(changes) != 1 || changes[0].Kind != domain.RuleRemoved || changes[0].Before != "RN-01 Um cupom por pedido." {
		t.Errorf("regra retirada: %+v", changes)
	}

	// O histórico vem da versão mais nova para a mais antiga, como na tela.
	versions := []domain.DocVersion{{Number: 3, Body: v3}, {Number: 2, Body: v2}, {Number: 1, Body: v1}}
	steps := RuleHistory(versions, "rn-02")
	if len(steps) != 2 || steps[0].Version.Number != 2 || steps[0].Change.Kind != domain.RuleChanged || steps[1].Version.Number != 1 || steps[1].Change.Kind != domain.RuleAdded {
		t.Errorf("história da RN-02: %+v", steps)
	}
	steps = RuleHistory(versions, "rn-01")
	if len(steps) != 2 || steps[0].Version.Number != 3 || steps[0].Change.Kind != domain.RuleRemoved {
		t.Errorf("história da RN-01: %+v", steps)
	}

	// A RN-01 saiu, mas continua na lista para contar a história dela.
	all := AllRules(append([]domain.DocVersion{{Number: 4, Body: "- **RN-10** Nova.\n" + v3}}, versions...))
	codes := []string{}
	for _, rule := range all {
		codes = append(codes, rule.Code)
	}
	if strings.Join(codes, " ") != "RN-01 RN-02 RN-03 RN-10" {
		t.Errorf("todas as regras: %v", codes)
	}
}
