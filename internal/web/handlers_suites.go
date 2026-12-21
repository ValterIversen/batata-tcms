package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// projectFromRoute carrega o projeto da URL já validando o acesso.
func (s *Server) projectFromRoute(r *http.Request, user domain.User) (domain.Project, domain.Access, error) {
	id, err := idParam(r, "projectID")
	if err != nil {
		return domain.Project{}, domain.Access{}, domain.ErrNotFound
	}
	return s.svc.GetProject(r.Context(), user, id)
}

func (s *Server) handleSuiteCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	var parentID *int64
	if id, err := formID(r, "parent_id"); err == nil {
		parentID = &id
	}

	if _, err := s.svc.CreateSuite(r.Context(), *p.User, project.ID, parentID, r.FormValue("name")); err != nil {
		s.flashValidationOrFail(w, r, err, casesPath(project.ID))
		return
	}

	s.setFlash(w, "success", "suites.created")
	http.Redirect(w, r, casesPath(project.ID), http.StatusSeeOther)
}

func (s *Server) handleSuiteRename(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	suiteID, err := idParam(r, "suiteID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.RenameSuite(r.Context(), *p.User, suiteID, r.FormValue("name")); err != nil {
		s.flashValidationOrFail(w, r, err, casesPath(project.ID))
		return
	}

	s.setFlash(w, "success", "suites.renamed")
	http.Redirect(w, r, casesPath(project.ID), http.StatusSeeOther)
}

// handleSuiteMove atende o arrastar e soltar: suite_id = 0 significa raiz.
func (s *Server) handleSuiteMove(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	suiteID, err := idParam(r, "suiteID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	var parentID *int64
	if raw := r.FormValue("suite_id"); raw != "" && raw != "0" {
		id, convErr := strconv.ParseInt(raw, 10, 64)
		if convErr != nil {
			s.renderStatus(w, r, http.StatusBadRequest)
			return
		}
		parentID = &id
	}

	if err := s.svc.MoveSuite(r.Context(), *p.User, suiteID, parentID); err != nil {
		s.flashValidationOrFail(w, r, err, casesPath(project.ID))
		return
	}

	s.setFlash(w, "success", "suites.moved")
	s.redirectOrNoContent(w, r, casesPath(project.ID))
}

func (s *Server) handleSuiteArchive(w http.ResponseWriter, r *http.Request) {
	s.setSuiteArchived(w, r, true, "suites.archived_ok")
}

func (s *Server) handleSuiteRestore(w http.ResponseWriter, r *http.Request) {
	s.setSuiteArchived(w, r, false, "suites.restored_ok")
}

func (s *Server) setSuiteArchived(w http.ResponseWriter, r *http.Request, archived bool, messageKey string) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	suiteID, err := idParam(r, "suiteID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.SetSuiteArchived(r.Context(), *p.User, suiteID, archived); err != nil {
		s.flashValidationOrFail(w, r, err, casesPath(project.ID))
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, casesPath(project.ID), http.StatusSeeOther)
}

func (s *Server) handleSuiteDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	suiteID, err := idParam(r, "suiteID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteSuite(r.Context(), *p.User, suiteID); err != nil {
		s.flashValidationOrFail(w, r, err, casesPath(project.ID))
		return
	}

	s.setFlash(w, "success", "suites.deleted")
	http.Redirect(w, r, casesPath(project.ID), http.StatusSeeOther)
}

// --- Tipos de caso de teste ---

func (s *Server) handleCaseTypeList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	types, err := s.svc.ListCaseTypes(r.Context(), false)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.CaseTypesPage(p, types, view.NewForm()))
}

func (s *Server) handleCaseTypeCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name"))

	if _, err := s.svc.CreateCaseType(r.Context(), *p.User, form.Value("name")); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			types, listErr := s.svc.ListCaseTypes(r.Context(), false)
			if listErr != nil {
				s.fail(w, r, listErr)
				return
			}
			s.render(w, r, view.CaseTypesPage(p, types, form.WithValidation(err)))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "casetypes.created")
	http.Redirect(w, r, "/case-types", http.StatusSeeOther)
}

func (s *Server) handleCaseTypeUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "typeID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	active := r.FormValue("active") == "true"

	if _, err := s.svc.UpdateCaseType(r.Context(), *p.User, id, r.FormValue("name"), active); err != nil {
		s.flashValidationOrFail(w, r, err, "/case-types")
		return
	}

	s.setFlash(w, "success", "casetypes.updated")
	http.Redirect(w, r, "/case-types", http.StatusSeeOther)
}

// flashValidationOrFail transforma erros de validação em mensagem na tela de
// origem; o resto vira página de erro.
func (s *Server) flashValidationOrFail(w http.ResponseWriter, r *http.Request, err error, backTo string) {
	var verr *domain.ValidationError
	if errors.As(err, &verr) {
		s.setFlash(w, "error", firstErrorKey(verr))
		http.Redirect(w, r, backTo, http.StatusSeeOther)
		return
	}
	s.fail(w, r, err)
}

func casesPath(projectID int64) string { return projectPath(projectID) + "/cases" }
