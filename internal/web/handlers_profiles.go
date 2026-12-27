package web

import (
	"errors"
	"net/http"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleProfileList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	profiles, err := s.svc.ListProfiles(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.ProfilesPage(p, profiles))
}

func (s *Server) handleProfileNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, view.ProfileFormPage(s.page(w, r), view.NewForm(), domain.Profile{}))
}

func (s *Server) handleProfileCreate(w http.ResponseWriter, r *http.Request) {
	s.saveProfile(w, r, domain.Profile{}, "profiles.created")
}

func (s *Server) handleProfileEdit(w http.ResponseWriter, r *http.Request) {
	profile, ok := s.profileFromRoute(w, r)
	if !ok {
		return
	}
	form := view.FormFrom(map[string]string{"name": profile.Name})
	s.render(w, r, view.ProfileFormPage(s.page(w, r), form, profile))
}

func (s *Server) handleProfileUpdate(w http.ResponseWriter, r *http.Request) {
	if profile, ok := s.profileFromRoute(w, r); ok {
		s.saveProfile(w, r, profile, "profiles.updated")
	}
}

// saveProfile grava o que veio do formulário. Se algo estiver errado, ele volta
// com o nome e as permissões que a pessoa marcou.
func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request, profile domain.Profile, messageKey string) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name"))
	permissions := r.Form["permissions"]

	if _, err := s.svc.SaveProfile(r.Context(), *p.User, profile.ID, form.Value("name"), permissions); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			profile.Permissions = domain.NormalizePermissions(permissions)
			s.render(w, r, view.ProfileFormPage(p, form.WithValidation(err), profile))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, "/profiles", http.StatusSeeOther)
}

func (s *Server) handleProfileDelete(w http.ResponseWriter, r *http.Request) {
	profile, ok := s.profileFromRoute(w, r)
	if !ok {
		return
	}
	p := s.page(w, r)

	if err := s.svc.DeleteProfile(r.Context(), *p.User, profile.ID); err != nil {
		s.flashValidationOrFail(w, r, err, "/profiles")
		return
	}

	s.setFlash(w, "success", "profiles.deleted")
	http.Redirect(w, r, "/profiles", http.StatusSeeOther)
}

// profileFromRoute carrega o perfil do endereço. Quando devolve falso, a resposta
// de erro já foi escrita.
func (s *Server) profileFromRoute(w http.ResponseWriter, r *http.Request) (domain.Profile, bool) {
	id, err := idParam(r, "profileID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return domain.Profile{}, false
	}

	profile, err := s.svc.GetProfile(r.Context(), *auth.UserFrom(r.Context()), id)
	if err != nil {
		s.fail(w, r, err)
		return domain.Profile{}, false
	}
	return profile, true
}
