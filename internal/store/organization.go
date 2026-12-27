package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// OrganizationExists indica se a instalação já passou pela configuração
// inicial. Enquanto for falso, o sistema mostra a tela de boas-vindas.
func (s *Store) OrganizationExists(ctx context.Context) (bool, error) {
	n, err := s.q.OrganizationExists(ctx)
	if err != nil {
		return false, translate(err)
	}
	return n > 0, nil
}

func (s *Store) GetOrganization(ctx context.Context) (domain.Organization, error) {
	row, err := s.q.GetOrganization(ctx)
	if err != nil {
		return domain.Organization{}, translate(err)
	}
	return orgFromRow(row), nil
}

// CreateOrganization grava o registro único da organização.
func (s *Store) CreateOrganization(ctx context.Context, org domain.Organization, logo []byte, logoMime string, now time.Time) (domain.Organization, error) {
	row, err := s.q.CreateOrganization(ctx, sqlcgen.CreateOrganizationParams{
		Name:           org.Name,
		Logo:           logo,
		LogoMime:       nullString(logoMime),
		ColorPrimary:   org.ColorPrimary,
		ColorSecondary: org.ColorSecondary,
		ColorAccent:    org.ColorAccent,
		DefaultLocale:  org.DefaultLocale,
		CreatedAt:      now.Unix(),
		UpdatedAt:      now.Unix(),
	})
	if err != nil {
		return domain.Organization{}, translate(err)
	}
	return orgFromRow(row), nil
}

func (s *Store) UpdateOrganization(ctx context.Context, org domain.Organization, now time.Time) (domain.Organization, error) {
	row, err := s.q.UpdateOrganization(ctx, sqlcgen.UpdateOrganizationParams{
		Name:           org.Name,
		ColorPrimary:   org.ColorPrimary,
		ColorSecondary: org.ColorSecondary,
		ColorAccent:    org.ColorAccent,
		DefaultLocale:  org.DefaultLocale,
		UpdatedAt:      now.Unix(),
	})
	if err != nil {
		return domain.Organization{}, translate(err)
	}
	return orgFromRow(row), nil
}

func (s *Store) UpdateOrganizationLogo(ctx context.Context, logo []byte, mime string, now time.Time) error {
	return translate(s.q.UpdateOrganizationLogo(ctx, sqlcgen.UpdateOrganizationLogoParams{
		Logo:      logo,
		LogoMime:  nullString(mime),
		UpdatedAt: now.Unix(),
	}))
}

func (s *Store) SetRequireTwoFactor(ctx context.Context, on bool, now time.Time) error {
	return translate(s.q.SetRequireTwoFactor(ctx, sqlcgen.SetRequireTwoFactorParams{
		RequireTwoFactor: boolToInt(on),
		UpdatedAt:        now.Unix(),
	}))
}

// TwoFactorInUse diz se alguma conta depende da confirmação em duas etapas.
func (s *Store) TwoFactorInUse(ctx context.Context) (bool, error) {
	inUse, err := s.q.TwoFactorInUse(ctx)
	return intToBool(inUse), translate(err)
}

// OrganizationLogo devolve os bytes da logo para serem servidos diretamente.
func (s *Store) OrganizationLogo(ctx context.Context) ([]byte, string, error) {
	row, err := s.q.GetOrganization(ctx)
	if err != nil {
		return nil, "", translate(err)
	}
	if len(row.Logo) == 0 {
		return nil, "", domain.ErrNotFound
	}
	return row.Logo, row.LogoMime.String, nil
}

func orgFromRow(row sqlcgen.Organization) domain.Organization {
	return domain.Organization{
		Name:             row.Name,
		HasLogo:          len(row.Logo) > 0,
		LogoMime:         row.LogoMime.String,
		ColorPrimary:     row.ColorPrimary,
		ColorSecondary:   row.ColorSecondary,
		ColorAccent:      row.ColorAccent,
		DefaultLocale:    row.DefaultLocale,
		RequireTwoFactor: intToBool(row.RequireTwoFactor),
		CreatedAt:        toTime(row.CreatedAt),
		UpdatedAt:        toTime(row.UpdatedAt),
	}
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
