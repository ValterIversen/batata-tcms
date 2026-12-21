package store

import (
	"context"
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
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}), nil
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	return translate(s.q.DeleteSession(ctx, id))
}

// DeleteUserSessions derruba todas as sessões de um usuário, usado ao trocar a
// senha ou desativar a conta.
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	return translate(s.q.DeleteUserSessions(ctx, userID))
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	return translate(s.q.DeleteExpiredSessions(ctx, now.Unix()))
}

func (s *Store) RecordLoginAttempt(ctx context.Context, email, ip string, now time.Time) error {
	return translate(s.q.RecordLoginAttempt(ctx, sqlcgen.RecordLoginAttemptParams{
		Email: email,
		Ip:    ip,
		At:    now.Unix(),
	}))
}

// CountRecentLoginAttempts conta as falhas de login desde um instante, para
// limitar tentativas de força bruta.
func (s *Store) CountRecentLoginAttempts(ctx context.Context, email string, since time.Time) (int64, error) {
	n, err := s.q.CountRecentLoginAttempts(ctx, sqlcgen.CountRecentLoginAttemptsParams{
		LOWER: email,
		At:    since.Unix(),
	})
	return n, translate(err)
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
