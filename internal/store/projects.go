package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

func (s *Store) GetProject(ctx context.Context, id int64) (domain.Project, error) {
	row, err := s.q.GetProject(ctx, id)
	if err != nil {
		return domain.Project{}, translate(err)
	}
	return projectFromRow(row), nil
}

func (s *Store) GetProjectByKey(ctx context.Context, key string) (domain.Project, error) {
	row, err := s.q.GetProjectByKey(ctx, key)
	if err != nil {
		return domain.Project{}, translate(err)
	}
	return projectFromRow(row), nil
}

// ListProjects devolve todos os projetos. Usado pelo Root.
func (s *Store) ListProjects(ctx context.Context, includeArchived bool) ([]domain.Project, error) {
	rows, err := s.q.ListProjects(ctx, boolToInt(includeArchived))
	if err != nil {
		return nil, translate(err)
	}
	projects := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		projects = append(projects, projectFromRow(row))
	}
	return projects, nil
}

// ListProjectsForUser devolve apenas os projetos em que o usuário tem papel,
// junto do papel em cada um.
func (s *Store) ListProjectsForUser(ctx context.Context, userID int64, includeArchived bool) ([]domain.ProjectMembership, error) {
	rows, err := s.q.ListProjectsForUser(ctx, sqlcgen.ListProjectsForUserParams{
		UserID:          userID,
		IncludeArchived: boolToInt(includeArchived),
	})
	if err != nil {
		return nil, translate(err)
	}
	memberships := make([]domain.ProjectMembership, 0, len(rows))
	for _, row := range rows {
		memberships = append(memberships, domain.ProjectMembership{
			Project: projectFromRow(sqlcgen.Project{
				ID:          row.ID,
				Key:         row.Key,
				Name:        row.Name,
				Description: row.Description,
				ArchivedAt:  row.ArchivedAt,
				CreatedAt:   row.CreatedAt,
				UpdatedAt:   row.UpdatedAt,
			}),
			Role: domain.Role(row.Role),
		})
	}
	return memberships, nil
}

func (s *Store) CreateProject(ctx context.Context, key, name, description string, now time.Time) (domain.Project, error) {
	row, err := s.q.CreateProject(ctx, sqlcgen.CreateProjectParams{
		Key:         key,
		Name:        name,
		Description: description,
		CreatedAt:   now.Unix(),
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.Project{}, translate(err)
	}
	return projectFromRow(row), nil
}

func (s *Store) UpdateProject(ctx context.Context, id int64, key, name, description string, now time.Time) (domain.Project, error) {
	row, err := s.q.UpdateProject(ctx, sqlcgen.UpdateProjectParams{
		ID:          id,
		Key:         key,
		Name:        name,
		Description: description,
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.Project{}, translate(err)
	}
	return projectFromRow(row), nil
}

// SetProjectArchived arquiva (data preenchida) ou restaura (data nula).
func (s *Store) SetProjectArchived(ctx context.Context, id int64, archivedAt *time.Time, now time.Time) error {
	var value sql.NullInt64
	if archivedAt != nil {
		value = sql.NullInt64{Int64: archivedAt.Unix(), Valid: true}
	}
	return translate(s.q.SetProjectArchived(ctx, sqlcgen.SetProjectArchivedParams{
		ID:         id,
		ArchivedAt: value,
		UpdatedAt:  now.Unix(),
	}))
}

func (s *Store) DeleteProject(ctx context.Context, id int64) error {
	return translate(s.q.DeleteProject(ctx, id))
}

// GetMemberRole devolve o papel do usuário no projeto, ou ErrNotFound quando
// ele não participa.
func (s *Store) GetMemberRole(ctx context.Context, projectID, userID int64) (domain.Role, error) {
	role, err := s.q.GetMemberRole(ctx, sqlcgen.GetMemberRoleParams{
		ProjectID: projectID,
		UserID:    userID,
	})
	if err != nil {
		return "", translate(err)
	}
	return domain.Role(role), nil
}

func (s *Store) ListProjectMembers(ctx context.Context, projectID int64) ([]domain.Member, error) {
	rows, err := s.q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return nil, translate(err)
	}
	members := make([]domain.Member, 0, len(rows))
	for _, row := range rows {
		members = append(members, domain.Member{
			UserID:     row.UserID,
			UserName:   row.UserName,
			UserEmail:  row.UserEmail,
			UserActive: intToBool(row.UserActive),
			Role:       domain.Role(row.Role),
			CreatedAt:  toTime(row.CreatedAt),
		})
	}
	return members, nil
}

// ListAssignees lista quem pode ser responsável por algo no projeto. O Root
// entra mesmo sem ser membro, porque enxerga e executa tudo.
func (s *Store) ListAssignees(ctx context.Context, projectID int64, includeViewers bool) ([]domain.Assignee, error) {
	rows, err := s.q.ListAssignees(ctx, sqlcgen.ListAssigneesParams{
		ProjectID:      projectID,
		IncludeViewers: boolToInt(includeViewers),
	})
	if err != nil {
		return nil, translate(err)
	}
	people := make([]domain.Assignee, 0, len(rows))
	for _, row := range rows {
		people = append(people, domain.Assignee{ID: row.ID, Name: row.Name})
	}
	return people, nil
}

func (s *Store) SetProjectMember(ctx context.Context, projectID, userID int64, role domain.Role, now time.Time) error {
	return translate(s.q.SetProjectMember(ctx, sqlcgen.SetProjectMemberParams{
		ProjectID: projectID,
		UserID:    userID,
		Role:      string(role),
		CreatedAt: now.Unix(),
	}))
}

func (s *Store) RemoveProjectMember(ctx context.Context, projectID, userID int64) error {
	return translate(s.q.RemoveProjectMember(ctx, sqlcgen.RemoveProjectMemberParams{
		ProjectID: projectID,
		UserID:    userID,
	}))
}

func (s *Store) CountProjectAdmins(ctx context.Context, projectID int64) (int64, error) {
	n, err := s.q.CountProjectAdmins(ctx, projectID)
	return n, translate(err)
}

func projectFromRow(row sqlcgen.Project) domain.Project {
	return domain.Project{
		ID:          row.ID,
		Key:         row.Key,
		Name:        row.Name,
		Description: row.Description,
		Archived:    row.ArchivedAt.Valid,
		ArchivedAt:  nullTime(row.ArchivedAt),
		CreatedAt:   toTime(row.CreatedAt),
		UpdatedAt:   toTime(row.UpdatedAt),
	}
}
