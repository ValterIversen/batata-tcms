package store

import (
	"context"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// ListProfiles devolve os perfis em ordem alfabética, com quantas pessoas têm
// cada um.
func (s *Store) ListProfiles(ctx context.Context) ([]domain.Profile, error) {
	rows, err := s.q.ListProfiles(ctx)
	if err != nil {
		return nil, translate(err)
	}
	profiles := make([]domain.Profile, 0, len(rows))
	for _, row := range rows {
		profile := profileFrom(row.ID, row.Name, row.Permissions)
		profile.People = int(row.People)
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

func (s *Store) GetProfile(ctx context.Context, id int64) (domain.Profile, error) {
	row, err := s.q.GetProfile(ctx, id)
	if err != nil {
		return domain.Profile{}, translate(err)
	}
	profile := profileFrom(row.ID, row.Name, row.Permissions)
	profile.People = int(row.People)
	return profile, nil
}

func (s *Store) CreateProfile(ctx context.Context, name string, permissions []domain.Permission, now time.Time) (domain.Profile, error) {
	row, err := s.q.CreateProfile(ctx, sqlcgen.CreateProfileParams{
		Name:        name,
		Permissions: domain.EncodePermissions(permissions),
		CreatedAt:   now.Unix(),
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.Profile{}, translate(err)
	}
	return profileFrom(row.ID, row.Name, row.Permissions), nil
}

func (s *Store) UpdateProfile(ctx context.Context, id int64, name string, permissions []domain.Permission, now time.Time) error {
	return translate(s.q.UpdateProfile(ctx, sqlcgen.UpdateProfileParams{
		ID:          id,
		Name:        name,
		Permissions: domain.EncodePermissions(permissions),
		UpdatedAt:   now.Unix(),
	}))
}

func (s *Store) DeleteProfile(ctx context.Context, id int64) error {
	return translate(s.q.DeleteProfile(ctx, id))
}

func profileFrom(id int64, name, permissions string) domain.Profile {
	return domain.Profile{ID: id, Name: name, Permissions: domain.DecodePermissions(permissions)}
}
