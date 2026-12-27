package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handlePlanList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	includeInactive := r.URL.Query().Get("inactive") == "1"

	plans, err := s.svc.ListTestPlans(r.Context(), *p.User, project.ID, !includeInactive)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.PlansPage(p, view.PlansData{
		Project:        project,
		Access:         access,
		Plans:          plans,
		IncludeInative: includeInactive,
		Form:           view.NewForm(),
	}))
}

func (s *Server) handlePlanNew(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.CreatePlans) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	s.render(w, r, view.PlanFormPage(p, project, view.NewForm(), nil))
}

func (s *Server) handlePlanCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(formValues(r, "name", "description"))

	plan, err := s.svc.CreateTestPlan(r.Context(), *p.User, project.ID, form.Value("name"), form.Value("description"))
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.PlanFormPage(p, project, form.WithValidation(err), nil))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "plans.created")
	http.Redirect(w, r, planPath(project.ID, plan.ID), http.StatusSeeOther)
}

func (s *Server) handlePlanDetail(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	plan, items, access, err := s.svc.GetTestPlan(r.Context(), *p.User, planID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Impede abrir o plano de outro projeto pela URL.
	if plan.ProjectID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	data := view.PlanDetailData{
		Project: project,
		Access:  access,
		Plan:    plan,
		Items:   items,
		CanEdit: access.CanEditPlan(plan, p.User.ID),
	}

	if data.CanEdit {
		options, err := s.svc.ReadyCasesForPlan(r.Context(), *p.User, planID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if data.Picker, err = s.casePicker(r, *p.User, project, planPath(project.ID, planID)+"/cases", options); err != nil {
			s.fail(w, r, err)
			return
		}
	}

	s.render(w, r, view.PlanDetailPage(p, data))
}

func (s *Server) handlePlanEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	plan, _, access, err := s.svc.GetTestPlan(r.Context(), *p.User, planID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.CanEditPlan(plan, p.User.ID) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	form := view.FormFrom(map[string]string{
		"name":        plan.Name,
		"description": plan.Description,
		"active":      boolValue(plan.Active),
	})

	s.render(w, r, view.PlanFormPage(p, project, form, &plan))
}

func (s *Server) handlePlanUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	form := view.FormFrom(formValues(r, "name", "description"))
	active := r.FormValue("active") == "true"
	form.Values["active"] = boolValue(active)

	if _, err := s.svc.UpdateTestPlan(r.Context(), *p.User, planID, form.Value("name"), form.Value("description"), active); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			current, _, _, getErr := s.svc.GetTestPlan(r.Context(), *p.User, planID)
			if getErr != nil {
				s.fail(w, r, getErr)
				return
			}
			s.render(w, r, view.PlanFormPage(p, project, form.WithValidation(err), &current))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "plans.updated")
	http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
}

func (s *Server) handlePlanDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteTestPlan(r.Context(), *p.User, planID); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "plans.deleted")
	http.Redirect(w, r, projectPath(project.ID)+"/plans", http.StatusSeeOther)
}

// casePicker junta os casos disponíveis com as opções do filtro.
func (s *Server) casePicker(r *http.Request, user domain.User, project domain.Project, action string, options service.CaseOptions) (view.CasePicker, error) {
	picker := view.CasePicker{Project: project, Action: action, Cases: options.Cases, Total: options.Total}

	var err error
	if picker.Suites, err = s.svc.ListSuitesFlat(r.Context(), user, project.ID); err != nil {
		return picker, err
	}
	if picker.Tags, err = s.svc.ListProjectTags(r.Context(), user, project.ID); err != nil {
		return picker, err
	}
	picker.Types, err = s.svc.ListCaseTypes(r.Context(), true)
	return picker, err
}

// flashAdded avisa quantos casos entraram pelo filtro.
func (s *Server) flashAdded(w http.ResponseWriter, added int) {
	if added == 0 {
		s.setFlash(w, "error", "picker.none")
		return
	}
	s.setFlashArgs(w, "success", "runs.cases_added", added)
}

// handlePlanAddFilter traz todos os casos que combinam com o filtro.
func (s *Server) handlePlanAddFilter(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	added, err := s.svc.AddCasesToPlan(r.Context(), *p.User, planID, caseFilterFromForm(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.flashAdded(w, added)
	http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
}

func (s *Server) handlePlanAddCase(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	caseID, err := formID(r, "case_id")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
		return
	}

	// A versão é opcional: sem ela, o serviço fixa a última pronta.
	versionID, _ := strconv.ParseInt(r.FormValue("version_id"), 10, 64)

	if err := s.svc.AddCaseToPlan(r.Context(), *p.User, planID, caseID, versionID); err != nil {
		if errors.Is(err, service.ErrCaseNotReady) {
			s.setFlash(w, "error", "err.case_not_ready")
			http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "plans.case_added")
	http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
}

func (s *Server) handlePlanRemoveCase(w http.ResponseWriter, r *http.Request) {
	s.planCaseAction(w, r, "plans.case_removed", func(user domain.User, planID, caseID int64, r *http.Request) error {
		return s.svc.RemoveCaseFromPlan(r.Context(), user, planID, caseID)
	})
}

func (s *Server) handlePlanSyncCase(w http.ResponseWriter, r *http.Request) {
	s.planCaseAction(w, r, "plans.synced", func(user domain.User, planID, caseID int64, r *http.Request) error {
		return s.svc.SyncPlanItem(r.Context(), user, planID, caseID)
	})
}

func (s *Server) planCaseAction(w http.ResponseWriter, r *http.Request, messageKey string, action func(domain.User, int64, int64, *http.Request) error) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	planID, err := idParam(r, "planID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := action(*p.User, planID, caseID, r); err != nil {
		if errors.Is(err, service.ErrCaseNotReady) {
			s.setFlash(w, "error", "err.case_not_ready")
			http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, planPath(project.ID, planID), http.StatusSeeOther)
}

func planPath(projectID, planID int64) string {
	return projectPath(projectID) + "/plans/" + strconv.FormatInt(planID, 10)
}
