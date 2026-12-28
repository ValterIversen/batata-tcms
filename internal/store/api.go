package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// --- Tokens de API ---

func (s *Store) CreateAPIToken(ctx context.Context, userID int64, name, hash, prefix string, now time.Time) (domain.APIToken, error) {
	row, err := s.q.CreateAPIToken(ctx, sqlcgen.CreateAPITokenParams{
		UserID:    userID,
		Name:      name,
		TokenHash: hash,
		Prefix:    prefix,
		CreatedAt: now.Unix(),
	})
	if err != nil {
		return domain.APIToken{}, translate(err)
	}
	return tokenFromRow(row), nil
}

// APITokenByHash encontra o token ativo correspondente ao hash recebido.
func (s *Store) APITokenByHash(ctx context.Context, hash string) (domain.APIToken, error) {
	row, err := s.q.GetAPITokenByHash(ctx, hash)
	if err != nil {
		return domain.APIToken{}, translate(err)
	}
	return tokenFromRow(row), nil
}

func (s *Store) GetAPIToken(ctx context.Context, id int64) (domain.APIToken, error) {
	row, err := s.q.GetAPIToken(ctx, id)
	if err != nil {
		return domain.APIToken{}, translate(err)
	}
	return tokenFromRow(row), nil
}

func (s *Store) ListAPITokens(ctx context.Context, userID int64) ([]domain.APIToken, error) {
	rows, err := s.q.ListAPITokens(ctx, userID)
	if err != nil {
		return nil, translate(err)
	}

	tokens := make([]domain.APIToken, 0, len(rows))
	for _, row := range rows {
		tokens = append(tokens, tokenFromRow(row))
	}
	return tokens, nil
}

// TouchAPIToken registra o último uso, para o usuário saber se o token está
// realmente em uso antes de revogá-lo.
func (s *Store) TouchAPIToken(ctx context.Context, id int64, now time.Time) error {
	return translate(s.q.TouchAPIToken(ctx, sqlcgen.TouchAPITokenParams{
		ID:         id,
		LastUsedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
	}))
}

func (s *Store) RevokeAPIToken(ctx context.Context, id int64, now time.Time) error {
	return translate(s.q.RevokeAPIToken(ctx, sqlcgen.RevokeAPITokenParams{
		ID:        id,
		RevokedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
	}))
}

// --- Webhooks ---

func (s *Store) GetWebhook(ctx context.Context, id int64) (domain.Webhook, error) {
	row, err := s.q.GetWebhook(ctx, id)
	if err != nil {
		return domain.Webhook{}, translate(err)
	}
	return webhookFromRow(row), nil
}

func (s *Store) ListWebhooks(ctx context.Context, projectID int64, onlyActive bool) ([]domain.Webhook, error) {
	var rows []sqlcgen.Webhook
	var err error

	if onlyActive {
		rows, err = s.q.ListActiveWebhooks(ctx, projectID)
	} else {
		rows, err = s.q.ListWebhooks(ctx, projectID)
	}
	if err != nil {
		return nil, translate(err)
	}

	hooks := make([]domain.Webhook, 0, len(rows))
	for _, row := range rows {
		hooks = append(hooks, webhookFromRow(row))
	}
	return hooks, nil
}

