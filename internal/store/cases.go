package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// --- Tipos de caso de teste ---

func (s *Store) ListCaseTypes(ctx context.Context, onlyActive bool) ([]domain.CaseType, error) {
	var rows []sqlcgen.CaseType
	var err error

	if onlyActive {
		rows, err = s.q.ListActiveCaseTypes(ctx)
	} else {
		rows, err = s.q.ListCaseTypes(ctx)
	}
	if err != nil {
		return nil, translate(err)
	}

	types := make([]domain.CaseType, 0, len(rows))
	for _, row := range rows {
		types = append(types, domain.CaseType{
			ID:     row.ID,
			Name:   row.Name,
			Active: intToBool(row.Active),
		})
	}
	return types, nil
}

func (s *Store) GetCaseType(ctx context.Context, id int64) (domain.CaseType, error) {
	row, err := s.q.GetCaseType(ctx, id)
	if err != nil {
		return domain.CaseType{}, translate(err)
	}
	return domain.CaseType{ID: row.ID, Name: row.Name, Active: intToBool(row.Active)}, nil
}

func (s *Store) CreateCaseType(ctx context.Context, name string, now time.Time) (domain.CaseType, error) {
	row, err := s.q.CreateCaseType(ctx, sqlcgen.CreateCaseTypeParams{
		Name:      name,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.CaseType{}, translate(err)
	}
	return domain.CaseType{ID: row.ID, Name: row.Name, Active: intToBool(row.Active)}, nil
}

func (s *Store) UpdateCaseType(ctx context.Context, id int64, name string, active bool, now time.Time) (domain.CaseType, error) {
	row, err := s.q.UpdateCaseType(ctx, sqlcgen.UpdateCaseTypeParams{
		ID:        id,
		Name:      name,
		Active:    boolToInt(active),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.CaseType{}, translate(err)
	}
	return domain.CaseType{ID: row.ID, Name: row.Name, Active: intToBool(row.Active)}, nil
}

// --- Casos de teste ---

func (s *Store) GetTestCase(ctx context.Context, id int64) (domain.TestCase, error) {
	row, err := s.q.GetTestCase(ctx, id)
	if err != nil {
		return domain.TestCase{}, translate(err)
	}
	return testCaseFromRow(row), nil
}

// CreateTestCase grava o caso e a sua primeira versão em rascunho, dentro de
// uma transação para o número do caso nunca ficar furado.
func (s *Store) CreateTestCase(ctx context.Context, projectID, suiteID int64, version domain.CaseVersion, now time.Time) (domain.TestCase, domain.CaseVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	seq, err := q.NextCaseSeq(ctx, projectID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, translate(err)
	}
	position, err := q.NextCasePosition(ctx, suiteID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, translate(err)
	}

	caseRow, err := q.CreateTestCase(ctx, sqlcgen.CreateTestCaseParams{
		ProjectID: projectID,
		SuiteID:   suiteID,
		Seq:       seq,
		Position:  position,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, translate(err)
	}

	created, err := insertVersion(ctx, q, caseRow.ID, 1, version, now)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	return testCaseFromRow(caseRow), created, nil
}

// CreateCaseVersion grava uma versão nova do caso, usada tanto para o primeiro
// rascunho quanto para a cópia de uma versão pronta.
func (s *Store) CreateCaseVersion(ctx context.Context, caseID int64, version domain.CaseVersion, now time.Time) (domain.CaseVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	number, err := q.NextCaseVersionNumber(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	created, err := insertVersion(ctx, q, caseID, number, version, now)
	if err != nil {
		return domain.CaseVersion{}, err
	}

	if err := q.TouchTestCase(ctx, sqlcgen.TouchTestCaseParams{ID: caseID, UpdatedAt: now.Unix()}); err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := tx.Commit(); err != nil {
		return domain.CaseVersion{}, err
	}
	return created, nil
}

// UpdateCaseVersion substitui o conteúdo de uma versão em rascunho, incluindo
// passos e tags.
func (s *Store) UpdateCaseVersion(ctx context.Context, versionID int64, version domain.CaseVersion, now time.Time) (domain.CaseVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	row, err := q.UpdateCaseVersion(ctx, sqlcgen.UpdateCaseVersionParams{
		ID:            versionID,
		Title:         version.Title,
		Preconditions: version.Preconditions,
		Priority:      string(version.Priority),
		TypeID:        nullInt(version.TypeID),
		Automated:     boolToInt(version.Automated),
		UpdatedAt:     now.Unix(),
	})
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := replaceStepsAndTags(ctx, q, versionID, version); err != nil {
		return domain.CaseVersion{}, err
	}

	if err := q.TouchTestCase(ctx, sqlcgen.TouchTestCaseParams{ID: row.CaseID, UpdatedAt: now.Unix()}); err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := tx.Commit(); err != nil {
		return domain.CaseVersion{}, err
	}

	result := versionFromRow(row)
	result.Steps = version.Steps
	result.Tags = version.Tags
	return result, nil
}

func insertVersion(ctx context.Context, q *sqlcgen.Queries, caseID, number int64, version domain.CaseVersion, now time.Time) (domain.CaseVersion, error) {
	row, err := q.CreateCaseVersion(ctx, sqlcgen.CreateCaseVersionParams{
		CaseID:        caseID,
		Version:       number,
		Status:        string(version.Status),
		Title:         version.Title,
		Preconditions: version.Preconditions,
		Priority:      string(version.Priority),
		TypeID:        nullInt(version.TypeID),
		Automated:     boolToInt(version.Automated),
		CreatedBy:     nullInt(version.CreatedBy),
		CreatedAt:     now.Unix(),
		UpdatedAt:     now.Unix(),
	})
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := replaceStepsAndTags(ctx, q, row.ID, version); err != nil {
		return domain.CaseVersion{}, err
	}

	created := versionFromRow(row)
	created.Steps = version.Steps
	created.Tags = version.Tags
	return created, nil
}

func replaceStepsAndTags(ctx context.Context, q *sqlcgen.Queries, versionID int64, version domain.CaseVersion) error {
	if err := q.DeleteCaseSteps(ctx, versionID); err != nil {
		return translate(err)
	}
	for i, step := range version.Steps {
		if err := q.CreateCaseStep(ctx, sqlcgen.CreateCaseStepParams{
			VersionID: versionID,
			Position:  int64(i),
			Action:    step.Action,
			Expected:  step.Expected,
		}); err != nil {
			return translate(err)
		}
	}

	if err := q.DeleteCaseTags(ctx, versionID); err != nil {
		return translate(err)
	}
	for _, tag := range version.Tags {
		if err := q.CreateCaseTag(ctx, sqlcgen.CreateCaseTagParams{VersionID: versionID, Tag: tag}); err != nil {
			return translate(err)
		}
	}

	return nil
}

func (s *Store) SetCaseVersionStatus(ctx context.Context, versionID int64, status domain.CaseStatus, now time.Time) error {
	return translate(s.q.SetCaseVersionStatus(ctx, sqlcgen.SetCaseVersionStatusParams{
		ID:        versionID,
		Status:    string(status),
		UpdatedAt: now.Unix(),
	}))
}

// GetCaseVersion traz a versão já com passos e tags carregados.
func (s *Store) GetCaseVersion(ctx context.Context, id int64) (domain.CaseVersion, error) {
	row, err := s.q.GetCaseVersion(ctx, id)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

func (s *Store) ListCaseVersions(ctx context.Context, caseID int64) ([]domain.CaseVersion, error) {
	rows, err := s.q.ListCaseVersions(ctx, caseID)
	if err != nil {
		return nil, translate(err)
	}
	versions := make([]domain.CaseVersion, 0, len(rows))
	for _, row := range rows {
		versions = append(versions, versionFromRow(row))
	}
	return versions, nil
}

// LatestCaseVersion é a versão de maior número, independentemente do status.
func (s *Store) LatestCaseVersion(ctx context.Context, caseID int64) (domain.CaseVersion, error) {
	row, err := s.q.LatestCaseVersion(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

// LatestReadyCaseVersion é a última versão pronta, que é a que entra em planos
// e runs.
func (s *Store) LatestReadyCaseVersion(ctx context.Context, caseID int64) (domain.CaseVersion, error) {
	row, err := s.q.LatestReadyCaseVersion(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

// DraftCaseVersion devolve o rascunho aberto do caso, se houver.
func (s *Store) DraftCaseVersion(ctx context.Context, caseID int64) (domain.CaseVersion, error) {
	row, err := s.q.DraftCaseVersion(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

func (s *Store) hydrateVersion(ctx context.Context, version domain.CaseVersion) (domain.CaseVersion, error) {
	steps, err := s.q.ListCaseSteps(ctx, version.ID)
	if err != nil {
		return version, translate(err)
	}
	version.Steps = make([]domain.Step, 0, len(steps))
	for _, step := range steps {
		version.Steps = append(version.Steps, domain.Step{
			Position: int(step.Position),
			Action:   step.Action,
			Expected: step.Expected,
		})
	}

	tags, err := s.q.ListCaseTags(ctx, version.ID)
	if err != nil {
		return version, translate(err)
	}
	version.Tags = tags

	if version.TypeID != nil {
		if caseType, err := s.GetCaseType(ctx, *version.TypeID); err == nil {
			version.TypeName = caseType.Name
		}
	}

	return version, nil
}

func (s *Store) MoveTestCase(ctx context.Context, id, suiteID, position int64, now time.Time) error {
	return translate(s.q.MoveTestCase(ctx, sqlcgen.MoveTestCaseParams{
		ID:        id,
		SuiteID:   suiteID,
		Position:  position,
		UpdatedAt: now.Unix(),
	}))
}

func (s *Store) SetTestCaseArchived(ctx context.Context, id int64, archivedAt *time.Time, now time.Time) error {
	var value sql.NullInt64
	if archivedAt != nil {
		value = sql.NullInt64{Int64: archivedAt.Unix(), Valid: true}
	}
	return translate(s.q.SetTestCaseArchived(ctx, sqlcgen.SetTestCaseArchivedParams{
		ID:         id,
		ArchivedAt: value,
		UpdatedAt:  now.Unix(),
	}))
}

func (s *Store) DeleteTestCase(ctx context.Context, id int64) error {
	return translate(s.q.DeleteTestCase(ctx, id))
}

func (s *Store) NextCasePosition(ctx context.Context, suiteID int64) (int64, error) {
	position, err := s.q.NextCasePosition(ctx, suiteID)
	return position, translate(err)
}

func (s *Store) ListProjectTags(ctx context.Context, projectID int64) ([]string, error) {
	tags, err := s.q.ListProjectTags(ctx, projectID)
	return tags, translate(err)
}

// ListCases devolve cada caso com a sua versão mais recente. A consulta é
// escrita à mão porque os filtros são dinâmicos.
func (s *Store) ListCases(ctx context.Context, projectID int64, filter domain.CaseFilter) ([]domain.CaseSummary, error) {
	var sb strings.Builder
	args := []any{projectID}

	sb.WriteString(`
		SELECT
			c.id, c.project_id, c.suite_id, c.seq, c.position, c.archived_at,
			c.created_at, c.updated_at,
			v.id, v.version, v.status, v.title, v.preconditions,
			v.priority, v.type_id, v.automated, v.created_at, v.updated_at,
			COALESCE(t.name, '')
		FROM test_cases c
		JOIN case_versions v ON v.id = (
			SELECT id FROM case_versions WHERE case_id = c.id ORDER BY version DESC LIMIT 1
		)
		LEFT JOIN case_types t ON t.id = v.type_id
		WHERE c.project_id = ?`)

	if !filter.IncludeArchived {
		sb.WriteString(" AND c.archived_at IS NULL")
	}
	if filter.SuiteID != 0 {
		sb.WriteString(" AND c.suite_id = ?")
		args = append(args, filter.SuiteID)
	}
	if filter.Status != "" {
		sb.WriteString(" AND v.status = ?")
		args = append(args, string(filter.Status))
	}
	if filter.Priority != "" {
		sb.WriteString(" AND v.priority = ?")
		args = append(args, string(filter.Priority))
	}
	if filter.TypeID != 0 {
		sb.WriteString(" AND v.type_id = ?")
		args = append(args, filter.TypeID)
	}
	if filter.Tag != "" {
		sb.WriteString(" AND EXISTS (SELECT 1 FROM case_tags ct WHERE ct.version_id = v.id AND ct.tag = ?)")
		args = append(args, filter.Tag)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		// Busca pelo título ou pelo número do caso (o usuário digita "123" ou
		// "APP-123").
		sb.WriteString(" AND (lower(v.title) LIKE '%' || lower(?) || '%' OR CAST(c.seq AS TEXT) = ?)")
		args = append(args, query, strings.TrimPrefix(query, "#"))
	}

	sb.WriteString(" ORDER BY c.suite_id, c.position, c.seq")

	rows, err := s.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	summaries := []domain.CaseSummary{}
	for rows.Next() {
		var (
			c          domain.TestCase
			v          domain.CaseVersion
			archivedAt sql.NullInt64
			typeID     sql.NullInt64
			automated  int64
			createdAt  int64
			updatedAt  int64
			vCreated   int64
			vUpdated   int64
			status     string
			priority   string
			typeName   string
		)

		if err := rows.Scan(
			&c.ID, &c.ProjectID, &c.SuiteID, &c.Seq, &c.Position, &archivedAt,
			&createdAt, &updatedAt,
			&v.ID, &v.Version, &status, &v.Title, &v.Preconditions,
			&priority, &typeID, &automated, &vCreated, &vUpdated,
			&typeName,
		); err != nil {
			return nil, err
		}

		c.Archived = archivedAt.Valid
		c.ArchivedAt = nullTime(archivedAt)
		c.CreatedAt = toTime(createdAt)
		c.UpdatedAt = toTime(updatedAt)

		v.CaseID = c.ID
		v.Status = domain.CaseStatus(status)
		v.Priority = domain.Priority(priority)
		v.Automated = intToBool(automated)
		v.CreatedAt = toTime(vCreated)
		v.UpdatedAt = toTime(vUpdated)
		v.TypeName = typeName
		if typeID.Valid {
			id := typeID.Int64
			v.TypeID = &id
		}

		summaries = append(summaries, domain.CaseSummary{Case: c, Version: v})
	}

	return summaries, rows.Err()
}

func testCaseFromRow(row sqlcgen.TestCase) domain.TestCase {
	return domain.TestCase{
		ID:         row.ID,
		ProjectID:  row.ProjectID,
		SuiteID:    row.SuiteID,
		Seq:        row.Seq,
		Position:   row.Position,
		Archived:   row.ArchivedAt.Valid,
		ArchivedAt: nullTime(row.ArchivedAt),
		CreatedAt:  toTime(row.CreatedAt),
		UpdatedAt:  toTime(row.UpdatedAt),
	}
}

func versionFromRow(row sqlcgen.CaseVersion) domain.CaseVersion {
	version := domain.CaseVersion{
		ID:            row.ID,
		CaseID:        row.CaseID,
		Version:       row.Version,
		Status:        domain.CaseStatus(row.Status),
		Title:         row.Title,
		Preconditions: row.Preconditions,
		Priority:      domain.Priority(row.Priority),
		Automated:     intToBool(row.Automated),
		CreatedAt:     toTime(row.CreatedAt),
		UpdatedAt:     toTime(row.UpdatedAt),
	}
	if row.TypeID.Valid {
		id := row.TypeID.Int64
		version.TypeID = &id
	}
	if row.CreatedBy.Valid {
		id := row.CreatedBy.Int64
		version.CreatedBy = &id
	}
	return version
}
