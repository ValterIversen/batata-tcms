package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

func (s *Store) CreateSession(ctx context.Context, id string, userID int64, expiresAt time.Time, ip, userAgent string, now time.Time) error {
	return translate(s.q.CreateSession(ctx, sqlcgen.CreateSessionParams{
		ID:        id,
		UserID:    userID,
		CreatedAt: now.Unix(),
		ExpiresAt: expiresAt.Unix(),
		Ip:        ip,
		UserAgent: userAgent,
	}))
}

// SessionUser devolve o usuário dono de uma sessão ainda válida.
func (s *Store) SessionUser(ctx context.Context, sessionID string, now time.Time) (domain.User, error) {
	row, err := s.q.GetSessionUser(ctx, sqlcgen.GetSessionUserParams{
		ID:        sessionID,
		ExpiresAt: now.Unix(),
	})
	if err != nil {
		return domain.User{}, translate(err)
	}
	return userFromRow(sqlcgen.User{
		ID:                 row.ID,
		Email:              row.Email,
		Name:               row.Name,
		PasswordHash:       row.PasswordHash,
		IsRoot:             row.IsRoot,
		MustChangePassword: row.MustChangePassword,
		Locale:             row.Locale,
		Theme:              row.Theme,
		Active:             row.Active,
		TwoFactor:          row.TwoFactor,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}), nil
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	return translate(s.q.DeleteSession(ctx, id))
}

// DeleteUserSessions derruba as sessões de um usuário e as entradas que ainda
// esperam o código, usado ao trocar a senha ou desativar a conta.
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	if err := s.q.DeleteUserLoginCodes(ctx, userID); err != nil {
		return translate(err)
	}
	return translate(s.q.DeleteUserSessions(ctx, userID))
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	return translate(s.q.DeleteExpiredSessions(ctx, now.Unix()))
}

// TakeLoginAttempt registra uma tentativa de entrar e devolve o id dela, ou
// falso quando a conta já fez limit tentativas desde o instante informado.
// Contar e gravar em um comando só impede que várias requisições ao mesmo tempo
// passem juntas pelo limite.
func (s *Store) TakeLoginAttempt(ctx context.Context, email, ip string, now, since time.Time, limit int) (int64, bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO login_attempts (email, ip, at)
		SELECT ?1, ?2, ?3
		WHERE (SELECT COUNT(*) FROM login_attempts WHERE lower(email) = lower(?1) AND at > ?4) < ?5
		RETURNING id`,
		email, ip, now.Unix(), since.Unix(), limit).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, translate(err)
}

func (s *Store) DeleteLoginAttempt(ctx context.Context, id int64) error {
	return translate(s.q.DeleteLoginAttempt(ctx, id))
}

func (s *Store) ClearLoginAttempts(ctx context.Context, email string) error {
	return translate(s.q.ClearLoginAttempts(ctx, email))
}

func (s *Store) DeleteOldLoginAttempts(ctx context.Context, before time.Time) error {
	return translate(s.q.DeleteOldLoginAttempts(ctx, before.Unix()))
}

// --- Recuperação de senha ---

func (s *Store) CreatePasswordReset(ctx context.Context, tokenHash string, userID int64, expiresAt, now time.Time) error {
	return translate(s.q.CreatePasswordReset(ctx, sqlcgen.CreatePasswordResetParams{
		TokenHash: tokenHash,
		UserID:    userID,
		ExpiresAt: expiresAt.Unix(),
		CreatedAt: now.Unix(),
	}))
}

// PasswordResetUser devolve a conta dona de um pedido ainda válido.
func (s *Store) PasswordResetUser(ctx context.Context, tokenHash string, now time.Time) (domain.User, error) {
	userID, err := s.q.GetPasswordResetUser(ctx, sqlcgen.GetPasswordResetUserParams{
		TokenHash: tokenHash,
		ExpiresAt: now.Unix(),
	})
	if err != nil {
		return domain.User{}, translate(err)
	}
	return s.GetUser(ctx, userID)
}

func (s *Store) CountRecentPasswordResets(ctx context.Context, userID int64, since time.Time) (int64, error) {
	count, err := s.q.CountRecentPasswordResets(ctx, sqlcgen.CountRecentPasswordResetsParams{
		UserID:    userID,
		CreatedAt: since.Unix(),
	})
	return count, translate(err)
}

func (s *Store) DeleteUserPasswordResets(ctx context.Context, userID int64) error {
	return translate(s.q.DeleteUserPasswordResets(ctx, userID))
}

func (s *Store) DeleteExpiredPasswordResets(ctx context.Context, now time.Time) error {
	return translate(s.q.DeleteExpiredPasswordResets(ctx, now.Unix()))
}

// --- Confirmação em duas etapas ---

// LoginCode é um código enviado por e-mail, à espera de ser digitado.
type LoginCode struct {
	UserID int64
	// Purpose diz para que ele serve: "login" ou "enable".
	Purpose   string
	CodeHash  string
	CreatedAt time.Time
}

func (s *Store) CreateLoginCode(ctx context.Context, tokenHash string, code LoginCode, expiresAt time.Time) error {
	return translate(s.q.CreateLoginCode(ctx, sqlcgen.CreateLoginCodeParams{
		TokenHash: tokenHash,
		UserID:    code.UserID,
		Purpose:   code.Purpose,
		CodeHash:  code.CodeHash,
		ExpiresAt: expiresAt.Unix(),
		CreatedAt: code.CreatedAt.Unix(),
	}))
}

// GetLoginCode devolve um código que ainda não venceu.
func (s *Store) GetLoginCode(ctx context.Context, tokenHash string, now time.Time) (LoginCode, error) {
	row, err := s.q.GetLoginCode(ctx, sqlcgen.GetLoginCodeParams{TokenHash: tokenHash, ExpiresAt: now.Unix()})
	if err != nil {
		return LoginCode{}, translate(err)
	}
	return LoginCode{UserID: row.UserID, Purpose: row.Purpose, CodeHash: row.CodeHash, CreatedAt: toTime(row.CreatedAt)}, nil
}

func (s *Store) CountRecentLoginCodes(ctx context.Context, userID int64, since time.Time) (int64, error) {
	count, err := s.q.CountRecentLoginCodes(ctx, sqlcgen.CountRecentLoginCodesParams{UserID: userID, CreatedAt: since.Unix()})
	return count, translate(err)
}

func (s *Store) DeleteLoginCode(ctx context.Context, tokenHash string) error {
	return translate(s.q.DeleteLoginCode(ctx, tokenHash))
}

func (s *Store) DeleteUserLoginCodes(ctx context.Context, userID int64) error {
	return translate(s.q.DeleteUserLoginCodes(ctx, userID))
}

func (s *Store) DeleteOldLoginCodes(ctx context.Context, before time.Time) error {
	return translate(s.q.DeleteOldLoginCodes(ctx, before.Unix()))
}
