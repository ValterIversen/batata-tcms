package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// AccessFor resolve o que o usuário pode fazer em um projeto. O Root tem
// acesso total sem precisar ser membro.
func (s *Services) AccessFor(ctx context.Context, user domain.User, projectID int64) (domain.Access, error) {
	if user.IsRoot {
		return domain.RootAccess(), nil
	}

	profile, err := s.store.GetMemberProfile(ctx, projectID, user.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Access{}, nil
		}
		return domain.Access{}, err
	}
	return domain.MemberAccess(profile), nil
}

// requireView confere se a pessoa participa do projeto.
func (s *Services) requireView(ctx context.Context, actor domain.User, projectID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanView() {
		return domain.ErrForbidden
	}
	return nil
}

// require confere se o perfil da pessoa no projeto deixa fazer.
func (s *Services) require(ctx context.Context, actor domain.User, projectID int64, permission domain.Permission) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.Can(permission) {
		return domain.ErrForbidden
	}
	return nil
}

// ListProjects devolve os projetos visíveis para o usuário: todos, se for
// Root; apenas os que participa, caso contrário.
func (s *Services) ListProjects(ctx context.Context, user domain.User, includeArchived bool) ([]domain.ProjectMembership, error) {
	if user.IsRoot {
		projects, err := s.store.ListProjects(ctx, includeArchived)
		if err != nil {
			return nil, err
		}
		result := make([]domain.ProjectMembership, 0, len(projects))
		for _, p := range projects {
			result = append(result, domain.ProjectMembership{Project: p, Access: domain.RootAccess()})
		}
		return result, nil
	}
	return s.store.ListProjectsForUser(ctx, user.ID, includeArchived)
}

// GetProject carrega um projeto verificando o acesso do usuário.
func (s *Services) GetProject(ctx context.Context, user domain.User, projectID int64) (domain.Project, domain.Access, error) {
	access, err := s.AccessFor(ctx, user, projectID)
	if err != nil {
		return domain.Project{}, domain.Access{}, err
	}
	if !access.CanView() {
		return domain.Project{}, domain.Access{}, domain.ErrForbidden
	}

	project, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return domain.Project{}, domain.Access{}, err
	}
	return project, access, nil
}

// CreateProject cria um projeto. Podem o Root e quem já gerencia algum projeto,
// que entra no novo com o mesmo perfil. O Root não precisa entrar: ele já
// enxerga tudo.
func (s *Services) CreateProject(ctx context.Context, actor domain.User, key, name, description string) (domain.Project, error) {
	var profileID int64
	if !actor.IsRoot {
		memberships, err := s.store.ListProjectsForUser(ctx, actor.ID, true)
		if err != nil {
			return domain.Project{}, err
		}
		at := slices.IndexFunc(memberships, func(m domain.ProjectMembership) bool { return m.Access.Can(domain.ManageProject) })
		if at < 0 {
			return domain.Project{}, domain.ErrForbidden
		}
		profileID = memberships[at].Access.Profile.ID
	}

	key = strings.ToUpper(strings.TrimSpace(key))
	name = strings.TrimSpace(name)

	if err := validateProject(key, name); err != nil {
		return domain.Project{}, err
	}

	project, err := s.store.CreateProject(ctx, key, name, strings.TrimSpace(description), s.now())
	if err != nil {
		return domain.Project{}, conflictAsKeyTaken(err)
	}
	if profileID != 0 {
		return project, s.store.SetProjectMember(ctx, project.ID, actor.ID, profileID, s.now())
	}
	return project, nil
}

// UpdateProject muda o nome, o prefixo e a descrição.
func (s *Services) UpdateProject(ctx context.Context, actor domain.User, projectID int64, key, name, description string) (domain.Project, error) {
	if err := s.require(ctx, actor, projectID, domain.ManageProject); err != nil {
		return domain.Project{}, err
	}

	key = strings.ToUpper(strings.TrimSpace(key))
	name = strings.TrimSpace(name)

	if err := validateProject(key, name); err != nil {
		return domain.Project{}, err
	}

	project, err := s.store.UpdateProject(ctx, projectID, key, name, strings.TrimSpace(description), s.now())
	if err != nil {
		return domain.Project{}, conflictAsKeyTaken(err)
	}
	return project, nil
}

// SetProjectArchived arquiva ou restaura o projeto (exclusão reversível).
func (s *Services) SetProjectArchived(ctx context.Context, actor domain.User, projectID int64, archived bool) error {
	if err := s.require(ctx, actor, projectID, domain.ManageProject); err != nil {
		return err
	}

	now := s.now()
	if archived {
		return s.store.SetProjectArchived(ctx, projectID, &now, now)
	}
	return s.store.SetProjectArchived(ctx, projectID, nil, now)
}

// DeleteProject apaga de vez, e só depois de arquivado, para evitar perda
// acidental de dados. É a única ação de projeto que só o Root faz.
func (s *Services) DeleteProject(ctx context.Context, actor domain.User, projectID int64) error {
	if !actor.IsRoot {
		return domain.ErrForbidden
	}

	project, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return err
	}
	if !project.Archived {
		v := &domain.ValidationError{}
		v.Add("project", "err.archive_first")
		return v
	}

	return s.deleteWithFiles(ctx, store.ProjectAttachments, projectID, s.store.DeleteProject)
}

func (s *Services) ListProjectMembers(ctx context.Context, actor domain.User, projectID int64) ([]domain.Member, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListProjectMembers(ctx, projectID)
}

// SetProjectMember põe alguém no projeto ou troca o perfil de quem já está.
func (s *Services) SetProjectMember(ctx context.Context, actor domain.User, projectID, userID, profileID int64) error {
	if err := s.canChangeMember(ctx, actor, projectID, userID); err != nil {
		return err
	}
	if err := s.checkProfile(ctx, profileID); err != nil {
		return err
	}
	return s.store.SetProjectMember(ctx, projectID, userID, profileID, s.now())
}

func (s *Services) RemoveProjectMember(ctx context.Context, actor domain.User, projectID, userID int64) error {
	if err := s.canChangeMember(ctx, actor, projectID, userID); err != nil {
		return err
	}
	return s.store.RemoveProjectMember(ctx, projectID, userID)
}

// canChangeMember deixa quem gerencia o projeto cuidar do perfil dos outros. O
// próprio fica com outra pessoa: assim ninguém se dá mais permissões nem perde o
// acesso ao projeto por engano.
func (s *Services) canChangeMember(ctx context.Context, actor domain.User, projectID, userID int64) error {
	if err := s.require(ctx, actor, projectID, domain.ManageProject); err != nil {
		return err
	}
	if !actor.IsRoot && actor.ID == userID {
		return profileError("profile_id", "err.own_profile")
	}
	return nil
}

func validateProject(key, name string) error {
	v := &domain.ValidationError{}
	if !domain.ValidProjectKey(key) {
		v.Add("key", "err.project_key")
	}
	if name == "" {
		v.Add("name", "err.required")
	}
	return v.OrNil()
}

func conflictAsKeyTaken(err error) error {
	if errors.Is(err, domain.ErrConflict) {
		v := &domain.ValidationError{}
		v.Add("key", "err.project_key_taken")
		return v
	}
	return err
}
