package web

import (
	"errors"
	"net/http"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleOrganizationForm(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	form := view.FormFrom(map[string]string{
		"name":            p.Org.Name,
		"color_primary":   p.Org.ColorPrimary,
		"color_secondary": p.Org.ColorSecondary,
		"color_accent":    p.Org.ColorAccent,
		"locale":          p.Org.DefaultLocale,
	})

	s.render(w, r, view.OrganizationPage(p, form))
}

func (s *Server) handleOrganizationSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxLogoBytes); err != nil {
		s.fail(w, r, err)
		return
	}

	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name", "color_primary", "color_secondary", "color_accent", "locale"))

	logo, mime, err := uploadedImage(r, "logo")
	if err != nil {
		form.Errors["logo"] = "err.logo_format"
		s.render(w, r, view.OrganizationPage(p, form))
		return
	}

	if _, err := s.svc.UpdateOrganization(r.Context(), *p.User, service.OrganizationInput{
		Name:           form.Value("name"),
		ColorPrimary:   form.Value("color_primary"),
		ColorSecondary: form.Value("color_secondary"),
		ColorAccent:    form.Value("color_accent"),
		Locale:         form.Value("locale"),
		Logo:           logo,
		LogoMime:       mime,
	}); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.OrganizationPage(p, form.WithValidation(err)))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "org.updated")
	http.Redirect(w, r, "/organization", http.StatusSeeOther)
}

func (s *Server) handleAccountForm(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	form := view.FormFrom(map[string]string{
		"name":   p.User.Name,
		"email":  p.User.Email,
		"locale": p.User.Locale,
		"theme":  p.User.Theme,
	})

	s.render(w, r, view.AccountPage(p, form))
}

func (s *Server) handleAccountSubmit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name", "email", "locale", "theme"))

	if _, err := s.svc.UpdateProfile(r.Context(), *p.User, p.User.ID,
		form.Value("name"), form.Value("email"), form.Value("locale"), form.Value("theme")); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.AccountPage(p, form.WithValidation(err)))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "account.updated")
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}
