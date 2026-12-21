package domain

import "testing"

func TestProgress(t *testing.T) {
	p := NewProgress(map[ResultStatus]int{
		ResultPassed:  6,
		ResultFailed:  2,
		ResultBlocked: 1,
		ResultNotRun:  1,
	})

	if p.Total != 10 {
		t.Errorf("total esperado 10, obtido %d", p.Total)
	}
	if p.Executed() != 9 {
		t.Errorf("executados esperado 9, obtido %d", p.Executed())
	}
	if p.Done() {
		t.Error("ainda falta um caso, não deveria estar concluída")
	}
	// 6 de 9 executados = 66%.
	if p.PassRate() != 66 {
		t.Errorf("taxa esperada 66, obtida %d", p.PassRate())
	}
}

func TestProgressEmpty(t *testing.T) {
	p := NewProgress(nil)

	if p.Total != 0 || p.Executed() != 0 {
		t.Errorf("progresso vazio inesperado: %+v", p)
	}
	if p.PassRate() != 0 {
		t.Errorf("sem execução a taxa deve ser 0, obtida %d", p.PassRate())
	}
	if p.Done() {
		t.Error("execução sem casos não conta como concluída")
	}
}

func TestProgressAllExecuted(t *testing.T) {
	p := NewProgress(map[ResultStatus]int{ResultPassed: 3, ResultSkipped: 1})

	if !p.Done() {
		t.Error("sem casos pendentes, deveria estar concluída")
	}
	if p.PassRate() != 75 {
		t.Errorf("taxa esperada 75, obtida %d", p.PassRate())
	}
}

func TestPercent(t *testing.T) {
	if got := Percent(1, 4); got != 25 {
		t.Errorf("esperado 25, obtido %d", got)
	}
	if got := Percent(1, 0); got != 0 {
		t.Errorf("divisão por zero deveria devolver 0, obtido %d", got)
	}
}

func TestNextPendingCase(t *testing.T) {
	results := []Result{
		{CaseID: 10, Status: ResultPassed},
		{CaseID: 20, Status: ResultNotRun},
		{CaseID: 30, Status: ResultNotRun},
	}

	// A partir do primeiro, o próximo pendente é o 20.
	if next, ok := NextPendingCase(results, 10, 1); !ok || next != 20 {
		t.Errorf("esperado 20, obtido %d (ok=%v)", next, ok)
	}

	// A partir do último, dá a volta e encontra o 20.
	if next, ok := NextPendingCase(results, 30, 1); !ok || next != 20 {
		t.Errorf("esperado 20 ao dar a volta, obtido %d (ok=%v)", next, ok)
	}

	// Sem caso atual, pega o primeiro pendente.
	if next, ok := NextPendingCase(results, 0, 1); !ok || next != 20 {
		t.Errorf("esperado 20, obtido %d (ok=%v)", next, ok)
	}

	// Tudo executado: não há próximo.
	done := []Result{{CaseID: 1, Status: ResultPassed}, {CaseID: 2, Status: ResultFailed}}
	if _, ok := NextPendingCase(done, 1, 1); ok {
		t.Error("sem pendências, não deveria haver próximo caso")
	}
}

func TestResultStatusExecuted(t *testing.T) {
	if ResultNotRun.Executed() {
		t.Error("not_run não conta como executado")
	}
	for _, status := range ResultStatuses {
		if !status.Executed() {
			t.Errorf("%q deveria contar como executado", status)
		}
	}
}

// Quem executa recebe primeiro os próprios casos, depois os sem responsável.
func TestNextPendingCasePrefersOwnCases(t *testing.T) {
	me, other := int64(1), int64(2)
	results := []Result{
		{CaseID: 10, Status: ResultNotRun, AssigneeID: &other},
		{CaseID: 20, Status: ResultNotRun},
		{CaseID: 30, Status: ResultNotRun, AssigneeID: &me},
	}

	for _, want := range []int64{30, 20, 10} {
		next, ok := NextPendingCase(results, 0, me)
		if !ok || next != want {
			t.Fatalf("esperado %d, obtido %d (ok=%v)", want, next, ok)
		}
		for i := range results {
			if results[i].CaseID == next {
				results[i].Status = ResultPassed
			}
		}
	}
}
