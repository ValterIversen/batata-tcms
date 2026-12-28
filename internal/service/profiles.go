package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ListProfiles lista os perfis. Não é segredo o que cada um pode fazer: quem
// gerencia um projeto escolhe entre eles, e a tela do projeto explica.
func (s *Services) ListProfiles(ctx context.Context) ([]domain.Profile, error) {
	return s.store.ListProfiles(ctx)
}

// GetProfile carrega um perfil para o Root editar.
func (s *Services) GetProfile(ctx context.Context, actor domain.User, id int64) (domain.Profile, error) {
	if !actor.IsRoot {
		return domain.Profile{}, domain.ErrForbidden
	}
	return s.store.GetProfile(ctx, id)
}

// SaveProfile cria um perfil, com id zero, ou altera um que já existe. Só o Root
// mexe neles, porque um perfil vale em todos os projetos.
func (s *Services) SaveProfile(ctx context.Context, actor domain.User, id int64, name string, permissions []string) (domain.Profile, error) {
	if !actor.IsRoot {
		return domain.Profile{}, domain.ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Profile{}, profileError("name", "err.required")
	}

	profile := domain.Profile{ID: id, Name: name, Permissions: domain.NormalizePermissions(permissions)}
	var err error
	if id == 0 {
		profile, err = s.store.CreateProfile(ctx, name, profile.Permissions, s.now())
	} else if _, err = s.store.GetProfile(ctx, id); err == nil {
		err = s.store.UpdateProfile(ctx, id, name, profile.Permissions, s.now())
	}
	if errors.Is(err, domain.ErrConflict) {
		return domain.Profile{}, profileError("name", "err.profile_name_taken")
	}
	return profile, err
}

// DeleteProfile apaga um perfil que ninguém usa.
func (s *Services) DeleteProfile(ctx context.Context, actor domain.User, id int64) error {
	if !actor.IsRoot {
		return domain.ErrForbidden
	}
	profile, err := s.store.GetProfile(ctx, id)
	if err != nil {
		return err
	}
	if profile.People > 0 {
		return profileError("profile", "err.profile_in_use")
	}
	return s.store.DeleteProfile(ctx, id)
}

// checkProfile confere se o perfil escolhido para alguém existe.
func (s *Services) checkProfile(ctx context.Context, id int64) error {
	_, err := s.store.GetProfile(ctx, id)
	if errIsNotFound(err) {
		return profileError("profile_id", "err.required")
	}
	return err
}

func profileError(field, message string) error {
	v := &domain.ValidationError{}
	v.Add(field, message)
	return v
}
