package store

import (
	"context"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// NewUser reúne os dados necessários para criar um usuário.
type NewUser struct {
	Email              string
	Name               string
	PasswordHash       string
	IsRoot             bool
	MustChangePassword bool
	Locale             string
	Theme              string
}

func (s *Store) CountUsers(ctx context.Context) (int64, error) {
	n, err := s.q.CountUsers(ctx)
	return n, translate(err)
}

func (s *Store) GetUser(ctx context.Context, id int64) (domain.User, error) {
	row, err := s.q.GetUser(ctx, id)
	if err != nil {
		return domain.User{}, translate(err)
	}
	return userFromRow(row), nil
}

// GetUserWithHash devolve o usuário junto do hash da senha, usado apenas na
// autenticação.
func (s *Store) GetUserWithHash(ctx context.Context, email string) (domain.User, string, error) {
	row, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		return domain.User{}, "", translate(err)
	}
	return userFromRow(row), row.PasswordHash, nil
}

func (s *Store) GetUserHashByID(ctx context.Context, id int64) (string, error) {
	row, err := s.q.GetUser(ctx, id)
	if err != nil {
		return "", translate(err)
	}
	return row.PasswordHash, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.q.ListUsers(ctx)
	if err != nil {
		return nil, translate(err)
	}
	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, userFromRow(row))
	}
	return users, nil
}

func (s *Store) CreateUser(ctx context.Context, u NewUser, now time.Time) (domain.User, error) {
	row, err := s.q.CreateUser(ctx, sqlcgen.CreateUserParams{
		Email:              u.Email,
		Name:               u.Name,
		PasswordHash:       u.PasswordHash,
		IsRoot:             boolToInt(u.IsRoot),
		MustChangePassword: boolToInt(u.MustChangePassword),
		Locale:             u.Locale,
		Theme:              u.Theme,
		CreatedAt:          now.Unix(),
		UpdatedAt:          now.Unix(),
	})
	if err != nil {
		return domain.User{}, translate(err)
	}
	return userFromRow(row), nil
}

func (s *Store) UpdateUser(ctx context.Context, id int64, name, email, locale, theme string, now time.Time) (domain.User, error) {
	row, err := s.q.UpdateUser(ctx, sqlcgen.UpdateUserParams{
		ID:        id,
		Name:      name,
		Email:     email,
		Locale:    locale,
		Theme:     theme,
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.User{}, translate(err)
	}
	return userFromRow(row), nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, id int64, hash string, mustChange bool, now time.Time) error {
	return translate(s.q.UpdateUserPassword(ctx, sqlcgen.UpdateUserPasswordParams{
		ID:                 id,
		PasswordHash:       hash,
		MustChangePassword: boolToInt(mustChange),
		UpdatedAt:          now.Unix(),
	}))
}

func (s *Store) SetUserActive(ctx context.Context, id int64, active bool, now time.Time) error {
	return translate(s.q.SetUserActive(ctx, sqlcgen.SetUserActiveParams{
		ID:        id,
		Active:    boolToInt(active),
		UpdatedAt: now.Unix(),
	}))
}

func (s *Store) SetUserTwoFactor(ctx context.Context, id int64, on bool, now time.Time) error {
	return translate(s.q.SetUserTwoFactor(ctx, sqlcgen.SetUserTwoFactorParams{
		ID:        id,
		TwoFactor: boolToInt(on),
		UpdatedAt: now.Unix(),
	}))
}

// DeleteUser nunca remove o Root: a query ignora is_root = 1.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	return translate(s.q.DeleteUser(ctx, id))
}

func userFromRow(row sqlcgen.User) domain.User {
	return domain.User{
		ID:                 row.ID,
		Email:              row.Email,
		Name:               row.Name,
		IsRoot:             intToBool(row.IsRoot),
		MustChangePassword: intToBool(row.MustChangePassword),
		Locale:             row.Locale,
		Theme:              row.Theme,
		Active:             intToBool(row.Active),
		TwoFactor:          intToBool(row.TwoFactor),
		CreatedAt:          toTime(row.CreatedAt),
		UpdatedAt:          toTime(row.UpdatedAt),
	}
}
