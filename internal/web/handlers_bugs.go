package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleBugList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	filter := bugFilterFromQuery(r)

	bugs, err := s.svc.ListBugs(r.Context(), *p.User, project.ID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	members, err := s.svc.ListProjectMembers(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.BugsPage(p, view.BugsData{
		Project: project,
		Access:  access,
		Bugs:    bugs,
		Members: members,
		Filter:  filter,
	}))
}

// handleBugNew abre o formulário em branco ou pré-preenchido a partir de um
// caso que falhou (parâmetros execution e case).
func (s *Server) handleBugNew(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.CanEdit() {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	form := view.NewForm()
	form.Values["severity"] = string(domain.SeverityMedium)
	form.Values["status"] = string(domain.BugOpen)
	backURL := projectPath(project.ID) + "/bugs"

	executionID, _ := strconv.ParseInt(r.URL.Query().Get("execution"), 10, 64)
	caseID, _ := strconv.ParseInt(r.URL.Query().Get("case"), 10, 64)

	if executionID != 0 && caseID != 0 {
		draft, _, err := s.svc.BugDraftFromResult(r.Context(), *p.User, executionID, caseID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		form = bugFormFromInput(draft)

		execution, run, _, _, err := s.svc.GetExecution(r.Context(), *p.User, executionID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		backURL = executionCasePath(project.ID, run.ID, execution.ID, caseID)
	}

	members, err := s.svc.ListProjectMembers(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.BugFormPage(p, view.BugFormData{
		Project: project,
		Form:    form,
		Members: members,
		BackURL: backURL,
	}))
}

func (s *Server) handleBugCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	in, form := bugInputFromForm(r)

	bug, err := s.svc.CreateBug(r.Context(), *p.User, project.ID, in)
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderBugForm(w, r, p, project, form.WithValidation(err), nil)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "bugs.created")
	http.Redirect(w, r, bugPath(project.ID, bug.ID), http.StatusSeeOther)
}

func (s *Server) handleBugDetail(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	bugID, err := idParam(r, "bugID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	bug, access, err := s.svc.GetBug(r.Context(), *p.User, bugID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if bug.ProjectID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	data := view.BugDetailData{
		Project: project,
		Access:  access,
		Bug:     bug,
	}

	// Nome da run e número da execução, quando o bug veio de uma.
	if bug.ExecutionID != nil {
		if execution, run, _, _, err := s.svc.GetExecution(r.Context(), *p.User, *bug.ExecutionID); err == nil {
			data.RunName = run.Name
			data.ExecNum = execution.Number
		}
	}

	s.render(w, r, view.BugDetailPage(p, data))
}

func (s *Server) handleBugEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	bugID, err := idParam(r, "bugID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	bug, access, err := s.svc.GetBug(r.Context(), *p.User, bugID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.CanEdit() {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	form := view.FormFrom(map[string]string{
		"title":         bug.Title,
		"description":   bug.Description,
		"steps":         bug.Steps,
		"actual":        bug.Actual,
		"expected":      bug.Expected,
		"severity":      string(bug.Severity),
		"status":        string(bug.Status),
		"environment":   bug.Environment,
		"external_link": bug.ExternalLink,
		"assignee_id":   optionalID(bug.AssigneeID),
	})

	s.renderBugForm(w, r, p, project, form, &bug)
}

func (s *Server) handleBugUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	bugID, err := idParam(r, "bugID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	in, form := bugInputFromForm(r)

	if _, err := s.svc.UpdateBug(r.Context(), *p.User, bugID, in); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			current, _, getErr := s.svc.GetBug(r.Context(), *p.User, bugID)
			if getErr != nil {
				s.fail(w, r, getErr)
				return
			}
			s.renderBugForm(w, r, p, project, form.WithValidation(err), &current)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "bugs.updated")
	http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
}

func (s *Server) handleBugDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	bugID, err := idParam(r, "bugID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteBug(r.Context(), *p.User, bugID); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "bugs.deleted")
	http.Redirect(w, r, projectPath(project.ID)+"/bugs", http.StatusSeeOther)
}

