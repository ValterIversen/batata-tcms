package web

import (
	"errors"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// bugsPerPage segue a lista de casos: o bastante para rolar sem paginar à toa.
const bugsPerPage = 100

func (s *Server) handleBugList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	filter := bugFilterFromQuery(r)

	pager := view.Pager{Page: 1, Size: bugsPerPage, Path: bugsPath(project.ID), Query: r.URL.Query()}
	if pager.Total, err = s.svc.CountBugs(r.Context(), *p.User, project.ID, filter); err != nil {
		s.fail(w, r, err)
		return
	}
	if page, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil {
		pager.Page = max(1, min(page, pager.Pages()))
	}
	filter.Limit = bugsPerPage
	filter.Offset = pager.First() - 1

	bugs, err := s.svc.ListBugs(r.Context(), *p.User, project.ID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	people, err := s.svc.BugAssignees(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	options, err := s.svc.BugFilterOptions(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.BugsPage(p, view.BugsData{
		Project:  project,
		Access:   access,
		Bugs:     bugs,
		Pager:    pager,
		People:   people,
		Filter:   filter,
		Tags:     options.Tags,
		Versions: options.Versions,
		Retest:   options.Retest,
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
	if !access.Can(domain.CreateBugs) {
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

	s.renderBugForm(w, r, p, project, access, form, nil, backURL)
}

func (s *Server) handleBugCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	in, form := bugInputFromForm(r)

	bug, err := s.svc.CreateBug(r.Context(), *p.User, project.ID, in)
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderBugForm(w, r, p, project, access, form.WithValidation(err), nil, projectPath(project.ID)+"/bugs")
			return
		}
		s.fail(w, r, err)
		return
	}

	// O bug já existe: uma evidência recusada vira aviso, e dá para anexar de
	// novo na tela dele.
	if err := s.attachFiles(r, *p.User, bug.ID, "files"); err != nil {
		s.flashValidationOrFail(w, r, err, bugPath(project.ID, bug.ID))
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
		CanEdit: access.CanEditBug(bug, p.User.ID),
		Moves:   access.BugMoves(bug, p.User.ID),
	}

	if bug.ExecutionID != nil {
		execution, run, _, _, err := s.svc.GetExecution(r.Context(), *p.User, *bug.ExecutionID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		data.Run, data.Execution = &run, &execution
	}
	if data.History, err = s.svc.BugHistory(r.Context(), *p.User, bug.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	if data.Docs, err = s.svc.DocsForTags(r.Context(), *p.User, project.ID, bug.Tags); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(data.Moves) > 0 {
		if data.Versions, err = s.svc.ListVersions(r.Context(), *p.User, project.ID); err != nil {
			s.fail(w, r, err)
			return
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
	if !access.CanEditBug(bug, p.User.ID) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	form := bugFormFromInput(service.InputFromBug(bug))
	s.renderBugForm(w, r, p, project, access, form, &bug, bugPath(project.ID, bug.ID))
}

// handleBugStatus leva o bug à próxima situação, com um clique.
func (s *Server) handleBugStatus(w http.ResponseWriter, r *http.Request) {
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

	status := domain.BugStatus(r.FormValue("status"))
	if _, err := s.svc.ChangeBugStatus(r.Context(), *p.User, bugID, status, r.FormValue("fixed_version"), r.FormValue("note")); err != nil {
		s.flashValidationOrFail(w, r, err, bugPath(project.ID, bugID))
		return
	}

	s.setFlash(w, "success", "bugs.updated")
	http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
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
			current, access, getErr := s.svc.GetBug(r.Context(), *p.User, bugID)
			if getErr != nil {
				s.fail(w, r, getErr)
				return
			}
			s.renderBugForm(w, r, p, project, access, form.WithValidation(err), &current, bugPath(project.ID, bugID))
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

	if err := s.attachFiles(r, *p.User, bugID, "file"); err != nil {
		s.flashValidationOrFail(w, r, err, bugPath(project.ID, bugID))
		return
	}

	s.setFlash(w, "success", "exec.attached")
	http.Redirect(w, r, bugPath(project.ID, bugID), http.StatusSeeOther)
}

// attachFiles guarda no bug todos os arquivos enviados em um campo.
func (s *Server) attachFiles(r *http.Request, user domain.User, bugID int64, field string) error {
	if r.MultipartForm == nil {
		return nil
	}
	for _, header := range r.MultipartForm.File[field] {
		if err := s.attachFile(r, user, bugID, header); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) attachFile(r *http.Request, user domain.User, bugID int64, header *multipart.FileHeader) error {
	file, err := header.Open()
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = s.svc.AttachToBug(r.Context(), user, bugID, file, header.Filename, header.Header.Get("Content-Type"))
	return err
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

func (s *Server) renderBugForm(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, access domain.Access, form view.Form, bug *domain.Bug, backURL string) {
	people, err := s.svc.BugAssignees(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	versions, err := s.svc.ListVersions(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	tags, err := s.svc.TagSuggestions(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.BugFormPage(p, view.BugFormData{
		Project:  project,
		Access:   access,
		Form:     form,
		People:   people,
		Bug:      bug,
		BackURL:  backURL,
		Versions: versions,
		Tags:     tags,
	}))
}

func bugInputFromForm(r *http.Request) (service.BugInput, view.Form) {
	form := view.FormFrom(formValues(r,
		"title", "description", "steps", "actual", "expected",
		"severity", "status", "environment", "external_link", "assignee_id",
		"case_id", "execution_id", "tags", "found_version", "fixed_version",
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
		FoundVersion: form.Value("found_version"),
		FixedVersion: form.Value("fixed_version"),
		Tags:         form.Value("tags"),
		AssigneeID:   assigneeID,
		CaseID:       caseID,
		ExecutionID:  executionID,
	}, form
}

// bugFormFromInput preenche o formulário com um bug gravado ou com o rascunho
// vindo de um caso que falhou.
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
		"found_version": in.FoundVersion,
		"fixed_version": in.FixedVersion,
		"tags":          in.Tags,
		"assignee_id":   strconv.FormatInt(in.AssigneeID, 10),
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
		Tag:         strings.TrimSpace(query.Get("tag")),
		Version:     strings.TrimSpace(query.Get("version")),
	}

	if status := query.Get("status"); domain.ValidBugStatus(status) {
		filter.Status = domain.BugStatus(status)
	}
	if severity := query.Get("severity"); domain.ValidSeverity(severity) {
		filter.Severity = domain.Severity(severity)
	}

	return filter
}

func bugsPath(projectID int64) string { return projectPath(projectID) + "/bugs" }

func bugPath(projectID, bugID int64) string {
	return projectPath(projectID) + "/bugs/" + strconv.FormatInt(bugID, 10)
}
