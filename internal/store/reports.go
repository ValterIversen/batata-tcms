package store

import (
	"bytes"
	"context"
	"database/sql"
	"iter"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// latestVersion seleciona a versão mais recente de um caso. As tags que valem
// no relatório são as de hoje: mudar um caso de módulo leva o histórico junto.
const latestVersion = `(SELECT id FROM case_versions WHERE case_id = c.id ORDER BY version DESC LIMIT 1)`

// sinceUnix traduz a data zero, que é "desde sempre", para o banco.
func sinceUnix(since time.Time) int64 {
	if since.IsZero() {
		return 0
	}
	return since.Unix()
}

// ReportCases devolve os casos do projeto com os resultados que cada um teve
// nas execuções do recorte.
//
// Com dezenas de milhares de casos, o que pesa é trazer linhas do banco para o
// Go. Por isso só os casos vêm um a um: as tags e os resultados chegam como uma
// lista de ids por tag e por situação, lida em ordem direto dos índices.
func (s *Store) ReportCases(ctx context.Context, projectID int64, version string, since time.Time) ([]domain.CaseRecord, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM test_cases WHERE project_id = ?`, projectID).Scan(&total); err != nil {
		return nil, translate(err)
	}
	cases := make([]domain.CaseRecord, 0, total)
	byID := make(map[int64]int, total)
	byVersion := make(map[int64]int, total)

	err := s.each(ctx, func(rows *sql.Rows) error {
		var record domain.CaseRecord
		var versionID int64
		if err := rows.Scan(&record.ID, &versionID, &record.Status, &record.Archived); err != nil {
			return err
		}
		byID[record.ID] = len(cases)
		byVersion[versionID] = len(cases)
		cases = append(cases, record)
		return nil
	}, `
		SELECT c.id, v.id, v.status, c.archived_at IS NOT NULL
		FROM test_cases c
		JOIN case_versions v ON v.id = `+latestVersion+`
		WHERE c.project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}

	// As versões antigas também aparecem na lista de cada tag, e ficam de fora
	// por não estarem em byVersion.
	err = s.eachTagVersions(ctx, projectID, func(tag string, versionIDs iter.Seq[int64]) {
		for id := range versionIDs {
			if i, ok := byVersion[id]; ok {
				cases[i].Tags = append(cases[i].Tags, tag)
			}
		}
	})
	if err != nil {
		return nil, err
	}

	err = s.eachList(ctx, func(status string, ids iter.Seq[int64]) {
		for id := range ids {
			if i, ok := byID[id]; ok {
				cases[i].Results.Count(domain.ResultStatus(status), 1)
			}
		}
	}, `
		SELECT x.status, group_concat(x.case_id)
		FROM execution_results x
		WHERE x.execution_id IN (
			SELECT e.id FROM executions e
			JOIN runs r ON r.id = e.run_id
			WHERE r.project_id = ?1 AND e.created_at >= ?2 AND (?3 = '' OR e.build = ?3)
		)
		GROUP BY x.execution_id, x.status`, projectID, sinceUnix(since), version)
	if err != nil {
		return nil, err
	}

	return cases, nil
}

// eachList percorre linhas com um nome e uma lista de ids do group_concat.
func (s *Store) eachList(ctx context.Context, visit func(name string, ids iter.Seq[int64]), query string, args ...any) error {
	return s.each(ctx, func(rows *sql.Rows) error {
		var name string
		var list sql.RawBytes
		if err := rows.Scan(&name, &list); err != nil {
			return err
		}
		visit(name, func(yield func(int64) bool) {
			for part := range bytes.SplitSeq(list, []byte(",")) {
				var id int64
				for _, digit := range part {
					id = id*10 + int64(digit-'0')
				}
				if !yield(id) {
					return
				}
			}
		})
		return nil
	}, query, args...)
}

