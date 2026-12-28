package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// ErrAlreadySetup evita que alguém refaça a configuração inicial e crie um
// segundo Root depois que a instalação já está em uso.
var ErrAlreadySetup = errors.New("a organização já foi configurada")

// SetupInput são os dados da tela de boas-vindas.
type SetupInput struct {
	OrgName        string
	ColorPrimary   string
	ColorSecondary string
	ColorAccent    string
	Locale         string
	Logo           []byte
	LogoMime       string

	RootName     string
	RootEmail    string
	RootPassword string
}

// NeedsSetup indica se a instalação ainda não foi configurada.
func (s *Services) NeedsSetup(ctx context.Context) (bool, error) {
	exists, err := s.store.OrganizationExists(ctx)
	if err != nil {
		return false, err
	}
	return !exists, nil
}

// Setup cria a organização, o usuário Root e os perfis iniciais. Só funciona uma
// vez.
func (s *Services) Setup(ctx context.Context, in SetupInput) (domain.User, error) {
	needs, err := s.NeedsSetup(ctx)
	if err != nil {
		return domain.User{}, err
	}
	if !needs {
		return domain.User{}, ErrAlreadySetup
	}

	in.OrgName = strings.TrimSpace(in.OrgName)
	in.RootName = strings.TrimSpace(in.RootName)
	in.RootEmail = strings.TrimSpace(in.RootEmail)

	v := &domain.ValidationError{}
	if in.OrgName == "" {
		v.Add("org_name", "err.required")
	}
	if in.RootName == "" {
		v.Add("root_name", "err.required")
	}
	if !domain.ValidEmail(in.RootEmail) {
		v.Add("root_email", "err.email")
	}
	if !domain.ValidPassword(in.RootPassword) {
		v.Add("root_password", "err.password_min")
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
		return domain.User{}, err
	}

	hash, err := auth.HashPassword(in.RootPassword)
	if err != nil {
		return domain.User{}, err
	}

	now := s.now()

	if _, err := s.store.CreateOrganization(ctx, domain.Organization{
		Name:           in.OrgName,
		ColorPrimary:   in.ColorPrimary,
		ColorSecondary: in.ColorSecondary,
		ColorAccent:    in.ColorAccent,
		DefaultLocale:  in.Locale,
	}, in.Logo, in.LogoMime, now); err != nil {
		return domain.User{}, err
	}

	root, err := s.store.CreateUser(ctx, store.NewUser{
		Email:              in.RootEmail,
		Name:               in.RootName,
		PasswordHash:       hash,
		IsRoot:             true,
		MustChangePassword: false,
		Locale:             in.Locale,
		Theme:              "system",
	}, now)
	if err != nil {
		return domain.User{}, err
	}

	manager := "Gestor"
	if in.Locale == "en" {
		manager = "Manager"
	}
	for _, profile := range domain.InitialProfiles(manager) {
		if _, err := s.store.CreateProfile(ctx, profile.Name, profile.Permissions, now); err != nil {
			return domain.User{}, err
		}
	}

	return root, nil
}

func isSupportedImage(mime string) bool {
	switch mime {
	case "image/png", "image/jpeg", "image/svg+xml", "image/webp":
		return true
	}
	return false
}
