package domain

import "time"

// TestPlan é um conjunto nomeado de casos com as versões fixadas, reutilizável
// em várias runs.
type TestPlan struct {
	ID          int64
	ProjectID   int64
	Name        string
	Description string
	Active      bool
	ItemCount   int
	// CreatedBy é nulo nos planos anteriores aos perfis.
	CreatedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PlanItem é um caso dentro do plano, sempre em uma versão específica.
type PlanItem struct {
	CaseID    int64
	VersionID int64
	Position  int64
	Seq       int64
	SuiteID   int64
	Archived  bool
	Version   int64
	Status    CaseStatus
	Title     string
	Priority  Priority
	Automated bool
	TypeName  string

	// LatestReady é a última versão pronta do caso. Quando for maior que
	// Version, o plano está preso a uma versão antiga — a tela avisa.
	LatestReady int64
}

// Outdated diz se existe uma versão pronta mais nova que a fixada no plano.
func (i PlanItem) Outdated() bool {
	return i.LatestReady > i.Version
}
