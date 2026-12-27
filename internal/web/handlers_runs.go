package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleRunList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	includeArchived := r.URL.Query().Get("archived") == "1"

	runs, err := s.svc.ListRuns(r.Context(), *p.User, project.ID, includeArchived)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.RunsPage(p, view.RunsData{
		Project:         project,
		Access:          access,
		Runs:            runs,
		IncludeArchived: includeArchived,
	}))
}

func (s *Server) handleRunNew(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.RunTests) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	s.renderRunForm(w, r, p, project, view.NewForm(), nil, nil)
}

func (s *Server) handleRunCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(formValues(r, "name", "description", "environment", "build"))

	in := runInputFrom(r, form)

	run, err := s.svc.CreateRun(r.Context(), *p.User, project.ID, in)
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderRunForm(w, r, p, project, form.WithValidation(err), nil, in.AssigneeIDs)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "runs.created")
	http.Redirect(w, r, runPath(project.ID, run.ID), http.StatusSeeOther)
}

func (s *Server) handleRunDetail(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	runID, err := idParam(r, "runID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	run, cases, executions, access, err := s.svc.GetRun(r.Context(), *p.User, runID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if run.ProjectID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	data := view.RunDetailData{
		Project:    project,
		Access:     access,
		Run:        run,
		Cases:      cases,
		Executions: executions,
	}

	// As formas de montar o conjunto de casos só aparecem para quem edita.
	if access.Can(domain.RunTests) {
		options, err := s.svc.ReadyCasesForRun(r.Context(), *p.User, runID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if data.Picker, err = s.casePicker(r, *p.User, project, runPath(project.ID, runID)+"/cases", options); err != nil {
			s.fail(w, r, err)
			return
		}
		if data.Plans, err = s.svc.ListTestPlans(r.Context(), *p.User, project.ID, true); err != nil {
			s.fail(w, r, err)
			return
		}
		if data.Versions, err = s.svc.ListVersions(r.Context(), *p.User, project.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}

	s.render(w, r, view.RunDetailPage(p, data))
}

func (s *Server) handleRunEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	runID, err := idParam(r, "runID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	run, _, _, access, err := s.svc.GetRun(r.Context(), *p.User, runID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.RunTests) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	form := view.FormFrom(map[string]string{
		"name":        run.Name,
		"description": run.Description,
		"environment": run.Environment,
		"build":       run.Build,
	})

	assigned := make([]int64, 0, len(run.Assignees))
	for _, assignee := range run.Assignees {
		assigned = append(assigned, assignee.ID)
	}
	s.renderRunForm(w, r, p, project, form, &run, assigned)
}

func (s *Server) handleRunUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	runID, err := idParam(r, "runID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	form := view.FormFrom(formValues(r, "name", "description", "environment", "build"))

	in := runInputFrom(r, form)

	if _, err := s.svc.UpdateRun(r.Context(), *p.User, runID, in); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			current, _, _, _, getErr := s.svc.GetRun(r.Context(), *p.User, runID)
			if getErr != nil {
				s.fail(w, r, getErr)
				return
			}
			s.renderRunForm(w, r, p, project, form.WithValidation(err), &current, in.AssigneeIDs)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "runs.updated")
	http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
}

func (s *Server) handleRunArchive(w http.ResponseWriter, r *http.Request) {
	s.setRunArchived(w, r, true, "runs.archived_ok")
}

func (s *Server) handleRunRestore(w http.ResponseWriter, r *http.Request) {
	s.setRunArchived(w, r, false, "runs.restored_ok")
}

func (s *Server) setRunArchived(w http.ResponseWriter, r *http.Request, archived bool, messageKey string) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	runID, err := idParam(r, "runID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.SetRunArchived(r.Context(), *p.User, runID, archived); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
}

func (s *Server) handleRunDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	runID, err := idParam(r, "runID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteRun(r.Context(), *p.User, runID); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "runs.deleted")
	http.Redirect(w, r, projectPath(project.ID)+"/runs", http.StatusSeeOther)
}

func (s *Server) handleRunAddCase(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, ok := s.runFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	caseID, err := formID(r, "case_id")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
		return
	}

	versionID, _ := strconv.ParseInt(r.FormValue("version_id"), 10, 64)

	if err := s.svc.AddCaseToRun(r.Context(), *p.User, runID, caseID, versionID); err != nil {
		if errors.Is(err, service.ErrCaseNotReady) {
			s.setFlash(w, "error", "err.case_not_ready")
			http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "runs.case_added")
	http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
}

func (s *Server) handleRunRemoveCase(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, ok := s.runFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.RemoveCaseFromRun(r.Context(), *p.User, runID, caseID); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "runs.case_removed")
	http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
}

// handleRunAddPlan traz todos os casos de um plano de uma vez.
func (s *Server) handleRunAddPlan(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, ok := s.runFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	planID, err := formID(r, "plan_id")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
		return
	}

	added, err := s.svc.AddPlanToRun(r.Context(), *p.User, runID, planID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlashArgs(w, "success", "runs.cases_added", added)
	http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
}

// handleRunAddFilter traz todos os casos que combinam com o filtro.
func (s *Server) handleRunAddFilter(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, ok := s.runFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	added, err := s.svc.AddCasesToRun(r.Context(), *p.User, runID, caseFilterFromForm(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.flashAdded(w, added)
	http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
}

// renderRunForm mostra o formulário com quem pode executar.
func (s *Server) renderRunForm(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, form view.Form, run *domain.Run, assigned []int64) {
	people, err := s.svc.CaseAssignees(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	versions, err := s.svc.ListVersions(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	data := view.RunFormData{
		Versions:   versions,
		Project:    project,
		Form:       form,
		Run:        run,
		Candidates: people,
		Assigned:   make(map[int64]bool, len(assigned)),
	}
	for _, id := range assigned {
		data.Assigned[id] = true
	}
	s.render(w, r, view.RunFormPage(p, data))
}

// runFromRoute lê o projeto e a run da URL, já validando o acesso.
func (s *Server) runFromRoute(w http.ResponseWriter, r *http.Request, user domain.User) (domain.Project, int64, bool) {
	project, _, err := s.projectFromRoute(r, user)
	if err != nil {
		s.fail(w, r, err)
		return domain.Project{}, 0, false
	}

	runID, err := idParam(r, "runID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return domain.Project{}, 0, false
	}

	return project, runID, true
}

func runInputFrom(r *http.Request, form view.Form) service.RunInput {
	return service.RunInput{
		Name:        form.Value("name"),
		Description: form.Value("description"),
		Environment: form.Value("environment"),
		Build:       form.Value("build"),
		AssigneeIDs: formIDs(r, "assignee_ids"),
	}
}

func runPath(projectID, runID int64) string {
	return projectPath(projectID) + "/runs/" + strconv.FormatInt(runID, 10)
}
