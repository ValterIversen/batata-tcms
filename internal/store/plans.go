package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

func (s *Store) GetTestPlan(ctx context.Context, id int64) (domain.TestPlan, error) {
	row, err := s.q.GetTestPlan(ctx, id)
	if err != nil {
		return domain.TestPlan{}, translate(err)
	}

	plan := planFromRow(row)
	count, err := s.q.CountPlanItems(ctx, id)
	if err != nil {
		return domain.TestPlan{}, translate(err)
	}
	plan.ItemCount = int(count)

	return plan, nil
}

// ListTestPlans devolve os planos do projeto, com a contagem de casos.
func (s *Store) ListTestPlans(ctx context.Context, projectID int64, onlyActive bool) ([]domain.TestPlan, error) {
	var rows []sqlcgen.TestPlan
	var err error

	if onlyActive {
		rows, err = s.q.ListActiveTestPlans(ctx, projectID)
	} else {
		rows, err = s.q.ListTestPlans(ctx, projectID)
	}
	if err != nil {
		return nil, translate(err)
	}

	plans := make([]domain.TestPlan, 0, len(rows))
	for _, row := range rows {
		plan := planFromRow(row)
		count, err := s.q.CountPlanItems(ctx, row.ID)
		if err != nil {
			return nil, translate(err)
		}
		plan.ItemCount = int(count)
		plans = append(plans, plan)
	}

	return plans, nil
}

func (s *Store) CreateTestPlan(ctx context.Context, projectID int64, name, description string, createdBy int64, now time.Time) (domain.TestPlan, error) {
	row, err := s.q.CreateTestPlan(ctx, sqlcgen.CreateTestPlanParams{
		ProjectID:   projectID,
		Name:        name,
		Description: description,
		CreatedBy:   nullInt(&createdBy),
		CreatedAt:   now.Unix(),
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.TestPlan{}, translate(err)
	}
	return planFromRow(row), nil
}

func (s *Store) UpdateTestPlan(ctx context.Context, id int64, name, description string, active bool, now time.Time) (domain.TestPlan, error) {
	row, err := s.q.UpdateTestPlan(ctx, sqlcgen.UpdateTestPlanParams{
		ID:          id,
		Name:        name,
		Description: description,
		Active:      boolToInt(active),
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.TestPlan{}, translate(err)
	}
	return planFromRow(row), nil
}

func (s *Store) DeleteTestPlan(ctx context.Context, id int64) error {
	return translate(s.q.DeleteTestPlan(ctx, id))
}

// AddPlanItem inclui o caso no plano ou troca a versão fixada, se ele já
// estiver lá.
func (s *Store) AddPlanItem(ctx context.Context, planID, caseID, versionID int64) error {
	position, err := s.q.NextPlanItemPosition(ctx, planID)
	if err != nil {
		return translate(err)
	}

	return translate(s.q.AddPlanItem(ctx, sqlcgen.AddPlanItemParams{
		PlanID:    planID,
		CaseID:    caseID,
		VersionID: versionID,
		Position:  position,
	}))
}

// AddPlanItems inclui vários casos de uma vez.
func (s *Store) AddPlanItems(ctx context.Context, planID int64, cases []PinnedCase) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		position, err := q.NextPlanItemPosition(ctx, planID)
		if err != nil {
			return err
		}
		for i, pinned := range cases {
			if err := q.AddPlanItem(ctx, sqlcgen.AddPlanItemParams{
				PlanID:    planID,
				CaseID:    pinned.CaseID,
				VersionID: pinned.VersionID,
				Position:  position + int64(i),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) RemovePlanItem(ctx context.Context, planID, caseID int64) error {
	return translate(s.q.RemovePlanItem(ctx, sqlcgen.RemovePlanItemParams{
		PlanID: planID,
		CaseID: caseID,
	}))
}

func (s *Store) ListPlanItems(ctx context.Context, planID int64) ([]domain.PlanItem, error) {
	rows, err := s.q.ListPlanItems(ctx, planID)
	if err != nil {
		return nil, translate(err)
	}

	items := make([]domain.PlanItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, domain.PlanItem{
			CaseID:      row.CaseID,
			VersionID:   row.VersionID,
			Position:    row.Position,
			Seq:         row.Seq,
			SuiteID:     row.SuiteID,
			Archived:    row.ArchivedAt.Valid,
			Version:     row.Version,
			Status:      domain.CaseStatus(row.Status),
			Title:       row.Title,
			Priority:    domain.Priority(row.Priority),
			Automated:   intToBool(row.Automated),
			TypeName:    row.TypeName,
			LatestReady: asInt64(row.LatestReady),
		})
	}

	return items, nil
}

func planFromRow(row sqlcgen.TestPlan) domain.TestPlan {
	plan := domain.TestPlan{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		Name:        row.Name,
		Description: row.Description,
		Active:      intToBool(row.Active),
		CreatedAt:   toTime(row.CreatedAt),
		UpdatedAt:   toTime(row.UpdatedAt),
	}
	if row.CreatedBy.Valid {
		plan.CreatedBy = &row.CreatedBy.Int64
	}
	return plan
}

// asInt64 lida com colunas agregadas, que o sqlc tipa como interface{} no
// SQLite e que vêm nulas quando não há linhas.
func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}
