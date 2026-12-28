package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

func (s *Store) GetBug(ctx context.Context, id int64) (domain.Bug, error) {
	row, err := s.q.GetBug(ctx, id)
	if err != nil {
		return domain.Bug{}, translate(err)
	}

	bug := bugFromRow(row)

	// Nome de quem reportou e de quem está responsável, para exibir.
	if bug.ReporterID != nil {
		if user, err := s.GetUser(ctx, *bug.ReporterID); err == nil {
			bug.ReporterName = user.Name
		}
	}
	if bug.AssigneeID != nil {
		if user, err := s.GetUser(ctx, *bug.AssigneeID); err == nil {
			bug.AssigneeName = user.Name
		}
	}
	if bug.CaseID != nil {
		if testCase, err := s.GetTestCase(ctx, *bug.CaseID); err == nil {
			bug.CaseSeq = testCase.Seq
		}
	}

	if bug.Attachments, err = s.ListAttachments(ctx, "bug", id); err != nil {
		return domain.Bug{}, err
	}
	if bug.Tags, err = s.q.ListBugTags(ctx, id); err != nil {
		return domain.Bug{}, translate(err)
	}

	return bug, nil
}

// NewBug são os campos informados ao abrir ou editar um bug.
type NewBug struct {
	Title        string
	Description  string
	Steps        string
	Actual       string
	Expected     string
	Severity     domain.Severity
	Status       domain.BugStatus
	Environment  string
	ExternalLink string
	FoundVersion string
	FixedVersion string
	Tags         []string
	CaseID       *int64
	ExecutionID  *int64
	ReporterID   *int64
	AssigneeID   *int64
}

// BugChange é quem mudou a situação do bug e por quê, para o histórico.
type BugChange struct {
	UserID *int64
	Note   string
	Via    string
}

