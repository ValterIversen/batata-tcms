package service

import (
	"context"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

func (s *Services) GetOrganization(ctx context.Context) (domain.Organization, error) {
	return s.store.GetOrganization(ctx)
}

func (s *Services) OrganizationLogo(ctx context.Context) ([]byte, string, error) {
	return s.store.OrganizationLogo(ctx)
}

// OrganizationInput são os campos editáveis da organização.
type OrganizationInput struct {
	Name           string
	ColorPrimary   string
	ColorSecondary string
	ColorAccent    string
	Locale         string
	Logo           []byte
	LogoMime       string
}

// UpdateOrganization altera nome, paleta, idioma padrão e logo. Só o Root.
func (s *Services) UpdateOrganization(ctx context.Context, actor domain.User, in OrganizationInput) (domain.Organization, error) {
	if !actor.IsRoot {
		return domain.Organization{}, domain.ErrForbidden
	}

	in.Name = strings.TrimSpace(in.Name)

	v := &domain.ValidationError{}
	if in.Name == "" {
		v.Add("name", "err.required")
	}
	for field, color := range map[string]string{
		"color_primary":   in.ColorPrimary,
		"color_secondary": in.ColorSecondary,
		"color_accent":    in.ColorAccent,
	} {
		if !domain.ValidHexColor(color) {
			v.Add(field, "err.color")
		}
	}
	if !domain.ValidLocale(in.Locale) {
		in.Locale = "pt-BR"
	}
	if len(in.Logo) > 0 && !isSupportedImage(in.LogoMime) {
		v.Add("logo", "err.logo_format")
	}
	if err := v.OrNil(); err != nil {
		return domain.Organization{}, err
	}

	now := s.now()
	org, err := s.store.UpdateOrganization(ctx, domain.Organization{
		Name:           in.Name,
		ColorPrimary:   in.ColorPrimary,
		ColorSecondary: in.ColorSecondary,
		ColorAccent:    in.ColorAccent,
		DefaultLocale:  in.Locale,
	}, now)
	if err != nil {
		return domain.Organization{}, err
	}

	// A logo só é substituída quando um arquivo novo é enviado.
	if len(in.Logo) > 0 {
		if err := s.store.UpdateOrganizationLogo(ctx, in.Logo, in.LogoMime, now); err != nil {
			return domain.Organization{}, err
		}
		org.HasLogo = true
		org.LogoMime = in.LogoMime
	}

	return org, nil
}
