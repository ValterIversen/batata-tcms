package domain

import (
	"testing"
	"time"
)

func TestWeekStart(t *testing.T) {
	// Quarta-feira, 23/09/2026 → segunda, 21/09/2026.
	quarta := time.Date(2026, 9, 23, 15, 30, 0, 0, time.UTC)
	if got := WeekStart(quarta); !got.Equal(time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("esperado 21/09, obtido %s", got.Format("02/01/2006"))
	}

	// Domingo pertence à semana que começou na segunda anterior.
	domingo := time.Date(2026, 9, 27, 23, 0, 0, 0, time.UTC)
	if got := WeekStart(domingo); !got.Equal(time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("esperado 21/09 para domingo, obtido %s", got.Format("02/01/2006"))
	}

	// Segunda devolve ela mesma, zerada.
	segunda := time.Date(2026, 9, 21, 8, 0, 0, 0, time.UTC)
	if got := WeekStart(segunda); !got.Equal(time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("esperado 21/09, obtido %s", got.Format("02/01/2006"))
	}
}

func TestFillWeeks(t *testing.T) {
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	semanaAtual := WeekStart(now)
	semanaAnterior := semanaAtual.AddDate(0, 0, -7)

	points := FillWeeks(map[time.Time]int{
		semanaAtual:    5,
		semanaAnterior: 2,
	}, 4, now)

	if len(points) != 4 {
		t.Fatalf("esperadas 4 semanas, obtidas %d", len(points))
	}
	// As duas primeiras não têm registros e devem vir com zero.
	if points[0].Count != 0 || points[1].Count != 0 {
		t.Errorf("semanas vazias deveriam vir com zero: %+v", points[:2])
	}
	if points[2].Count != 2 {
		t.Errorf("penúltima semana esperada 2, obtida %d", points[2].Count)
	}
	if points[3].Count != 5 {
		t.Errorf("semana atual esperada 5, obtida %d", points[3].Count)
	}
	// As semanas vêm em ordem crescente, de 7 em 7 dias.
	for i := 1; i < len(points); i++ {
		if !points[i].Start.Equal(points[i-1].Start.AddDate(0, 0, 7)) {
			t.Errorf("semanas fora de sequência na posição %d", i)
		}
	}

	if got := FillWeeks(nil, 0, now); got != nil {
		t.Errorf("zero semanas deveria devolver nil, obtido %v", got)
	}
}

func TestMaxCount(t *testing.T) {
	points := []WeekPoint{{Count: 1}, {Count: 7}, {Count: 3}}
	if got := MaxCount(points); got != 7 {
		t.Errorf("esperado 7, obtido %d", got)
	}
	if got := MaxCount(nil); got != 0 {
		t.Errorf("série vazia deveria devolver 0, obtido %d", got)
	}
}

func TestFailuresKeepsFailedAndBlocked(t *testing.T) {
	results := []Result{
		{CaseID: 1, Status: ResultPassed},
		{CaseID: 2, Status: ResultFailed},
		{CaseID: 3, Status: ResultBlocked},
		{CaseID: 4, Status: ResultSkipped},
		{CaseID: 5, Status: ResultNotRun},
	}

	failures := Failures(results)
	if len(failures) != 2 {
		t.Fatalf("esperadas 2 falhas, obtidas %d", len(failures))
	}
	if failures[0].CaseID != 2 || failures[1].CaseID != 3 {
		t.Errorf("falhas inesperadas: %+v", failures)
	}
}

func TestProjectReportCoverage(t *testing.T) {
	report := ProjectReport{TotalCases: 40, CoveredCases: 10}
	if got := report.Coverage(); got != 25 {
		t.Errorf("cobertura esperada 25, obtida %d", got)
	}

	vazio := ProjectReport{}
	if got := vazio.Coverage(); got != 0 {
		t.Errorf("projeto sem casos deveria ter cobertura 0, obtida %d", got)
	}
}
