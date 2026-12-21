package service

import (
	"context"
	"errors"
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

	role, err := s.store.GetMemberRole(ctx, projectID, user.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Access{}, nil
		}
		return domain.Access{}, err
	}
	return domain.Access{Role: role, Member: true}, nil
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
			result = append(result, domain.ProjectMembership{Project: p, Role: domain.RoleAdmin})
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

// CreateProject é exclusivo do Root. Quem cria não vira membro automaticamente:
// o Root já enxerga tudo.
func (s *Services) CreateProject(ctx context.Context, actor domain.User, key, name, description string) (domain.Project, error) {
	if !actor.IsRoot {
		return domain.Project{}, domain.ErrForbidden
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
	return project, nil
}

// UpdateProject pode ser feito pelo Admin do projeto ou pelo Root.
func (s *Services) UpdateProject(ctx context.Context, actor domain.User, projectID int64, key, name, description string) (domain.Project, error) {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return domain.Project{}, err
	}
	if !access.CanAdmin() {
		return domain.Project{}, domain.ErrForbidden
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
	if !actor.IsRoot {
		return domain.ErrForbidden
	}

	now := s.now()
	if archived {
		return s.store.SetProjectArchived(ctx, projectID, &now, now)
	}
	return s.store.SetProjectArchived(ctx, projectID, nil, now)
}

// DeleteProject apaga de vez, e só depois de arquivado, para evitar perda
// acidental de dados.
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
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !access.CanView() {
		return nil, domain.ErrForbidden
	}
	return s.store.ListProjectMembers(ctx, projectID)
}

// SetProjectMember adiciona um usuário ao projeto ou altera seu papel.
func (s *Services) SetProjectMember(ctx context.Context, actor domain.User, projectID, userID int64, role domain.Role) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}
	if !domain.ValidRole(string(role)) {
		v := &domain.ValidationError{}
		v.Add("role", "err.required")
		return v
	}

	// Rebaixar o último Admin deixaria o projeto sem quem o administre.
	if role != domain.RoleAdmin {
		if err := s.ensureNotLastAdmin(ctx, projectID, userID); err != nil {
			return err
		}
	}

	return s.store.SetProjectMember(ctx, projectID, userID, role, s.now())
}

func (s *Services) RemoveProjectMember(ctx context.Context, actor domain.User, projectID, userID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}
	if err := s.ensureNotLastAdmin(ctx, projectID, userID); err != nil {
		return err
	}
	return s.store.RemoveProjectMember(ctx, projectID, userID)
}

// ensureNotLastAdmin impede que o projeto fique sem nenhum Admin.
func (s *Services) ensureNotLastAdmin(ctx context.Context, projectID, userID int64) error {
	role, err := s.store.GetMemberRole(ctx, projectID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	if role != domain.RoleAdmin {
		return nil
	}

	admins, err := s.store.CountProjectAdmins(ctx, projectID)
	if err != nil {
		return err
	}
	if admins <= 1 {
		v := &domain.ValidationError{}
		v.Add("role", "err.last_admin")
		return v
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
