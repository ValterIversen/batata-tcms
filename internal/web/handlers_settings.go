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

	s.render(w, r, view.OrganizationPage(p, form, s.svc.CanSendCodes()))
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
		s.render(w, r, view.OrganizationPage(p, form, s.svc.CanSendCodes()))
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
			s.render(w, r, view.OrganizationPage(p, form.WithValidation(err), s.svc.CanSendCodes()))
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

	s.render(w, r, view.AccountPage(p, form, s.svc.CanSendCodes()))
}

func (s *Server) handleAccountSubmit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name", "email", "locale", "theme"))

	user, err := s.svc.UpdateUser(r.Context(), *p.User, p.User.ID, service.UserInput{
		Name:     form.Value("name"),
		Email:    form.Value("email"),
		Locale:   form.Value("locale"),
		Theme:    form.Value("theme"),
		Password: r.FormValue("current_password"),
	})
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.AccountPage(p, form.WithValidation(err), s.svc.CanSendCodes()))
			return
		}
		s.fail(w, r, err)
		return
	}

	// O e-mail mudou e a segunda etapa foi desligada: já começa a ligá-la de novo,
	// com um código para o endereço novo.
	if p.User.TwoFactor && !user.TwoFactor && s.svc.CanSendCodes() {
		s.startTwoFactor(w, r, user, "twofactor.new_email")
		return
	}

	s.setFlash(w, "success", "account.updated")
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}
