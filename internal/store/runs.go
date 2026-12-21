package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// --- Runs ---

func (s *Store) GetRun(ctx context.Context, id int64) (domain.Run, error) {
	row, err := s.q.GetRun(ctx, id)
	if err != nil {
		return domain.Run{}, translate(err)
	}

	run := runFromRow(row)
	count, err := s.q.CountRunCases(ctx, id)
	if err != nil {
		return domain.Run{}, translate(err)
	}
	run.CaseCount = int(count)

	assignees, err := s.q.ListRunAssignees(ctx, id)
	if err != nil {
		return domain.Run{}, translate(err)
	}
	for _, assignee := range assignees {
		run.Assignees = append(run.Assignees, domain.Assignee{ID: assignee.ID, Name: assignee.Name})
	}

	return run, nil
}

// SetRunAssignees troca a lista de responsáveis da run.
func (s *Store) SetRunAssignees(ctx context.Context, runID int64, userIDs []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteRunAssignees(ctx, runID); err != nil {
			return err
		}
		for _, userID := range userIDs {
			if err := q.AddRunAssignee(ctx, sqlcgen.AddRunAssigneeParams{RunID: runID, UserID: userID}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListRuns(ctx context.Context, projectID int64, includeArchived bool) ([]domain.Run, error) {
	rows, err := s.q.ListRuns(ctx, sqlcgen.ListRunsParams{
		ProjectID:       projectID,
		IncludeArchived: boolToInt(includeArchived),
	})
	if err != nil {
		return nil, translate(err)
	}

	runs := make([]domain.Run, 0, len(rows))
	for _, row := range rows {
		run := runFromRow(row)
		count, err := s.q.CountRunCases(ctx, row.ID)
		if err != nil {
			return nil, translate(err)
		}
		run.CaseCount = int(count)
		runs = append(runs, run)
	}

	return runs, nil
}

// NewRun são os campos informados ao criar ou editar a run.
type NewRun struct {
	Name        string
	Description string
	Environment string
	Build       string
	CreatedBy   *int64
}

func (s *Store) CreateRun(ctx context.Context, projectID int64, in NewRun, now time.Time) (domain.Run, error) {
	row, err := s.q.CreateRun(ctx, sqlcgen.CreateRunParams{
		ProjectID:   projectID,
		Name:        in.Name,
		Description: in.Description,
		Environment: in.Environment,
		Build:       in.Build,
		CreatedBy:   nullInt(in.CreatedBy),
		CreatedAt:   now.Unix(),
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.Run{}, translate(err)
	}
	return runFromRow(row), nil
}

func (s *Store) UpdateRun(ctx context.Context, id int64, in NewRun, now time.Time) (domain.Run, error) {
	row, err := s.q.UpdateRun(ctx, sqlcgen.UpdateRunParams{
		ID:          id,
		Name:        in.Name,
		Description: in.Description,
		Environment: in.Environment,
		Build:       in.Build,
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.Run{}, translate(err)
	}
	return runFromRow(row), nil
}

func (s *Store) SetRunArchived(ctx context.Context, id int64, archivedAt *time.Time, now time.Time) error {
	var value sql.NullInt64
	if archivedAt != nil {
		value = sql.NullInt64{Int64: archivedAt.Unix(), Valid: true}
	}
	return translate(s.q.SetRunArchived(ctx, sqlcgen.SetRunArchivedParams{
		ID:         id,
		ArchivedAt: value,
		UpdatedAt:  now.Unix(),
	}))
}

func (s *Store) DeleteRun(ctx context.Context, id int64) error {
	return translate(s.q.DeleteRun(ctx, id))
}

func (s *Store) AddRunCase(ctx context.Context, runID, caseID, versionID int64) error {
	position, err := s.q.NextRunCasePosition(ctx, runID)
	if err != nil {
		return translate(err)
	}
	return translate(s.q.AddRunCase(ctx, sqlcgen.AddRunCaseParams{
		RunID:     runID,
		CaseID:    caseID,
		VersionID: versionID,
		Position:  position,
	}))
}

// PinnedCase é um caso com a versão que vai valer na run.
type PinnedCase struct {
	CaseID    int64
	VersionID int64
}

// AddRunCases inclui vários casos de uma vez e devolve quantos são novos na run.
func (s *Store) AddRunCases(ctx context.Context, runID int64, cases []PinnedCase) (int, error) {
	added := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		before, err := q.CountRunCases(ctx, runID)
		if err != nil {
			return err
		}
		position, err := q.NextRunCasePosition(ctx, runID)
		if err != nil {
			return err
		}
		for i, pinned := range cases {
			if err := q.AddRunCase(ctx, sqlcgen.AddRunCaseParams{
				RunID:     runID,
				CaseID:    pinned.CaseID,
				VersionID: pinned.VersionID,
				Position:  position + int64(i),
			}); err != nil {
				return err
			}
		}
		after, err := q.CountRunCases(ctx, runID)
		added = int(after - before)
		return err
	})
	return added, err
}

func (s *Store) RemoveRunCase(ctx context.Context, runID, caseID int64) error {
	return translate(s.q.RemoveRunCase(ctx, sqlcgen.RemoveRunCaseParams{
		RunID:  runID,
		CaseID: caseID,
	}))
}

func (s *Store) ListRunCases(ctx context.Context, runID int64) ([]domain.RunCase, error) {
	rows, err := s.q.ListRunCases(ctx, runID)
	if err != nil {
		return nil, translate(err)
	}

	cases := make([]domain.RunCase, 0, len(rows))
	for _, row := range rows {
		cases = append(cases, domain.RunCase{
			CaseID:    row.CaseID,
			VersionID: row.VersionID,
			Position:  row.Position,
			Seq:       row.Seq,
			SuiteID:   row.SuiteID,
			Version:   row.Version,
			Title:     row.Title,
			Priority:  domain.Priority(row.Priority),
			Automated: intToBool(row.Automated),
			TypeName:  row.TypeName,
		})
	}

	return cases, nil
}

// --- Execuções ---

// CreateExecution abre uma execução numerada e já cria as linhas de resultado
// de todos os casos da run, tudo em uma transação.
func (s *Store) CreateExecution(ctx context.Context, runID int64, build string, createdBy *int64, now time.Time) (domain.Execution, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Execution{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	number, err := q.NextExecutionNumber(ctx, runID)
	if err != nil {
		return domain.Execution{}, translate(err)
	}

	row, err := q.CreateExecution(ctx, sqlcgen.CreateExecutionParams{
		RunID:     runID,
		Number:    number,
		Build:     build,
		CreatedBy: nullInt(createdBy),
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.Execution{}, translate(err)
	}

	runCases, err := q.ListRunCases(ctx, runID)
	if err != nil {
		return domain.Execution{}, translate(err)
	}

	// Com responsáveis na run, os casos são divididos em rodízio entre eles.
	assignees, err := q.ListRunAssignees(ctx, runID)
	if err != nil {
		return domain.Execution{}, translate(err)
	}

	for i, runCase := range runCases {
		var assignee *int64
		if len(assignees) > 0 {
			assignee = &assignees[i%len(assignees)].ID
		}
		if err := q.CreateExecutionResult(ctx, sqlcgen.CreateExecutionResultParams{
			ExecutionID: row.ID,
			CaseID:      runCase.CaseID,
			VersionID:   runCase.VersionID,
			Position:    runCase.Position,
			AssigneeID:  nullInt(assignee),
			CreatedAt:   now.Unix(),
			UpdatedAt:   now.Unix(),
		}); err != nil {
			return domain.Execution{}, translate(err)
		}
	}

	if err := tx.Commit(); err != nil {
		return domain.Execution{}, err
	}

	execution := executionFromRow(row)
	execution.Progress = domain.NewProgress(map[domain.ResultStatus]int{
		domain.ResultNotRun: len(runCases),
	})
	return execution, nil
}

func (s *Store) GetExecution(ctx context.Context, id int64) (domain.Execution, error) {
	row, err := s.q.GetExecution(ctx, id)
	if err != nil {
		return domain.Execution{}, translate(err)
	}

	execution := executionFromRow(row)
	if execution.Progress, err = s.ExecutionProgress(ctx, id); err != nil {
		return domain.Execution{}, err
	}

	return execution, nil
}

func (s *Store) ListExecutions(ctx context.Context, runID int64) ([]domain.Execution, error) {
	rows, err := s.q.ListExecutions(ctx, runID)
	if err != nil {
		return nil, translate(err)
	}

	executions := make([]domain.Execution, 0, len(rows))
	for _, row := range rows {
		execution := executionFromRow(row)
		if execution.Progress, err = s.ExecutionProgress(ctx, row.ID); err != nil {
			return nil, err
		}
		executions = append(executions, execution)
	}

	return executions, nil
}

// ExecutionProgress resume os resultados por status.
func (s *Store) ExecutionProgress(ctx context.Context, executionID int64) (domain.Progress, error) {
	rows, err := s.q.CountResultsByStatus(ctx, executionID)
	if err != nil {
		return domain.Progress{}, translate(err)
	}

	counts := map[domain.ResultStatus]int{}
	for _, row := range rows {
		counts[domain.ResultStatus(row.Status)] = int(row.Total)
	}

	return domain.NewProgress(counts), nil
}

func (s *Store) CloseExecution(ctx context.Context, id int64, now time.Time) error {
	return translate(s.q.CloseExecution(ctx, sqlcgen.CloseExecutionParams{
		ID:        id,
		ClosedAt:  sql.NullInt64{Int64: now.Unix(), Valid: true},
		UpdatedAt: now.Unix(),
	}))
}

// --- Resultados ---

func (s *Store) GetResult(ctx context.Context, id int64) (domain.Result, error) {
	row, err := s.q.GetExecutionResult(ctx, id)
	if err != nil {
		return domain.Result{}, translate(err)
	}
	return s.hydrateResult(ctx, resultFromRow(row))
}

func (s *Store) GetResultByCase(ctx context.Context, executionID, caseID int64) (domain.Result, error) {
	row, err := s.q.GetExecutionResultByCase(ctx, sqlcgen.GetExecutionResultByCaseParams{
		ExecutionID: executionID,
		CaseID:      caseID,
	})
	if err != nil {
		return domain.Result{}, translate(err)
	}
	return s.hydrateResult(ctx, resultFromRow(row))
}

// ListResults devolve os resultados da execução, sem passos nem anexos: a
// listagem lateral não precisa deles.
func (s *Store) ListResults(ctx context.Context, executionID int64) ([]domain.Result, error) {
	rows, err := s.q.ListExecutionResults(ctx, executionID)
	if err != nil {
		return nil, translate(err)
	}

	results := make([]domain.Result, 0, len(rows))
	for _, row := range rows {
		result := domain.Result{
			ID:             row.ID,
			ExecutionID:    row.ExecutionID,
			CaseID:         row.CaseID,
			VersionID:      row.VersionID,
			Position:       row.Position,
			Status:         domain.ResultStatus(row.Status),
			Comment:        row.Comment,
			AssigneeName:   row.AssigneeName,
			ExecutedByName: row.ExecutedByName,
			ExecutedAt:     nullTime(row.ExecutedAt),
			Via:            row.Via,
			UpdatedAt:      toTime(row.UpdatedAt),
			Seq:            row.Seq,
			Version:        row.Version,
			Title:          row.Title,
			Priority:       domain.Priority(row.Priority),
			Automated:      intToBool(row.Automated),
		}
		if row.AssigneeID.Valid {
			id := row.AssigneeID.Int64
			result.AssigneeID = &id
		}
		if row.ExecutedBy.Valid {
			id := row.ExecutedBy.Int64
			result.ExecutedBy = &id
		}
		results = append(results, result)
	}

	return results, nil
}

// RecordResult grava o status, o comentário e os resultados por passo.
func (s *Store) RecordResult(ctx context.Context, resultID int64, status domain.ResultStatus, comment string, steps []domain.StepResult, executedBy *int64, via string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	var executedAt sql.NullInt64
	if status.Executed() {
		executedAt = sql.NullInt64{Int64: now.Unix(), Valid: true}
	}

	if err := q.UpdateExecutionResult(ctx, sqlcgen.UpdateExecutionResultParams{
		ID:         resultID,
		Status:     string(status),
		Comment:    comment,
		ExecutedBy: nullInt(executedBy),
		ExecutedAt: executedAt,
		Via:        via,
		UpdatedAt:  now.Unix(),
	}); err != nil {
		return translate(err)
	}

	if err := q.DeleteStepResults(ctx, resultID); err != nil {
		return translate(err)
	}
	for _, step := range steps {
		if err := q.CreateStepResult(ctx, sqlcgen.CreateStepResultParams{
			ResultID: resultID,
			Position: int64(step.Position),
			Status:   string(step.Status),
		}); err != nil {
			return translate(err)
		}
	}

	return tx.Commit()
}

func (s *Store) AssignResult(ctx context.Context, resultID int64, assigneeID *int64, now time.Time) error {
	return translate(s.q.AssignExecutionResult(ctx, sqlcgen.AssignExecutionResultParams{
		ID:         resultID,
		AssigneeID: nullInt(assigneeID),
		UpdatedAt:  now.Unix(),
	}))
}

func (s *Store) hydrateResult(ctx context.Context, result domain.Result) (domain.Result, error) {
	// O caso e a versão executada não vêm na linha do resultado, mas a tela de
	// execução precisa deles para mostrar título, número e prioridade.
	if testCase, err := s.GetTestCase(ctx, result.CaseID); err == nil {
		result.Seq = testCase.Seq
	}

	version, err := s.GetCaseVersion(ctx, result.VersionID)
	if err == nil {
		result.Version = version.Version
		result.Title = version.Title
		result.Priority = version.Priority
		result.Automated = version.Automated
	} else if !errors.Is(err, domain.ErrNotFound) {
		return result, err
	}

	if result.ExecutedBy != nil {
		if user, err := s.GetUser(ctx, *result.ExecutedBy); err == nil {
			result.ExecutedByName = user.Name
		}
	}
	if result.AssigneeID != nil {
		if user, err := s.GetUser(ctx, *result.AssigneeID); err == nil {
			result.AssigneeName = user.Name
		}
	}

	steps, err := s.q.ListStepResults(ctx, result.ID)
	if err != nil {
		return result, translate(err)
	}
	result.Steps = make([]domain.StepResult, 0, len(steps))
	for _, step := range steps {
		result.Steps = append(result.Steps, domain.StepResult{
			Position: int(step.Position),
			Status:   domain.ResultStatus(step.Status),
		})
	}

	if result.Attachments, err = s.ListAttachments(ctx, "result", result.ID); err != nil {
		return result, err
	}

	return result, nil
}

// --- Anexos ---

func (s *Store) CreateAttachment(ctx context.Context, attachment domain.Attachment, now time.Time) (domain.Attachment, error) {
	row, err := s.q.CreateAttachment(ctx, sqlcgen.CreateAttachmentParams{
		OwnerType:  attachment.OwnerType,
		OwnerID:    attachment.OwnerID,
		Filename:   attachment.Filename,
		Mime:       attachment.Mime,
		Size:       attachment.Size,
		StorageKey: attachment.StorageKey,
		UploadedBy: nullInt(attachment.UploadedBy),
		CreatedAt:  now.Unix(),
	})
	if err != nil {
		return domain.Attachment{}, translate(err)
	}
	return attachmentFromRow(row), nil
}

func (s *Store) GetAttachment(ctx context.Context, id int64) (domain.Attachment, error) {
	row, err := s.q.GetAttachment(ctx, id)
	if err != nil {
		return domain.Attachment{}, translate(err)
	}
	return attachmentFromRow(row), nil
}

func (s *Store) ListAttachments(ctx context.Context, ownerType string, ownerID int64) ([]domain.Attachment, error) {
	rows, err := s.q.ListAttachments(ctx, sqlcgen.ListAttachmentsParams{
		OwnerType: ownerType,
		OwnerID:   ownerID,
	})
	if err != nil {
		return nil, translate(err)
	}

	attachments := make([]domain.Attachment, 0, len(rows))
	for _, row := range rows {
		attachments = append(attachments, attachmentFromRow(row))
	}
	return attachments, nil
}

func (s *Store) DeleteAttachment(ctx context.Context, id int64) error {
	return translate(s.q.DeleteAttachment(ctx, id))
}

func runFromRow(row sqlcgen.Run) domain.Run {
	run := domain.Run{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		Name:        row.Name,
		Description: row.Description,
		Environment: row.Environment,
		Build:       row.Build,
		Archived:    row.ArchivedAt.Valid,
		ArchivedAt:  nullTime(row.ArchivedAt),
		CreatedAt:   toTime(row.CreatedAt),
		UpdatedAt:   toTime(row.UpdatedAt),
	}
	if row.CreatedBy.Valid {
		id := row.CreatedBy.Int64
		run.CreatedBy = &id
	}
	return run
}

func executionFromRow(row sqlcgen.Execution) domain.Execution {
	execution := domain.Execution{
		ID:        row.ID,
		RunID:     row.RunID,
		Number:    row.Number,
		Status:    domain.ExecutionStatus(row.Status),
		Build:     row.Build,
		ClosedAt:  nullTime(row.ClosedAt),
		CreatedAt: toTime(row.CreatedAt),
		UpdatedAt: toTime(row.UpdatedAt),
	}
	if row.CreatedBy.Valid {
		id := row.CreatedBy.Int64
		execution.CreatedBy = &id
	}
	return execution
}

func resultFromRow(row sqlcgen.ExecutionResult) domain.Result {
	result := domain.Result{
		ID:          row.ID,
		ExecutionID: row.ExecutionID,
		CaseID:      row.CaseID,
		VersionID:   row.VersionID,
		Position:    row.Position,
		Status:      domain.ResultStatus(row.Status),
		Comment:     row.Comment,
		ExecutedAt:  nullTime(row.ExecutedAt),
		Via:         row.Via,
		UpdatedAt:   toTime(row.UpdatedAt),
	}
	if row.AssigneeID.Valid {
		id := row.AssigneeID.Int64
		result.AssigneeID = &id
	}
	if row.ExecutedBy.Valid {
		id := row.ExecutedBy.Int64
		result.ExecutedBy = &id
	}
	return result
}

func attachmentFromRow(row sqlcgen.Attachment) domain.Attachment {
	attachment := domain.Attachment{
		ID:         row.ID,
		OwnerType:  row.OwnerType,
		OwnerID:    row.OwnerID,
		Filename:   row.Filename,
		Mime:       row.Mime,
		Size:       row.Size,
		StorageKey: row.StorageKey,
		CreatedAt:  toTime(row.CreatedAt),
	}
	if row.UploadedBy.Valid {
		id := row.UploadedBy.Int64
		attachment.UploadedBy = &id
	}
	return attachment
}

// AttachmentScope escolhe de onde vêm os anexos em AttachmentsIn.
type AttachmentScope string

const (
	// RunAttachments são os anexos dos resultados de uma run.
	RunAttachments AttachmentScope = `
		owner_type = 'result' AND owner_id IN (
			SELECT er.id FROM execution_results er
			JOIN executions e ON e.id = er.execution_id
			WHERE e.run_id = ?1
		)`
	// ProjectAttachments são todos os anexos de um projeto.
	ProjectAttachments AttachmentScope = `
		(owner_type = 'result' AND owner_id IN (
			SELECT er.id FROM execution_results er
			JOIN executions e ON e.id = er.execution_id
			JOIN runs r ON r.id = e.run_id
			WHERE r.project_id = ?1
		)) OR (owner_type = 'bug' AND owner_id IN (
			SELECT id FROM bugs WHERE project_id = ?1
		)) OR (owner_type = 'doc' AND owner_id = ?1)`
)

// AttachmentsIn lista o id e o arquivo dos anexos de uma run ou de um projeto.
func (s *Store) AttachmentsIn(ctx context.Context, scope AttachmentScope, id int64) ([]domain.Attachment, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, storage_key FROM attachments WHERE "+string(scope), id)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	attachments := []domain.Attachment{}
	for rows.Next() {
		var attachment domain.Attachment
		if err := rows.Scan(&attachment.ID, &attachment.StorageKey); err != nil {
			return nil, err
		}
		attachments = append(attachments, attachment)
	}
	return attachments, rows.Err()
}

// AddMissingResults inclui casos em uma execução já aberta, pulando os que ela já
// tem.
func (s *Store) AddMissingResults(ctx context.Context, executionID int64, cases []PinnedCase, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, pinned := range cases {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO execution_results (execution_id, case_id, version_id, position, status, created_at, updated_at)
				SELECT ?1, ?2, ?3, COALESCE(MAX(position), -1) + 1, 'not_run', ?4, ?4
				FROM execution_results WHERE execution_id = ?1
				ON CONFLICT (execution_id, case_id) DO NOTHING`,
				executionID, pinned.CaseID, pinned.VersionID, now.Unix()); err != nil {
				return err
			}
		}
		return nil
	})
}
