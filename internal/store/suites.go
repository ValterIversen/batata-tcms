package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

func (s *Store) ListSuites(ctx context.Context, projectID int64) ([]domain.Suite, error) {
	rows, err := s.q.ListSuites(ctx, projectID)
	if err != nil {
		return nil, translate(err)
	}
	suites := make([]domain.Suite, 0, len(rows))
	for _, row := range rows {
		suites = append(suites, suiteFromRow(row))
	}
	return suites, nil
}

func (s *Store) GetSuite(ctx context.Context, id int64) (domain.Suite, error) {
	row, err := s.q.GetSuite(ctx, id)
	if err != nil {
		return domain.Suite{}, translate(err)
	}
	return suiteFromRow(row), nil
}

func (s *Store) CreateSuite(ctx context.Context, projectID int64, parentID *int64, name string, now time.Time) (domain.Suite, error) {
	position, err := s.q.NextSuitePosition(ctx, sqlcgen.NextSuitePositionParams{
		ProjectID: projectID,
		ParentID:  nullInt(parentID),
	})
	if err != nil {
		return domain.Suite{}, translate(err)
	}

	row, err := s.q.CreateSuite(ctx, sqlcgen.CreateSuiteParams{
		ProjectID: projectID,
		ParentID:  nullInt(parentID),
		Name:      name,
		Position:  position,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.Suite{}, translate(err)
	}
	return suiteFromRow(row), nil
}

func (s *Store) RenameSuite(ctx context.Context, id int64, name string, now time.Time) error {
	return translate(s.q.RenameSuite(ctx, sqlcgen.RenameSuiteParams{
		ID:        id,
		Name:      name,
		UpdatedAt: now.Unix(),
	}))
}

func (s *Store) MoveSuite(ctx context.Context, id int64, parentID *int64, position int64, now time.Time) error {
	return translate(s.q.MoveSuite(ctx, sqlcgen.MoveSuiteParams{
		ID:        id,
		ParentID:  nullInt(parentID),
		Position:  position,
		UpdatedAt: now.Unix(),
	}))
}

func (s *Store) DeleteSuite(ctx context.Context, id int64) error {
	return translate(s.q.DeleteSuite(ctx, id))
}

// SuiteIsEmpty diz se a suíte pode ser excluída sem levar junto subpastas ou
// casos.
func (s *Store) SuiteIsEmpty(ctx context.Context, id int64) (bool, error) {
	subSuites, err := s.q.CountSubSuites(ctx, nullInt(&id))
	if err != nil {
		return false, translate(err)
	}
	cases, err := s.q.CountCasesInSuite(ctx, id)
	if err != nil {
		return false, translate(err)
	}
	return subSuites == 0 && cases == 0, nil
}

// NextSuitePosition devolve a próxima posição livre dentro de um pai.
func (s *Store) NextSuitePosition(ctx context.Context, projectID int64, parentID *int64) (int64, error) {
	position, err := s.q.NextSuitePosition(ctx, sqlcgen.NextSuitePositionParams{
		ProjectID: projectID,
		ParentID:  nullInt(parentID),
	})
	if err != nil {
		return 0, translate(err)
	}
	return position, nil
}

// suiteTreeCTE lista a suíte informada e todas as que estão dentro dela.
const suiteTreeCTE = `WITH RECURSIVE tree(id) AS (
	SELECT ?
	UNION
	SELECT s.id FROM suites s JOIN tree t ON s.parent_id = t.id
)`

// ArchiveSuite arquiva a suíte com tudo que está dentro dela. O que já estava
// arquivado mantém o horário antigo, e por isso não volta em RestoreSuite.
func (s *Store) ArchiveSuite(ctx context.Context, id int64, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, suiteTreeCTE+`
			UPDATE suites SET archived_at = ?, updated_at = ?
			WHERE id IN (SELECT id FROM tree) AND archived_at IS NULL`,
			id, now.Unix(), now.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, suiteTreeCTE+`
			UPDATE test_cases SET archived_at = ?, updated_at = ?
			WHERE suite_id IN (SELECT id FROM tree) AND archived_at IS NULL`,
			id, now.Unix(), now.Unix())
		return err
	})
}

// RestoreSuite desfaz o ArchiveSuite: volta só o que foi arquivado junto.
func (s *Store) RestoreSuite(ctx context.Context, id int64, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var archivedAt sql.NullInt64
		if err := tx.QueryRowContext(ctx, "SELECT archived_at FROM suites WHERE id = ?", id).Scan(&archivedAt); err != nil {
			return err
		}
		if !archivedAt.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, suiteTreeCTE+`
			UPDATE suites SET archived_at = NULL, updated_at = ?
			WHERE id IN (SELECT id FROM tree) AND archived_at = ?`,
			id, now.Unix(), archivedAt.Int64); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, suiteTreeCTE+`
			UPDATE test_cases SET archived_at = NULL, updated_at = ?
			WHERE suite_id IN (SELECT id FROM tree) AND archived_at = ?`,
			id, now.Unix(), archivedAt.Int64)
		return err
	})
}

// CaseCountsBySuite conta os casos de cada suíte do projeto.
func (s *Store) CaseCountsBySuite(ctx context.Context, projectID int64, includeArchived bool) (map[int64]int, error) {
	const query = `
		SELECT suite_id, COUNT(*)
		FROM test_cases
		WHERE project_id = ? AND (? = 1 OR archived_at IS NULL)
		GROUP BY suite_id`

	rows, err := s.db.QueryContext(ctx, query, projectID, boolToInt(includeArchived))
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	counts := map[int64]int{}
	for rows.Next() {
		var suiteID int64
		var count int
		if err := rows.Scan(&suiteID, &count); err != nil {
			return nil, err
		}
		counts[suiteID] = count
	}
	return counts, rows.Err()
}

func suiteFromRow(row sqlcgen.Suite) domain.Suite {
	suite := domain.Suite{
		ID:        row.ID,
		ProjectID: row.ProjectID,
		Name:      row.Name,
		Position:  row.Position,
		Archived:  row.ArchivedAt.Valid,
		CreatedAt: toTime(row.CreatedAt),
		UpdatedAt: toTime(row.UpdatedAt),
	}
	if row.ParentID.Valid {
		parent := row.ParentID.Int64
		suite.ParentID = &parent
	}
	return suite
}

func nullInt(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}
