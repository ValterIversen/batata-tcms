package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// CreateUserInput descreve o cadastro de um usuário. Quando ProjectID vem
// preenchido, o usuário já entra nesse projeto com o papel informado — é assim
// que um Admin de projeto cadastra alguém sem ser Root.
type CreateUserInput struct {
	Name      string
	Email     string
	Locale    string
	ProjectID int64
	Role      domain.Role
}

// CreateUser cadastra o usuário e devolve a senha temporária, que é mostrada
// uma única vez na tela para o admin repassar.
func (s *Services) CreateUser(ctx context.Context, actor domain.User, in CreateUserInput) (domain.User, string, error) {
	if err := s.canCreateUser(ctx, actor, in); err != nil {
		return domain.User{}, "", err
	}

	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.TrimSpace(in.Email)

	v := &domain.ValidationError{}
	if in.Name == "" {
		v.Add("name", "err.required")
	}
	if !domain.ValidEmail(in.Email) {
		v.Add("email", "err.email")
	}
	if in.ProjectID != 0 && !domain.ValidRole(string(in.Role)) {
		v.Add("role", "err.required")
	}
	if !domain.ValidLocale(in.Locale) {
		in.Locale = "pt-BR"
	}
	if err := v.OrNil(); err != nil {
		return domain.User{}, "", err
	}

	temp, err := auth.GenerateTemporaryPassword()
	if err != nil {
		return domain.User{}, "", err
	}
	hash, err := auth.HashPassword(temp)
	if err != nil {
		return domain.User{}, "", err
	}

	now := s.now()
	user, err := s.store.CreateUser(ctx, store.NewUser{
		Email:              in.Email,
		Name:               in.Name,
		PasswordHash:       hash,
		IsRoot:             false,
		MustChangePassword: true,
		Locale:             in.Locale,
		Theme:              "system",
	}, now)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			v := &domain.ValidationError{}
			v.Add("email", "err.email_taken")
			return domain.User{}, "", v
		}
		return domain.User{}, "", err
	}

	if in.ProjectID != 0 {
		if err := s.store.SetProjectMember(ctx, in.ProjectID, user.ID, in.Role, now); err != nil {
			return domain.User{}, "", err
		}
	}

	return user, temp, nil
}

func (s *Services) canCreateUser(ctx context.Context, actor domain.User, in CreateUserInput) error {
	if actor.IsRoot {
		return nil
	}
	if in.ProjectID == 0 {
		return domain.ErrForbidden
	}
	access, err := s.AccessFor(ctx, actor, in.ProjectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}
	return nil
}

func (s *Services) ListUsers(ctx context.Context, actor domain.User) ([]domain.User, error) {
	if !actor.IsRoot {
		return nil, domain.ErrForbidden
	}
	return s.store.ListUsers(ctx)
}

// ListAssignableUsers lista quem pode ser adicionado a um projeto. O Admin do
// projeto precisa enxergar essa lista para montar o time, mesmo sem ser Root.
func (s *Services) ListAssignableUsers(ctx context.Context, actor domain.User, projectID int64) ([]domain.User, error) {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !access.CanAdmin() {
		return nil, domain.ErrForbidden
	}

	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	// Contas desativadas não entram em projetos novos.
	active := make([]domain.User, 0, len(users))
	for _, u := range users {
		if u.Active {
			active = append(active, u)
		}
	}
	return active, nil
}

// UpdateProfile altera nome, idioma e tema. O usuário edita o próprio perfil;
// o Root pode editar o de qualquer um.
func (s *Services) UpdateProfile(ctx context.Context, actor domain.User, userID int64, name, email, locale, theme string) (domain.User, error) {
	if !actor.IsRoot && actor.ID != userID {
		return domain.User{}, domain.ErrForbidden
	}

	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)

	v := &domain.ValidationError{}
	if name == "" {
		v.Add("name", "err.required")
	}
	if !domain.ValidEmail(email) {
		v.Add("email", "err.email")
	}
	if !domain.ValidLocale(locale) {
		locale = "pt-BR"
	}
	if !domain.ValidTheme(theme) {
		theme = "system"
	}
	if err := v.OrNil(); err != nil {
		return domain.User{}, err
	}

	user, err := s.store.UpdateUser(ctx, userID, name, email, locale, theme, s.now())
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			v := &domain.ValidationError{}
			v.Add("email", "err.email_taken")
			return domain.User{}, v
		}
		return domain.User{}, err
	}
	return user, nil
}

// SetUserActive desativa ou reativa uma conta. Desativar derruba as sessões.
func (s *Services) SetUserActive(ctx context.Context, actor domain.User, userID int64, active bool) error {
	if !actor.IsRoot {
		return domain.ErrForbidden
	}
	if actor.ID == userID {
		return domain.ErrForbidden
	}

	target, err := s.store.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if target.IsRoot {
		return domain.ErrForbidden
	}

	if err := s.store.SetUserActive(ctx, userID, active, s.now()); err != nil {
		return err
	}
	if !active {
		return s.store.DeleteUserSessions(ctx, userID)
	}
	return nil
}

// DeleteUser remove a conta definitivamente. O Root nunca pode ser removido.
func (s *Services) DeleteUser(ctx context.Context, actor domain.User, userID int64) error {
	if !actor.IsRoot || actor.ID == userID {
		return domain.ErrForbidden
	}
	return s.store.DeleteUser(ctx, userID)
}