func (s *Server) handleBugAttach(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	bugID, err := idParam(r, "bugID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.fail(w, r, err)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
		return
	}
	defer file.Close()

	if header.Size > files.MaxSize {
		s.setFlash(w, "error", "err.attachment_too_large")
		http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
		return
	}

	if _, err := s.svc.AttachToBug(r.Context(), *p.User, bugID, file, header.Filename, header.Header.Get("Content-Type")); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "exec.attached")
	http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
}

// handleBugReport mostra o relatório de bugs de uma execução, pronto para
// imprimir ou salvar em PDF.
func (s *Server) handleBugReport(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	executionID, err := idParam(r, "executionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	report, err := s.svc.BugReportFor(r.Context(), *p.User, executionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if report.Project.ID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	s.render(w, r, view.BugReportPage(p, view.BugReportData{
		Project:     report.Project,
		Run:         report.Run,
		Execution:   report.Execution,
		Bugs:        report.Bugs,
		Summary:     report.Summary,
		GeneratedAt: s.now().Format("02/01/2006 15:04"),
	}))
}

func (s *Server) renderBugForm(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, form view.Form, bug *domain.Bug) {
	members, err := s.svc.ListProjectMembers(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	backURL := projectPath(project.ID) + "/bugs"
	if bug != nil {
		backURL = bugPath(project.ID, bug.ID)
	}

	s.render(w, r, view.BugFormPage(p, view.BugFormData{
		Project: project,
		Form:    form,
		Members: members,
		Bug:     bug,
		BackURL: backURL,
	}))
}

func bugInputFromForm(r *http.Request) (service.BugInput, view.Form) {
	form := view.FormFrom(formValues(r,
		"title", "description", "steps", "actual", "expected",
		"severity", "status", "environment", "external_link", "assignee_id",
		"case_id", "execution_id",
	))

	assigneeID, _ := strconv.ParseInt(form.Value("assignee_id"), 10, 64)
	caseID, _ := strconv.ParseInt(form.Value("case_id"), 10, 64)
	executionID, _ := strconv.ParseInt(form.Value("execution_id"), 10, 64)

	return service.BugInput{
		Title:        form.Value("title"),
		Description:  form.Value("description"),
		Steps:        form.Value("steps"),
		Actual:       form.Value("actual"),
		Expected:     form.Value("expected"),
		Severity:     domain.Severity(form.Value("severity")),
		Status:       domain.BugStatus(form.Value("status")),
		Environment:  form.Value("environment"),
		ExternalLink: form.Value("external_link"),
		AssigneeID:   assigneeID,
		CaseID:       caseID,
		ExecutionID:  executionID,
	}, form
}

// bugFormFromInput preenche o formulário com o rascunho vindo de um caso que
// falhou.
func bugFormFromInput(in service.BugInput) view.Form {
	return view.FormFrom(map[string]string{
		"title":         in.Title,
		"description":   in.Description,
		"steps":         in.Steps,
		"actual":        in.Actual,
		"expected":      in.Expected,
		"severity":      string(in.Severity),
		"status":        string(in.Status),
		"environment":   in.Environment,
		"external_link": in.ExternalLink,
		"case_id":       strconv.FormatInt(in.CaseID, 10),
		"execution_id":  strconv.FormatInt(in.ExecutionID, 10),
	})
}

func bugFilterFromQuery(r *http.Request) domain.BugFilter {
	query := r.URL.Query()

	assigneeID, _ := strconv.ParseInt(query.Get("assignee"), 10, 64)
	executionID, _ := strconv.ParseInt(query.Get("execution"), 10, 64)

	filter := domain.BugFilter{
		AssigneeID:  assigneeID,
		ExecutionID: executionID,
		Query:       strings.TrimSpace(query.Get("q")),
	}

	if status := query.Get("status"); domain.ValidBugStatus(status) {
		filter.Status = domain.BugStatus(status)
	}
	if severity := query.Get("severity"); domain.ValidSeverity(severity) {
		filter.Severity = domain.Severity(severity)
	}

	return filter
}

func optionalID(id *int64) string {
	if id == nil {
		return "0"
	}
	return strconv.FormatInt(*id, 10)
}

func bugPath(projectID, bugID int64) string {
	return projectPath(projectID) + "/bugs/" + strconv.FormatInt(bugID, 10)
}
