package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func projectPath(id int64) string { return "/projects/" + strconv.FormatInt(id, 10) }

func userPath(id int64) string { return "/users/" + strconv.FormatInt(id, 10) }

func (s *Server) handleUserList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	users, err := s.svc.ListUsers(r.Context(), *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	label, secret := s.oneshot.take(r.URL.Query().Get("tp"))

	s.render(w, r, view.UsersPage(p, users, secret, label))
}

func (s *Server) handleUserNew(w http.ResponseWriter, r *http.Request) {
	s.renderNewUser(w, r, s.page(w, r), view.NewForm())
}

func (s *Server) renderNewUser(w http.ResponseWriter, r *http.Request, p view.Page, form view.Form) {
	profiles, err := s.svc.ListProfiles(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.UserFormPage(p, form, nil, profiles))
}

func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name", "email", "locale", "project_id", "profile_id"))

	user, temp, err := s.svc.CreateUser(r.Context(), *p.User, service.CreateUserInput{
		Name:      form.Value("name"),
		Email:     form.Value("email"),
		Locale:    form.Value("locale"),
		ProjectID: form.ID("project_id"),
		ProfileID: form.ID("profile_id"),
	})
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderNewUser(w, r, p, form.WithValidation(err))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.redirectWithSecret(w, r, "/users", user.Name, temp, "users.created")
}

func (s *Server) handleUserEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "userID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	// Os próprios dados ficam em Minha conta, que sabe pedir a senha para trocar o
	// e-mail.
	if id == p.User.ID {
		http.Redirect(w, r, "/account", http.StatusSeeOther)
		return
	}

	user, err := s.svc.Store().GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(map[string]string{
		"name":   user.Name,
		"email":  user.Email,
		"locale": user.Locale,
	})

	s.render(w, r, view.UserFormPage(p, form, &user, nil))
}

func (s *Server) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "userID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	current, err := s.svc.Store().GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(formValues(r, "name", "email", "locale"))

	if _, err := s.svc.UpdateUser(r.Context(), *p.User, id, service.UserInput{
		Name:   form.Value("name"),
		Email:  form.Value("email"),
		Locale: form.Value("locale"),
		Theme:  current.Theme,
	}); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.UserFormPage(p, form.WithValidation(err), &current, nil))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "users.updated")
	http.Redirect(w, r, "/users", http.StatusSeeOther)
}

func (s *Server) handleUserSetActive(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "userID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	active := r.FormValue("active") == "true"

	if err := s.svc.SetUserActive(r.Context(), *p.User, id, active); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "users.updated")
	http.Redirect(w, r, "/users", http.StatusSeeOther)
}

func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "userID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteUser(r.Context(), *p.User, id); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "users.deleted")
	http.Redirect(w, r, "/users", http.StatusSeeOther)
}

func (s *Server) handleUserResetPassword(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "userID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	user, err := s.svc.Store().GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	temp, err := s.svc.ResetPassword(r.Context(), *p.User, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.redirectWithSecret(w, r, "/users", user.Name, temp, "users.updated")
}

// redirectWithSecret guarda a senha temporária para exibi-la uma única vez
// após o redirecionamento, sem colocá-la na URL.
func (s *Server) redirectWithSecret(w http.ResponseWriter, r *http.Request, path, label, secret, messageKey string) {
	token, err := s.oneshot.put(label, secret)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, path+"?tp="+token, http.StatusSeeOther)
}
