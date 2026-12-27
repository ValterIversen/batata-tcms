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
// preenchido, o usuário já entra nesse projeto com o perfil informado — é assim
// que quem gerencia um projeto cadastra alguém sem ser Root.
type CreateUserInput struct {
	Name      string
	Email     string
	Locale    string
	ProjectID int64
	ProfileID int64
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
	if in.ProjectID != 0 {
		if err := collectErrors(v, "", 0, 1, s.checkProfile(ctx, in.ProfileID)); err != nil {
			return domain.User{}, "", err
		}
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
		if err := s.store.SetProjectMember(ctx, in.ProjectID, user.ID, in.ProfileID, now); err != nil {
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
	if err := s.require(ctx, actor, in.ProjectID, domain.ManageProject); err != nil {
		return err
	}
	return nil
}

func (s *Services) ListUsers(ctx context.Context, actor domain.User) ([]domain.User, error) {
	if !actor.IsRoot {
		return nil, domain.ErrForbidden
	}
	return s.store.ListUsers(ctx)
}

// ListAssignableUsers lista quem pode ser adicionado a um projeto. Quem gerencia
// o projeto precisa enxergar essa lista para montar o time, mesmo sem ser Root.
func (s *Services) ListAssignableUsers(ctx context.Context, actor domain.User, projectID int64) ([]domain.User, error) {
	if err := s.require(ctx, actor, projectID, domain.ManageProject); err != nil {
		return nil, err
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

// UserInput são os dados editáveis de uma conta.
type UserInput struct {
	Name   string
	Email  string
	Locale string
	Theme  string
	// Password é a senha atual, pedida a quem troca o próprio e-mail.
	Password string
}

// UpdateUser altera os dados de uma conta. Cada um muda os próprios; o Root, os
// de qualquer um.
//
// O e-mail é a chave da conta: recebe o link que redefine a senha e o código da
// segunda etapa. Por isso, trocar o próprio exige a senha atual e desliga a
// segunda etapa até o endereço novo ser confirmado: com um erro de digitação, a
// pessoa ficaria do lado de fora.
func (s *Services) UpdateUser(ctx context.Context, actor domain.User, userID int64, in UserInput) (domain.User, error) {
	own := actor.ID == userID
	if !actor.IsRoot && !own {
		return domain.User{}, domain.ErrForbidden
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
	if !domain.ValidLocale(in.Locale) {
		in.Locale = "pt-BR"
	}
	if !domain.ValidTheme(in.Theme) {
		in.Theme = "system"
	}
	if err := v.OrNil(); err != nil {
		return domain.User{}, err
	}

	newEmail := own && !strings.EqualFold(in.Email, actor.Email)
	if newEmail {
		if err := s.checkOwnPassword(ctx, userID, in.Password); err != nil {
			return domain.User{}, err
		}
	}

	now := s.now()
	user, err := s.store.UpdateUser(ctx, userID, in.Name, in.Email, in.Locale, in.Theme, now)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			v := &domain.ValidationError{}
			v.Add("email", "err.email_taken")
			return domain.User{}, v
		}
		return domain.User{}, err
	}

	if newEmail && user.TwoFactor {
		user.TwoFactor = false
		if err := s.store.SetUserTwoFactor(ctx, userID, false, now); err != nil {
			return domain.User{}, err
		}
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
