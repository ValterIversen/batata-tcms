package domain

import "testing"

func TestNormalizeTags(t *testing.T) {
	tags := NormalizeTags(" Regressão , smoke,  SMOKE , , cupom ")

	want := []string{"regressão", "smoke", "cupom"}
	if len(tags) != len(want) {
		t.Fatalf("esperadas %d tags, obtidas %d (%v)", len(want), len(tags), tags)
	}
	for i, tag := range want {
		if tags[i] != tag {
			t.Errorf("posição %d: esperado %q, obtido %q", i, tag, tags[i])
		}
	}

	if got := NormalizeTags("   "); len(got) != 0 {
		t.Errorf("entrada vazia deveria gerar lista vazia, obtido %v", got)
	}
}

func TestCleanStepsDropsEmptyAndRenumbers(t *testing.T) {
	steps := CleanSteps([]Step{
		{Position: 0, Action: "  Abrir a tela ", Expected: " Tela aberta "},
		{Position: 1, Action: "   ", Expected: "  "},
		{Position: 2, Action: "Salvar", Expected: ""},
	})

	if len(steps) != 2 {
		t.Fatalf("esperados 2 passos, obtidos %d", len(steps))
	}
	if steps[0].Action != "Abrir a tela" || steps[0].Expected != "Tela aberta" {
		t.Errorf("espaços deveriam ser removidos: %+v", steps[0])
	}
	if steps[1].Position != 1 {
		t.Errorf("os passos deveriam ser renumerados, obtido %d", steps[1].Position)
	}
}

func TestBuildSuiteTree(t *testing.T) {
	id := func(v int64) *int64 { return &v }

	suites := []Suite{
		{ID: 1, Name: "Produto"},
		{ID: 2, Name: "Desconto", ParentID: id(1)},
		{ID: 3, Name: "Cupom", ParentID: id(2)},
		{ID: 4, Name: "Checkout"},
	}

	roots := BuildSuiteTree(suites, map[int64]int{3: 5})

	if len(roots) != 2 {
		t.Fatalf("esperadas 2 raízes, obtidas %d", len(roots))
	}
	if roots[0].Suite.Name != "Produto" || len(roots[0].Children) != 1 {
		t.Fatalf("a árvore não foi montada: %+v", roots[0])
	}

	cupom := roots[0].Children[0].Children[0]
	if cupom.Suite.Name != "Cupom" {
		t.Fatalf("esperado Cupom no terceiro nível, obtido %q", cupom.Suite.Name)
	}
	if cupom.Depth != 2 {
		t.Errorf("profundidade esperada 2, obtida %d", cupom.Depth)
	}
	if cupom.CaseCount != 5 {
		t.Errorf("contagem de casos esperada 5, obtida %d", cupom.CaseCount)
	}
}

func TestBuildSuiteTreeKeepsOrphans(t *testing.T) {
	missing := int64(99)
	roots := BuildSuiteTree([]Suite{{ID: 1, Name: "Órfã", ParentID: &missing}}, nil)

	if len(roots) != 1 {
		t.Fatalf("a suíte órfã deveria aparecer como raiz, obtidas %d raízes", len(roots))
	}
}

func TestSuiteDescendants(t *testing.T) {
	id := func(v int64) *int64 { return &v }

	suites := []Suite{
		{ID: 1},
		{ID: 2, ParentID: id(1)},
		{ID: 3, ParentID: id(2)},
		{ID: 4},
	}

	got := SuiteDescendants(suites, 1)

	for _, want := range []int64{1, 2, 3} {
		if !got[want] {
			t.Errorf("a suíte %d deveria estar entre os descendentes", want)
		}
	}
	if got[4] {
		t.Error("a suíte 4 não é descendente da 1")
	}
}

func TestCaseKey(t *testing.T) {
	if got := CaseKey("APP", 123); got != "APP-123" {
		t.Errorf("esperado APP-123, obtido %q", got)
	}
}