func (s *Store) CreateBug(ctx context.Context, projectID int64, in NewBug, change BugChange, now time.Time) (domain.Bug, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Bug{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	seq, err := q.NextBugSeq(ctx, projectID)
	if err != nil {
		return domain.Bug{}, translate(err)
	}

	row, err := q.CreateBug(ctx, sqlcgen.CreateBugParams{
		ProjectID:    projectID,
		Seq:          seq,
		Title:        in.Title,
		Description:  in.Description,
		Steps:        in.Steps,
		Actual:       in.Actual,
		Expected:     in.Expected,
		Severity:     string(in.Severity),
		Status:       string(in.Status),
		Environment:  in.Environment,
		ExternalLink: in.ExternalLink,
		CaseID:       nullInt(in.CaseID),
		ExecutionID:  nullInt(in.ExecutionID),
		ReporterID:   nullInt(in.ReporterID),
		AssigneeID:   nullInt(in.AssigneeID),
		FoundVersion: in.FoundVersion,
		FixedVersion: in.FixedVersion,
		CreatedAt:    now.Unix(),
		UpdatedAt:    now.Unix(),
	})
	if err != nil {
		return domain.Bug{}, translate(err)
	}

	if err := replaceBugTags(ctx, q, row.ID, in.Tags); err != nil {
		return domain.Bug{}, err
	}
	if err := addBugEvent(ctx, q, row.ID, "", in.Status, change, now); err != nil {
		return domain.Bug{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.Bug{}, err
	}

	bug := bugFromRow(row)
	bug.Tags = in.Tags
	return bug, nil
}

// UpdateBug grava o bug e, se a situação mudou, registra no histórico.
func (s *Store) UpdateBug(ctx context.Context, id int64, in NewBug, change BugChange, now time.Time) (domain.Bug, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Bug{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	previous, err := q.GetBug(ctx, id)
	if err != nil {
		return domain.Bug{}, translate(err)
	}

	row, err := q.UpdateBug(ctx, sqlcgen.UpdateBugParams{
		ID:           id,
		Title:        in.Title,
		Description:  in.Description,
		Steps:        in.Steps,
		Actual:       in.Actual,
		Expected:     in.Expected,
		Severity:     string(in.Severity),
		Status:       string(in.Status),
		Environment:  in.Environment,
		ExternalLink: in.ExternalLink,
		AssigneeID:   nullInt(in.AssigneeID),
		FoundVersion: in.FoundVersion,
		FixedVersion: in.FixedVersion,
		UpdatedAt:    now.Unix(),
	})
	if err != nil {
		return domain.Bug{}, translate(err)
	}

	if err := replaceBugTags(ctx, q, id, in.Tags); err != nil {
		return domain.Bug{}, err
	}
	if from := domain.BugStatus(previous.Status); from != in.Status {
		if err := addBugEvent(ctx, q, id, from, in.Status, change, now); err != nil {
			return domain.Bug{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return domain.Bug{}, err
	}

	bug := bugFromRow(row)
	bug.Tags = in.Tags
	return bug, nil
}

func replaceBugTags(ctx context.Context, q *sqlcgen.Queries, bugID int64, tags []string) error {
	if err := q.DeleteBugTags(ctx, bugID); err != nil {
		return translate(err)
	}
	for _, tag := range tags {
		if err := q.CreateBugTag(ctx, sqlcgen.CreateBugTagParams{BugID: bugID, Tag: tag}); err != nil {
			return translate(err)
		}
	}
	return nil
}

func addBugEvent(ctx context.Context, q *sqlcgen.Queries, bugID int64, from, to domain.BugStatus, change BugChange, now time.Time) error {
	return translate(q.CreateBugEvent(ctx, sqlcgen.CreateBugEventParams{
		BugID:      bugID,
		UserID:     nullInt(change.UserID),
		FromStatus: string(from),
		ToStatus:   string(to),
		Note:       change.Note,
		Via:        change.Via,
		CreatedAt:  now.Unix(),
	}))
}

// ListBugEvents devolve o histórico do bug, do mais recente para o mais antigo.
func (s *Store) ListBugEvents(ctx context.Context, bugID int64) ([]domain.BugEvent, error) {
	rows, err := s.q.ListBugEvents(ctx, bugID)
	if err != nil {
		return nil, translate(err)
	}
	events := make([]domain.BugEvent, 0, len(rows))
	for _, row := range rows {
		events = append(events, domain.BugEvent{
			From:      domain.BugStatus(row.FromStatus),
			To:        domain.BugStatus(row.ToStatus),
			UserName:  row.UserName,
			Note:      row.Note,
			Via:       row.Via,
			CreatedAt: toTime(row.CreatedAt),
		})
	}
	return events, nil
}

// ListVersions reúne as versões já usadas no projeto, em runs, em bugs e nas
// mudanças registradas na documentação, da mais nova para a mais antiga. Vale a
// primeira vez que cada uma apareceu, que segue a ordem das entregas mesmo quando
// alguém volta a testar uma versão antiga. Serve de sugestão nos formulários e de
// filtro.
func (s *Store) ListVersions(ctx context.Context, projectID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT version FROM (
			SELECT build AS version, created_at AS used_at FROM runs WHERE project_id = ?1
			UNION ALL
			SELECT e.build, e.created_at FROM executions e JOIN runs r ON r.id = e.run_id WHERE r.project_id = ?1
			UNION ALL
			SELECT found_version, created_at FROM bugs WHERE project_id = ?1
			UNION ALL
			SELECT fixed_version, updated_at FROM bugs WHERE project_id = ?1
			UNION ALL
			SELECT v.system_version, v.created_at FROM doc_versions v JOIN doc_pages d ON d.id = v.page_id
			WHERE d.project_id = ?1 AND v.number IS NOT NULL
		)
		WHERE version <> ''
		GROUP BY version
		ORDER BY MIN(used_at) DESC, version DESC`, projectID)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	versions := []string{}
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

// CountBugsByStatus conta os bugs do projeto em uma situação.
func (s *Store) CountBugsByStatus(ctx context.Context, projectID int64, status domain.BugStatus) (int, error) {
	var total int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM bugs WHERE project_id = ? AND status = ?",
		projectID, string(status)).Scan(&total)
	return total, translate(err)
}

func (s *Store) DeleteBug(ctx context.Context, id int64) error {
	return translate(s.q.DeleteBug(ctx, id))
}

// ListBugsByExecution devolve os bugs de uma execução, dos mais graves para os
// menos graves — a ordem que o bug report usa.
func (s *Store) ListBugsByExecution(ctx context.Context, executionID int64) ([]domain.Bug, error) {
	rows, err := s.q.ListBugsByExecution(ctx, sql.NullInt64{Int64: executionID, Valid: true})
	if err != nil {
		return nil, translate(err)
	}

	bugs := make([]domain.Bug, 0, len(rows))
	for _, row := range rows {
		bug := bugFromRow(sqlcgen.Bug{
			ID:           row.ID,
			ProjectID:    row.ProjectID,
			Seq:          row.Seq,
			Title:        row.Title,
			Description:  row.Description,
			Steps:        row.Steps,
			Actual:       row.Actual,
			Expected:     row.Expected,
			Severity:     row.Severity,
			Status:       row.Status,
			Environment:  row.Environment,
			ExternalLink: row.ExternalLink,
			CaseID:       row.CaseID,
			ExecutionID:  row.ExecutionID,
			ReporterID:   row.ReporterID,
			AssigneeID:   row.AssigneeID,
			FoundVersion: row.FoundVersion,
			FixedVersion: row.FixedVersion,
			CreatedAt:    row.CreatedAt,
			UpdatedAt:    row.UpdatedAt,
		})
		bug.ReporterName = row.ReporterName
		bug.AssigneeName = row.AssigneeName
		bug.CaseSeq = row.CaseSeq

		if bug.Attachments, err = s.ListAttachments(ctx, "bug", bug.ID); err != nil {
			return nil, err
		}
		if bug.Tags, err = s.q.ListBugTags(ctx, bug.ID); err != nil {
			return nil, translate(err)
		}

		bugs = append(bugs, bug)
	}

	return bugs, nil
}

// ListBugs aplica os filtros da tela de bugs. A consulta é escrita à mão porque
// os filtros são dinâmicos.
func (s *Store) ListBugs(ctx context.Context, projectID int64, filter domain.BugFilter) ([]domain.Bug, error) {
	var sb strings.Builder
	args := []any{projectID}

	sb.WriteString(`
		SELECT
			b.id, b.project_id, b.seq, b.title, b.description, b.steps,
			b.actual, b.expected, b.severity, b.status, b.environment,
			b.external_link, b.case_id, b.execution_id, b.reporter_id,
			b.assignee_id, b.found_version, b.fixed_version, b.created_at, b.updated_at,
			COALESCE(r.name, ''), COALESCE(a.name, ''), COALESCE(c.seq, 0),
			COALESCE((SELECT group_concat(tag, char(31)) FROM (
				SELECT tag FROM bug_tags WHERE bug_id = b.id ORDER BY tag
			)), '')
		FROM bugs b
		LEFT JOIN users r ON r.id = b.reporter_id
		LEFT JOIN users a ON a.id = b.assignee_id
		LEFT JOIN test_cases c ON c.id = b.case_id`)
	args = bugWhereSQL(&sb, args, filter)

	sb.WriteString(` ORDER BY
		CASE b.status WHEN 'open' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END,
		CASE b.severity
			WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3
		END,
		b.seq DESC`)
	if filter.Limit > 0 {
		sb.WriteString(" LIMIT ? OFFSET ?")
		args = append(args, filter.Limit, filter.Offset)
	}

	rows, err := s.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	bugs := []domain.Bug{}
	for rows.Next() {
		var (
			bug         domain.Bug
			severity    string
			status      string
			caseID      sql.NullInt64
			executionID sql.NullInt64
			reporterID  sql.NullInt64
			assigneeID  sql.NullInt64
			createdAt   int64
			updatedAt   int64
			tags        string
		)

		if err := rows.Scan(
			&bug.ID, &bug.ProjectID, &bug.Seq, &bug.Title, &bug.Description, &bug.Steps,
			&bug.Actual, &bug.Expected, &severity, &status, &bug.Environment,
			&bug.ExternalLink, &caseID, &executionID, &reporterID,
			&assigneeID, &bug.FoundVersion, &bug.FixedVersion, &createdAt, &updatedAt,
			&bug.ReporterName, &bug.AssigneeName, &bug.CaseSeq, &tags,
		); err != nil {
			return nil, err
		}

		bug.Severity = domain.Severity(severity)
		bug.Status = domain.BugStatus(status)
		bug.CreatedAt = toTime(createdAt)
		bug.UpdatedAt = toTime(updatedAt)
		if tags != "" {
			bug.Tags = strings.Split(tags, "\x1f")
		}
		if caseID.Valid {
			id := caseID.Int64
			bug.CaseID = &id
		}
		if executionID.Valid {
			id := executionID.Int64
			bug.ExecutionID = &id
		}
		if reporterID.Valid {
			id := reporterID.Int64
			bug.ReporterID = &id
		}
		if assigneeID.Valid {
			id := assigneeID.Int64
			bug.AssigneeID = &id
		}

		bugs = append(bugs, bug)
	}

	return bugs, rows.Err()
}

// CountBugs conta os bugs do filtro, ignorando a paginação.
func (s *Store) CountBugs(ctx context.Context, projectID int64, filter domain.BugFilter) (int, error) {
	var sb strings.Builder
	sb.WriteString("SELECT COUNT(*) FROM bugs b")
	args := bugWhereSQL(&sb, []any{projectID}, filter)
	var total int
	err := s.db.QueryRowContext(ctx, sb.String(), args...).Scan(&total)
	return total, translate(err)
}

// bugWhereSQL escreve o WHERE dos filtros da tela de bugs. O primeiro
// argumento já é o projeto.
func bugWhereSQL(sb *strings.Builder, args []any, filter domain.BugFilter) []any {
	sb.WriteString(" WHERE b.project_id = ?")
	if filter.Status != "" {
		sb.WriteString(" AND b.status = ?")
		args = append(args, string(filter.Status))
	}
	if filter.Severity != "" {
		sb.WriteString(" AND b.severity = ?")
		args = append(args, string(filter.Severity))
	}
	if filter.AssigneeID != 0 {
		sb.WriteString(" AND b.assignee_id = ?")
		args = append(args, filter.AssigneeID)
	}
	if filter.ExecutionID != 0 {
		sb.WriteString(" AND b.execution_id = ?")
		args = append(args, filter.ExecutionID)
	}
	if filter.CaseID != 0 {
		sb.WriteString(" AND b.case_id = ?")
		args = append(args, filter.CaseID)
	}
	if filter.Tag != "" {
		sb.WriteString(" AND EXISTS (SELECT 1 FROM bug_tags bt WHERE bt.bug_id = b.id AND bt.tag = ?)")
		args = append(args, filter.Tag)
	}
	if filter.Version != "" {
		// A versão vale tanto para onde o bug apareceu quanto para a correção.
		sb.WriteString(" AND (b.found_version = ? OR b.fixed_version = ?)")
		args = append(args, filter.Version, filter.Version)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		// Busca pelo título, pela descrição ou pelo número do bug.
		sb.WriteString(` AND (
			lower(b.title) LIKE '%' || lower(?) || '%'
			OR lower(b.description) LIKE '%' || lower(?) || '%'
			OR CAST(b.seq AS TEXT) = ?
			OR upper(?) = (SELECT key FROM projects WHERE id = b.project_id) || '-B' || b.seq
		)`)
		args = append(args, query, query, strings.TrimPrefix(query, "#"), query)
	}
	return args
}

func bugFromRow(row sqlcgen.Bug) domain.Bug {
	bug := domain.Bug{
		ID:           row.ID,
		ProjectID:    row.ProjectID,
		Seq:          row.Seq,
		Title:        row.Title,
		Description:  row.Description,
		Steps:        row.Steps,
		Actual:       row.Actual,
		Expected:     row.Expected,
		Severity:     domain.Severity(row.Severity),
		Status:       domain.BugStatus(row.Status),
		Environment:  row.Environment,
		ExternalLink: row.ExternalLink,
		FoundVersion: row.FoundVersion,
		FixedVersion: row.FixedVersion,
		CreatedAt:    toTime(row.CreatedAt),
		UpdatedAt:    toTime(row.UpdatedAt),
	}
	if row.CaseID.Valid {
		id := row.CaseID.Int64
		bug.CaseID = &id
	}
	if row.ExecutionID.Valid {
		id := row.ExecutionID.Int64
		bug.ExecutionID = &id
	}
	if row.ReporterID.Valid {
		id := row.ReporterID.Int64
		bug.ReporterID = &id
	}
	if row.AssigneeID.Valid {
		id := row.AssigneeID.Int64
		bug.AssigneeID = &id
	}
	return bug
}
