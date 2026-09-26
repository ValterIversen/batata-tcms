package store

import (
	"context"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// CaseCounts resume os casos do projeto por situação da versão mais recente.
type CaseCounts struct {
	Total     int
	Ready     int
	Draft     int
	Automated int
}

// CountCasesByStatus conta os casos ativos considerando a versão mais recente de
// cada um.
func (s *Store) CountCasesByStatus(ctx context.Context, projectID int64) (CaseCounts, error) {
	const query = `
		SELECT v.status, v.automated, COUNT(*)
		FROM test_cases c
		JOIN case_versions v ON v.id = (
			SELECT id FROM case_versions WHERE case_id = c.id ORDER BY version DESC LIMIT 1
		)
		WHERE c.project_id = ? AND c.archived_at IS NULL
		GROUP BY v.status, v.automated`

	rows, err := s.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return CaseCounts{}, translate(err)
	}
	defer rows.Close()

	var counts CaseCounts
	for rows.Next() {
		var status string
		var automated int64
		var total int
		if err := rows.Scan(&status, &automated, &total); err != nil {
			return CaseCounts{}, err
		}

		counts.Total += total
		switch domain.CaseStatus(status) {
		case domain.StatusReady:
			counts.Ready += total
		case domain.StatusDraft:
			counts.Draft += total
		}
		if automated != 0 {
			counts.Automated += total
		}
	}

	return counts, rows.Err()
}

// CountCoveredCases conta quantos casos do projeto já foram executados ao menos
// uma vez, o que dá a cobertura.
func (s *Store) CountCoveredCases(ctx context.Context, projectID int64) (int, error) {
	const query = `
		SELECT COUNT(DISTINCT r.case_id)
		FROM execution_results r
		JOIN test_cases c ON c.id = r.case_id
		WHERE c.project_id = ? AND c.archived_at IS NULL AND r.status != 'not_run'`

	var count int
	if err := s.db.QueryRowContext(ctx, query, projectID).Scan(&count); err != nil {
		return 0, translate(err)
	}
	return count, nil
}

// RunCounts resume as runs e execuções do projeto.
type RunCounts struct {
	Runs           int
	Executions     int
	OpenExecutions int
}

func (s *Store) CountRunsAndExecutions(ctx context.Context, projectID int64) (RunCounts, error) {
	const query = `
		SELECT
			(SELECT COUNT(*) FROM runs WHERE project_id = ? AND archived_at IS NULL),
			(SELECT COUNT(*) FROM executions e JOIN runs r ON r.id = e.run_id WHERE r.project_id = ?),
			(SELECT COUNT(*) FROM executions e JOIN runs r ON r.id = e.run_id WHERE r.project_id = ? AND e.status = 'open')`

	var counts RunCounts
	if err := s.db.QueryRowContext(ctx, query, projectID, projectID, projectID).
		Scan(&counts.Runs, &counts.Executions, &counts.OpenExecutions); err != nil {
		return RunCounts{}, translate(err)
	}
	return counts, nil
}

// ExecutionHistory devolve a evolução das execuções do projeto, da mais antiga
// para a mais recente, com a contagem por status de cada uma.
func (s *Store) ExecutionHistory(ctx context.Context, projectID int64, limit int) ([]domain.ExecutionPoint, error) {
	const query = `
		SELECT e.id, e.run_id, e.number, e.created_at, r.name
		FROM executions e
		JOIN runs r ON r.id = e.run_id
		WHERE r.project_id = ?
		ORDER BY e.created_at DESC, e.id DESC
		LIMIT ?`

	rows, err := s.db.QueryContext(ctx, query, projectID, limit)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	points := []domain.ExecutionPoint{}
	for rows.Next() {
		var point domain.ExecutionPoint
		var createdAt int64
		if err := rows.Scan(&point.ExecutionID, &point.RunID, &point.Number, &createdAt, &point.RunName); err != nil {
			return nil, err
		}
		point.Date = toTime(createdAt)
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// A consulta traz as mais recentes primeiro; o gráfico precisa do contrário.
	for i, j := 0, len(points)-1; i < j; i, j = i+1, j-1 {
		points[i], points[j] = points[j], points[i]
	}

	for i := range points {
		progress, err := s.ExecutionProgress(ctx, points[i].ExecutionID)
		if err != nil {
			return nil, err
		}
		points[i].Progress = progress
	}

	return points, nil
}

// CountBugsBySeverityAndStatus devolve os bugs do projeto agrupados, para o
// resumo do relatório.
func (s *Store) CountBugsBySeverityAndStatus(ctx context.Context, projectID int64) (domain.BugSummary, error) {
	const query = `
		SELECT severity, status, COUNT(*)
		FROM bugs
		WHERE project_id = ?
		GROUP BY severity, status`

	rows, err := s.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return domain.BugSummary{}, translate(err)
	}
	defer rows.Close()

	summary := domain.BugSummary{
		BySeverity: map[domain.Severity]int{},
		ByStatus:   map[domain.BugStatus]int{},
	}

	for rows.Next() {
		var severity, status string
		var total int
		if err := rows.Scan(&severity, &status, &total); err != nil {
			return domain.BugSummary{}, err
		}

		summary.Total += total
		summary.BySeverity[domain.Severity(severity)] += total
		summary.ByStatus[domain.BugStatus(status)] += total
		if domain.BugStatus(status).Pending() {
			summary.PendingCount += total
		}
	}

	return summary, rows.Err()
}

// BugsPerWeek conta os bugs registrados por semana, desde uma data.
func (s *Store) BugsPerWeek(ctx context.Context, projectID int64, since time.Time) (map[time.Time]int, error) {
	const query = `SELECT created_at FROM bugs WHERE project_id = ? AND created_at >= ?`

	rows, err := s.db.QueryContext(ctx, query, projectID, since.Unix())
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	counts := map[time.Time]int{}
	for rows.Next() {
		var createdAt int64
		if err := rows.Scan(&createdAt); err != nil {
			return nil, err
		}
		counts[domain.WeekStart(toTime(createdAt))]++
	}

	return counts, rows.Err()
}

// BugsByCaseInExecution agrupa os bugs de uma execução pelo caso de teste, para
// ligar cada falha aos seus bugs.
func (s *Store) BugsByCaseInExecution(ctx context.Context, executionID int64) (map[int64][]domain.Bug, error) {
	bugs, err := s.ListBugsByExecution(ctx, executionID)
	if err != nil {
		return nil, err
	}

	byCase := map[int64][]domain.Bug{}
	for _, bug := range bugs {
		if bug.CaseID != nil {
			byCase[*bug.CaseID] = append(byCase[*bug.CaseID], bug)
		}
	}

	return byCase, nil
}
