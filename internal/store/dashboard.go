package store

import (
	"context"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// visibleProject limita a consulta aos projetos ativos que a pessoa enxerga. O
// Root vê todos. Espera o projeto com o apelido "p" e dois argumentos: se é
// Root e o id do usuário.
const visibleProject = `p.archived_at IS NULL AND (? = 1 OR EXISTS (
	SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.user_id = ?
))`

// OpenExecutionsFor lista as execuções em andamento que a pessoa enxerga, com as
// que têm casos dela primeiro.
func (s *Store) OpenExecutionsFor(ctx context.Context, user domain.User, limit int) ([]domain.OpenExecution, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.key, p.name, r.id, r.name, r.environment, e.id, e.number, (
			SELECT COUNT(*) FROM execution_results er
			WHERE er.execution_id = e.id AND er.status = 'not_run' AND er.assignee_id = ?
		) AS mine
		FROM executions e
		JOIN runs r ON r.id = e.run_id
		JOIN projects p ON p.id = r.project_id
		WHERE e.status = 'open' AND r.archived_at IS NULL AND `+visibleProject+`
		ORDER BY mine > 0 DESC, e.created_at DESC, e.id DESC
		LIMIT ?`,
		user.ID, boolToInt(user.IsRoot), user.ID, limit)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	items := []domain.OpenExecution{}
	for rows.Next() {
		var item domain.OpenExecution
		if err := rows.Scan(
			&item.Project.ID, &item.Project.Key, &item.Project.Name,
			&item.Run.ID, &item.Run.Name, &item.Run.Environment,
			&item.Execution.ID, &item.Execution.Number, &item.Mine,
		); err != nil {
			return nil, err
		}
		item.Execution.RunID = item.Run.ID
		item.Execution.Status = domain.ExecutionOpen
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// A conexão é única: o progresso só pode ser lido com as linhas fechadas.
	rows.Close()

	for i := range items {
		if items[i].Execution.Progress, err = s.ExecutionProgress(ctx, items[i].Execution.ID); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// PendingBugsFor lista os bugs sem solução mais recentes que a pessoa enxerga.
func (s *Store) PendingBugsFor(ctx context.Context, user domain.User, limit int) ([]domain.PendingBug, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.key, p.name, b.id, b.seq, b.title, b.severity, b.status
		FROM bugs b
		JOIN projects p ON p.id = b.project_id
		WHERE b.status IN ('open', 'in_progress') AND `+visibleProject+`
		ORDER BY b.created_at DESC, b.id DESC
		LIMIT ?`,
		boolToInt(user.IsRoot), user.ID, limit)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	items := []domain.PendingBug{}
	for rows.Next() {
		var item domain.PendingBug
		if err := rows.Scan(
			&item.Project.ID, &item.Project.Key, &item.Project.Name,
			&item.Bug.ID, &item.Bug.Seq, &item.Bug.Title, &item.Bug.Severity, &item.Bug.Status,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