func (s *Store) CreateWebhook(ctx context.Context, projectID int64, url, secret string, events []domain.WebhookEvent, now time.Time) (domain.Webhook, error) {
	row, err := s.q.CreateWebhook(ctx, sqlcgen.CreateWebhookParams{
		ProjectID: projectID,
		Url:       url,
		Secret:    secret,
		Events:    domain.EncodeEvents(events),
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.Webhook{}, translate(err)
	}
	return webhookFromRow(row), nil
}

func (s *Store) UpdateWebhook(ctx context.Context, id int64, url, secret string, events []domain.WebhookEvent, active bool, now time.Time) (domain.Webhook, error) {
	row, err := s.q.UpdateWebhook(ctx, sqlcgen.UpdateWebhookParams{
		ID:        id,
		Url:       url,
		Secret:    secret,
		Events:    domain.EncodeEvents(events),
		Active:    boolToInt(active),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.Webhook{}, translate(err)
	}
	return webhookFromRow(row), nil
}

func (s *Store) DeleteWebhook(ctx context.Context, id int64) error {
	return translate(s.q.DeleteWebhook(ctx, id))
}

// RecordWebhookDelivery guarda o resultado da última tentativa de entrega.
func (s *Store) RecordWebhookDelivery(ctx context.Context, id int64, status int, errMessage string, now time.Time) error {
	var code sql.NullInt64
	if status > 0 {
		code = sql.NullInt64{Int64: int64(status), Valid: true}
	}

	return translate(s.q.RecordWebhookDelivery(ctx, sqlcgen.RecordWebhookDeliveryParams{
		ID:         id,
		LastStatus: code,
		LastError:  errMessage,
		LastSentAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
	}))
}

// CaseBySeq encontra o caso pelo número visível dentro do projeto, que é como a
// API identifica os casos.
func (s *Store) CaseBySeq(ctx context.Context, projectID, seq int64) (domain.TestCase, error) {
	const query = `
		SELECT id, project_id, suite_id, seq, position, archived_at, created_at, updated_at
		FROM test_cases WHERE project_id = ? AND seq = ?`

	var (
		testCase   domain.TestCase
		archivedAt sql.NullInt64
		createdAt  int64
		updatedAt  int64
	)

	err := s.db.QueryRowContext(ctx, query, projectID, seq).Scan(
		&testCase.ID, &testCase.ProjectID, &testCase.SuiteID, &testCase.Seq,
		&testCase.Position, &archivedAt, &createdAt, &updatedAt,
	)
	if err != nil {
		return domain.TestCase{}, translate(err)
	}

	testCase.Archived = archivedAt.Valid
	testCase.ArchivedAt = nullTime(archivedAt)
	testCase.CreatedAt = toTime(createdAt)
	testCase.UpdatedAt = toTime(updatedAt)

	return testCase, nil
}

// RunByName encontra a run pelo nome dentro do projeto, ignorando a caixa. A
// API usa isso para reaproveitar a run a cada rodada do pipeline.
func (s *Store) RunByName(ctx context.Context, projectID int64, name string) (domain.Run, error) {
	const query = `
		SELECT id FROM runs
		WHERE project_id = ? AND lower(name) = lower(?) AND archived_at IS NULL
		ORDER BY id DESC LIMIT 1`

	var id int64
	if err := s.db.QueryRowContext(ctx, query, projectID, name).Scan(&id); err != nil {
		return domain.Run{}, translate(err)
	}

	return s.GetRun(ctx, id)
}

// PlanByName encontra o plano ativo pelo nome dentro do projeto.
func (s *Store) PlanByName(ctx context.Context, projectID int64, name string) (domain.TestPlan, error) {
	const query = `
		SELECT id FROM test_plans
		WHERE project_id = ? AND lower(name) = lower(?)
		ORDER BY active DESC, id DESC LIMIT 1`

	var id int64
	if err := s.db.QueryRowContext(ctx, query, projectID, name).Scan(&id); err != nil {
		return domain.TestPlan{}, translate(err)
	}

	return s.GetTestPlan(ctx, id)
}

// OpenExecution devolve a execução aberta mais recente de uma run, se houver.
func (s *Store) OpenExecution(ctx context.Context, runID int64) (domain.Execution, error) {
	const query = `
		SELECT id FROM executions
		WHERE run_id = ? AND status = 'open'
		ORDER BY number DESC LIMIT 1`

	var id int64
	if err := s.db.QueryRowContext(ctx, query, runID).Scan(&id); err != nil {
		return domain.Execution{}, translate(err)
	}

	return s.GetExecution(ctx, id)
}

func tokenFromRow(row sqlcgen.ApiToken) domain.APIToken {
	return domain.APIToken{
		ID:         row.ID,
		UserID:     row.UserID,
		Name:       row.Name,
		Prefix:     row.Prefix,
		LastUsedAt: nullTime(row.LastUsedAt),
		RevokedAt:  nullTime(row.RevokedAt),
		CreatedAt:  toTime(row.CreatedAt),
	}
}

func webhookFromRow(row sqlcgen.Webhook) domain.Webhook {
	hook := domain.Webhook{
		ID:         row.ID,
		ProjectID:  row.ProjectID,
		URL:        row.Url,
		Secret:     row.Secret,
		Events:     domain.DecodeEvents(row.Events),
		Active:     intToBool(row.Active),
		LastError:  row.LastError,
		LastSentAt: nullTime(row.LastSentAt),
		CreatedAt:  toTime(row.CreatedAt),
		UpdatedAt:  toTime(row.UpdatedAt),
	}
	if row.LastStatus.Valid {
		hook.LastStatus = int(row.LastStatus.Int64)
	}
	return hook
}

// BugBySeq encontra o bug pelo número dentro do projeto.
func (s *Store) BugBySeq(ctx context.Context, projectID, seq int64) (domain.Bug, error) {
	var id int64
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM bugs WHERE project_id = ? AND seq = ?", projectID, seq).Scan(&id); err != nil {
		return domain.Bug{}, translate(err)
	}
	return s.GetBug(ctx, id)
}