// ReportExecutions devolve as execuções do recorte, da mais antiga para a mais
// recente. Com tag, conta só os casos dela e deixa de fora as execuções que não
// têm nenhum.
func (s *Store) ReportExecutions(ctx context.Context, projectID int64, filter domain.ReportFilter, since time.Time) ([]domain.ExecutionPoint, error) {
	points := []domain.ExecutionPoint{}

	err := s.each(ctx, func(rows *sql.Rows) error {
		var point domain.ExecutionPoint
		var createdAt int64
		var status sql.NullString
		var total int
		if err := rows.Scan(
			&point.ExecutionID, &point.RunID, &point.RunName, &point.Number,
			&point.Build, &point.Open, &createdAt, &status, &total,
		); err != nil {
			return err
		}

		// Uma linha por situação: as da mesma execução vêm juntas.
		if n := len(points); n == 0 || points[n-1].ExecutionID != point.ExecutionID {
			point.Date = toTime(createdAt)
			points = append(points, point)
		}
		points[len(points)-1].Progress.Count(domain.ResultStatus(status.String), total)
		return nil
	}, `
		WITH chosen AS (
			SELECT e.id FROM executions e
			JOIN runs r ON r.id = e.run_id
			WHERE r.project_id = ?1 AND e.created_at >= ?2 AND (?3 = '' OR e.build = ?3)
		),
		counts AS (
			SELECT x.execution_id, x.status, COUNT(*) AS total
			FROM execution_results x
			WHERE x.execution_id IN (SELECT id FROM chosen)
				AND (?4 = '' OR EXISTS (
					SELECT 1 FROM test_cases c
					JOIN case_tags t ON t.version_id = `+latestVersion+`
					WHERE c.id = x.case_id AND t.tag = ?4
				))
			GROUP BY x.execution_id, x.status
		)
		SELECT e.id, r.id, r.name, e.number, e.build, e.status = 'open', e.created_at, n.status, COALESCE(n.total, 0)
		FROM executions e
		JOIN runs r ON r.id = e.run_id
		LEFT JOIN counts n ON n.execution_id = e.id
		WHERE e.id IN (SELECT id FROM chosen) AND (?4 = '' OR n.execution_id IS NOT NULL)
		ORDER BY e.created_at, e.id`, projectID, sinceUnix(since), filter.Version, filter.Tag)

	return points, err
}

// ReportBugs devolve todos os bugs do projeto com tags e histórico, só com os
// campos que entram no relatório.
func (s *Store) ReportBugs(ctx context.Context, projectID int64) ([]domain.BugRecord, error) {
	bugs := []domain.BugRecord{}
	index := map[int64]int{}

	err := s.each(ctx, func(rows *sql.Rows) error {
		var bug domain.BugRecord
		var assigneeID sql.NullInt64
		var createdAt int64
		if err := rows.Scan(
			&bug.ID, &bug.Severity, &bug.Status, &assigneeID, &bug.AssigneeName,
			&bug.FoundVersion, &bug.FixedVersion, &createdAt,
		); err != nil {
			return err
		}
		if assigneeID.Valid {
			bug.AssigneeID = &assigneeID.Int64
		}
		bug.CreatedAt = toTime(createdAt)
		index[bug.ID] = len(bugs)
		bugs = append(bugs, bug)
		return nil
	}, `
		SELECT b.id, b.severity, b.status, b.assignee_id, COALESCE(u.name, ''),
			b.found_version, b.fixed_version, b.created_at
		FROM bugs b
		LEFT JOIN users u ON u.id = b.assignee_id
		WHERE b.project_id = ?
		ORDER BY b.id`, projectID)
	if err != nil {
		return nil, err
	}

	err = s.each(ctx, func(rows *sql.Rows) error {
		var bugID int64
		var tag string
		if err := rows.Scan(&bugID, &tag); err != nil {
			return err
		}
		bug := &bugs[index[bugID]]
		bug.Tags = append(bug.Tags, tag)
		return nil
	}, `
		SELECT t.bug_id, t.tag
		FROM bug_tags t
		JOIN bugs b ON b.id = t.bug_id
		WHERE b.project_id = ?
		ORDER BY t.tag`, projectID)
	if err != nil {
		return nil, err
	}

	err = s.each(ctx, func(rows *sql.Rows) error {
		var bugID, createdAt int64
		var event domain.BugEvent
		if err := rows.Scan(&bugID, &event.From, &event.To, &createdAt); err != nil {
			return err
		}
		event.CreatedAt = toTime(createdAt)
		bug := &bugs[index[bugID]]
		bug.Events = append(bug.Events, event)
		return nil
	}, `
		SELECT h.bug_id, h.from_status, h.to_status, h.created_at
		FROM bug_events h
		JOIN bugs b ON b.id = h.bug_id
		WHERE b.project_id = ?
		ORDER BY h.id`, projectID)
	if err != nil {
		return nil, err
	}

	return bugs, nil
}

// each roda uma consulta e entrega linha por linha.
func (s *Store) each(ctx context.Context, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return translate(err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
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
