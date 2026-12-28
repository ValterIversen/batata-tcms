package web

import (
	"errors"
	"net/http"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleAccountList(w http.ResponseWriter, r *http.Request) {
	s.renderAccounts(w, r, s.page(w, r), view.NewForm(), 0)
}

func (s *Server) handleAccountCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	in, form := accountInputFromForm(r)
	_, err = s.svc.CreateTestAccount(r.Context(), *p.User, project.ID, in)
	s.finishAccount(w, r, p, project, err, form, 0)
}

func (s *Server) handleAccountUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	accountID, err := idParam(r, "accountID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	in, form := accountInputFromForm(r)
	_, err = s.svc.UpdateTestAccount(r.Context(), *p.User, project.ID, accountID, in)
	s.finishAccount(w, r, p, project, err, form, accountID)
}

func (s *Server) handleAccountDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	accountID, err := idParam(r, "accountID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteTestAccount(r.Context(), *p.User, project.ID, accountID); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "accounts.deleted")
	http.Redirect(w, r, projectPath(project.ID)+"/accounts", http.StatusSeeOther)
}

// finishAccount volta para a lista, ou reabre o formulário com o erro.
func (s *Server) finishAccount(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, err error, form view.Form, accountID int64) {
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderAccounts(w, r, p, form.WithValidation(err), accountID)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "accounts.saved")
	http.Redirect(w, r, projectPath(project.ID)+"/accounts", http.StatusSeeOther)
}

func (s *Server) renderAccounts(w http.ResponseWriter, r *http.Request, p view.Page, form view.Form, editing int64) {
	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	accounts, err := s.svc.ListTestAccounts(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.AccountsPage(p, view.AccountsData{
		Project:   project,
		Access:    access,
		Accounts:  accounts,
		Form:      form,
		EditingID: editing,
	}))
}

func accountInputFromForm(r *http.Request) (service.AccountInput, view.Form) {
	form := view.FormFrom(formValues(r, "name", "login", "environment", "notes"))
	// A senha não passa por TrimSpace: espaço pode fazer parte dela.
	form.Values["password"] = r.FormValue("password")

	return service.AccountInput{
		Name:        form.Value("name"),
		Login:       form.Value("login"),
		Password:    form.Value("password"),
		Environment: form.Value("environment"),
		Notes:       form.Value("notes"),
	}, form
}
