package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

const casesPerPage = 100

// handleCaseList é a tela principal: árvore de suítes, filtros e casos.
func (s *Server) handleCaseList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	filter := caseFilterFromQuery(r)

	data := view.CasesData{
		Project: project,
		Access:  access,
		Filter:  filter,
		Form:    view.NewForm(),
	}

	if data.Tree, err = s.svc.SuiteTree(r.Context(), *p.User, project.ID, filter.IncludeArchived); err != nil {
		s.fail(w, r, err)
		return
	}
	data.Suites = domain.ActiveSuites(data.Tree)
	data.OpenSuites = domain.SuiteAncestors(data.Tree, filter.SuiteID)

	data.Pager = view.Pager{Page: 1, Size: casesPerPage, Path: casesPath(project.ID), Query: r.URL.Query()}
	filter.Limit = casesPerPage
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page <= 1 {
		// Na primeira página a lista vem antes: quando tudo cabe nela, como numa
		// busca com poucos resultados, o total é o tamanho dela e a contagem,
		// que percorre o projeto inteiro, fica de fora.
		if data.Cases, err = s.svc.ListCases(r.Context(), *p.User, project.ID, filter); err != nil {
			s.fail(w, r, err)
			return
		}
		data.Pager.Total = len(data.Cases)
		if len(data.Cases) == casesPerPage {
			if data.Pager.Total, err = s.svc.CountCases(r.Context(), *p.User, project.ID, filter); err != nil {
				s.fail(w, r, err)
				return
			}
		}
	} else {
		if data.Pager.Total, err = s.svc.CountCases(r.Context(), *p.User, project.ID, filter); err != nil {
			s.fail(w, r, err)
			return
		}
		// Uma página além do fim, comum depois de arquivar ou mover, volta à última.
		data.Pager.Page = max(1, min(page, data.Pager.Pages()))
		filter.Offset = data.Pager.First() - 1
		if data.Cases, err = s.svc.ListCases(r.Context(), *p.User, project.ID, filter); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if data.Types, err = s.svc.ListCaseTypes(r.Context(), false); err != nil {
		s.fail(w, r, err)
		return
	}
	if data.Tags, err = s.svc.ListProjectTags(r.Context(), *p.User, project.ID); err != nil {
		s.fail(w, r, err)
		return
	}

	// O total geral alimenta o contador do item "todas as suítes".
	if data.TotalCase, err = s.svc.CountCases(r.Context(), *p.User, project.ID, domain.CaseFilter{
		IncludeArchived: filter.IncludeArchived,
	}); err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.CasesPage(p, data))
}

func (s *Server) handleCaseNew(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.ManageCases) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	data, err := s.caseFormData(r, *p.User, project)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	if len(data.Suites) == 0 {
		// Sem suíte não há onde guardar o caso.
		s.setFlash(w, "error", "suites.empty_hint")
		http.Redirect(w, r, projectPath(project.ID)+"/cases", http.StatusSeeOther)
		return
	}

	data.Form.Values["priority"] = string(domain.PriorityMedium)
	data.Form.Values["suite_id"] = strconv.FormatInt(suiteParam(r, data.Suites[0].Suite.ID), 10)
	// Quem vem de uma regra sem caso já chega com a tag dela.
	data.Form.Values["tags"] = strings.Join(domain.NormalizeTags(r.URL.Query().Get("tags")), ", ")

	s.render(w, r, view.CaseFormPage(p, data))
}

func (s *Server) handleCaseCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	in, form := caseInputFromForm(r)

	suiteID, err := formID(r, "suite_id")
	if err != nil {
		form.Errors["suite_id"] = "err.required"
		s.renderCaseForm(w, r, p, project, form, in.Steps, nil, nil)
		return
	}

	testCase, _, err := s.svc.CreateCase(r.Context(), *p.User, project.ID, suiteID, in)
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderCaseForm(w, r, p, project, form.WithValidation(err), in.Steps, nil, nil)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "cases.created")
	http.Redirect(w, r, casePath(project.ID, testCase.ID), http.StatusSeeOther)
}

func (s *Server) handleCaseDetail(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	versionID, _ := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)

	testCase, version, history, err := s.svc.GetCase(r.Context(), *p.User, caseID, versionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Impede abrir um caso de outro projeto pela URL.
	if testCase.ProjectID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	suites, err := s.svc.ListSuitesFlat(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	related, err := s.svc.DocsForTags(r.Context(), *p.User, project.ID, version.Tags)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.CaseDetailPage(p, view.CaseDetailData{
		Project:   project,
		Access:    access,
		Case:      testCase,
		Version:   version,
		History:   history,
		SuiteName: suiteName(suites, testCase.SuiteID),
		Suites:    suites,
		Docs:      related,
	}))
}

func (s *Server) handleCaseEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.ManageCases) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	versionID, err := idParam(r, "versionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	testCase, version, _, err := s.svc.GetCase(r.Context(), *p.User, caseID, versionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// Versão congelada não abre no editor.
	if !version.Status.Editable() {
		s.setFlash(w, "error", "err.version_locked")
		http.Redirect(w, r, casePath(project.ID, caseID), http.StatusSeeOther)
		return
	}

	data, err := s.caseFormData(r, *p.User, project)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	data.Case = &testCase
	data.Version = &version
	data.Steps = version.Steps
	data.Form = view.FormFrom(map[string]string{
		"title":         version.Title,
		"description":   version.Description,
		"preconditions": version.Preconditions,
		"test_data":     version.TestData,
		"priority":      string(version.Priority),
		"suite_id":      strconv.FormatInt(testCase.SuiteID, 10),
		"type_id":       typeIDValue(version.TypeID),
		"tags":          strings.Join(version.Tags, ", "),
		"automated":     boolValue(version.Automated),
	})
	for _, account := range version.Accounts {
		data.Chosen[account.ID] = true
	}

	s.render(w, r, view.CaseFormPage(p, data))
}

func (s *Server) handleCaseUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	versionID, err := idParam(r, "versionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	in, form := caseInputFromForm(r)

	if _, err := s.svc.UpdateCaseVersion(r.Context(), *p.User, caseID, versionID, in); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			testCase, version, _, getErr := s.svc.GetCase(r.Context(), *p.User, caseID, versionID)
			if getErr != nil {
				s.fail(w, r, getErr)
				return
			}
			s.renderCaseForm(w, r, p, project, form.WithValidation(err), in.Steps, &testCase, &version)
			return
		}
		if errors.Is(err, service.ErrVersionLocked) {
			s.setFlash(w, "error", "err.version_locked")
			http.Redirect(w, r, casePath(project.ID, caseID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	// Mover de suíte é opcional e vem junto do formulário.
	if suiteID, err := formID(r, "suite_id"); err == nil {
		if err := s.svc.MoveCase(r.Context(), *p.User, caseID, suiteID); err != nil {
			s.fail(w, r, err)
			return
		}
	}

	s.setFlash(w, "success", "cases.updated")
	http.Redirect(w, r, casePath(project.ID, caseID), http.StatusSeeOther)
}

func (s *Server) handleCaseMarkReady(w http.ResponseWriter, r *http.Request) {
	s.caseVersionAction(w, r, "cases.ready_ok", func(user domain.User, caseID, versionID int64, r *http.Request) error {
		return s.svc.MarkVersionReady(r.Context(), user, caseID, versionID)
	})
}

// handleCaseDocsChecked tira o aviso de mudança no sistema: alguém conferiu e o
// caso continua certo.
func (s *Server) handleCaseDocsChecked(w http.ResponseWriter, r *http.Request) {
	s.caseVersionAction(w, r, "cases.docs_checked_ok", func(user domain.User, caseID, versionID int64, r *http.Request) error {
		return s.svc.ConfirmCaseDocs(r.Context(), user, caseID, versionID)
	})
}

func (s *Server) handleCaseNewDraft(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	versionID, err := idParam(r, "versionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	draft, err := s.svc.NewDraftFrom(r.Context(), *p.User, caseID, versionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// Já abre o rascunho no editor: é o que a pessoa quer em seguida.
	s.setFlash(w, "success", "cases.draft_created")
	http.Redirect(w, r, casePath(project.ID, caseID)+"/versions/"+strconv.FormatInt(draft.ID, 10)+"/edit", http.StatusSeeOther)
}

func (s *Server) handleCaseDuplicate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	created, err := s.svc.DuplicateCase(r.Context(), *p.User, caseID)
	if err != nil {
		s.flashValidationOrFail(w, r, err, casePath(project.ID, caseID))
		return
	}

	s.setFlash(w, "success", "cases.duplicated")
	http.Redirect(w, r, casePath(project.ID, created.ID), http.StatusSeeOther)
}

func (s *Server) handleCaseMove(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	suiteID, err := formID(r, "suite_id")
	if err != nil {
		s.renderStatus(w, r, http.StatusBadRequest)
		return
	}

	if err := s.svc.MoveCase(r.Context(), *p.User, caseID, suiteID); err != nil {
		s.flashValidationOrFail(w, r, err, casePath(project.ID, caseID))
		return
	}

	s.setFlash(w, "success", "cases.moved")
	s.redirectOrNoContent(w, r, casePath(project.ID, caseID))
}

func (s *Server) handleCaseArchive(w http.ResponseWriter, r *http.Request) {
	s.setCaseArchived(w, r, true, "cases.archived_ok")
}

func (s *Server) handleCaseRestore(w http.ResponseWriter, r *http.Request) {
	s.setCaseArchived(w, r, false, "cases.restored_ok")
}

func (s *Server) setCaseArchived(w http.ResponseWriter, r *http.Request, archived bool, messageKey string) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.SetCaseArchived(r.Context(), *p.User, caseID, archived); err != nil {
		s.flashValidationOrFail(w, r, err, casePath(project.ID, caseID))
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, casePath(project.ID, caseID), http.StatusSeeOther)
}

func (s *Server) handleCaseDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteCase(r.Context(), *p.User, caseID); err != nil {
		s.flashValidationOrFail(w, r, err, casePath(project.ID, caseID))
		return
	}

	s.setFlash(w, "success", "cases.deleted")
	http.Redirect(w, r, projectPath(project.ID)+"/cases", http.StatusSeeOther)
}

// caseVersionAction executa uma ação sobre a versão e volta para o caso.
func (s *Server) caseVersionAction(w http.ResponseWriter, r *http.Request, messageKey string, action func(domain.User, int64, int64, *http.Request) error) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	versionID, err := idParam(r, "versionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := action(*p.User, caseID, versionID, r); err != nil {
		if errors.Is(err, service.ErrVersionLocked) {
			s.setFlash(w, "error", "err.version_locked")
			http.Redirect(w, r, casePath(project.ID, caseID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, casePath(project.ID, caseID), http.StatusSeeOther)
}

// caseFormData prepara as listas de suítes e tipos usadas no formulário.
func (s *Server) caseFormData(r *http.Request, user domain.User, project domain.Project) (view.CaseFormData, error) {
	suites, err := s.svc.ListSuitesFlat(r.Context(), user, project.ID)
	if err != nil {
		return view.CaseFormData{}, err
	}

	types, err := s.svc.ListCaseTypes(r.Context(), true)
	if err != nil {
		return view.CaseFormData{}, err
	}

	accounts, err := s.svc.ListTestAccounts(r.Context(), user, project.ID)
	if err != nil {
		return view.CaseFormData{}, err
	}

	tags, err := s.svc.TagSuggestions(r.Context(), user, project.ID)
	if err != nil {
		return view.CaseFormData{}, err
	}

	return view.CaseFormData{
		Project:  project,
		Tags:     tags,
		Suites:   suites,
		Types:    types,
		Accounts: accounts,
		Chosen:   map[int64]bool{},
		Form:     view.NewForm(),
	}, nil
}

func (s *Server) renderCaseForm(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, form view.Form, steps []domain.Step, testCase *domain.TestCase, version *domain.CaseVersion) {
	data, err := s.caseFormData(r, *p.User, project)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	data.Form = form
	data.Steps = steps
	data.Case = testCase
	data.Version = version
	for _, id := range formIDs(r, "account_ids") {
		data.Chosen[id] = true
	}

	s.render(w, r, view.CaseFormPage(p, data))
}

// caseInputFromForm lê o formulário do caso, incluindo os passos dinâmicos.
func caseInputFromForm(r *http.Request) (service.CaseInput, view.Form) {
	form := view.FormFrom(formValues(r, "title", "description", "preconditions", "test_data", "priority", "tags", "suite_id", "type_id"))
	form.Values["automated"] = boolValue(r.FormValue("automated") == "true")

	typeID, _ := strconv.ParseInt(r.FormValue("type_id"), 10, 64)

	actions := r.Form["step_action"]
	expected := r.Form["step_expected"]

	steps := make([]domain.Step, 0, len(actions))
	for i, action := range actions {
		step := domain.Step{Position: i, Action: action}
		if i < len(expected) {
			step.Expected = expected[i]
		}
		steps = append(steps, step)
	}

	return service.CaseInput{
		Title:         form.Value("title"),
		Description:   form.Value("description"),
		Preconditions: form.Value("preconditions"),
		TestData:      form.Value("test_data"),
		AccountIDs:    formIDs(r, "account_ids"),
		Priority:      domain.Priority(form.Value("priority")),
		TypeID:        typeID,
		Automated:     r.FormValue("automated") == "true",
		Tags:          form.Value("tags"),
		Steps:         steps,
	}, form
}

func caseFilterFromQuery(r *http.Request) domain.CaseFilter {
	return caseFilterFrom(r.URL.Query())
}

// handleCaseBulk aplica uma ação aos casos marcados na lista.
func (s *Server) handleCaseBulk(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	ids := formIDs(r, "case_ids")
	done := 0
	switch r.FormValue("action") {
	case "move":
		suiteID, idErr := formID(r, "suite_id")
		if idErr != nil {
			s.renderStatus(w, r, http.StatusBadRequest)
			return
		}
		done, err = s.svc.MoveCases(r.Context(), *p.User, ids, suiteID)
	case "ready":
		done, err = s.svc.MarkCasesReady(r.Context(), *p.User, ids)
	case "archive":
		done, err = s.svc.ArchiveCases(r.Context(), *p.User, ids)
	default:
		s.renderStatus(w, r, http.StatusBadRequest)
		return
	}
	if err != nil {
		s.flashValidationOrFail(w, r, err, casesPath(project.ID))
		return
	}

	if done == 0 {
		s.setFlash(w, "error", "cases.bulk_none")
	} else {
		s.setFlashArgs(w, "success", "cases.bulk_done", done)
	}
	s.redirectBack(w, r)
}

// caseFilterFromForm lê o filtro enviado pelo formulário de planos e runs.
func caseFilterFromForm(r *http.Request) domain.CaseFilter {
	_ = r.FormValue("q") // garante o formulário lido
	return caseFilterFrom(r.PostForm)
}

func caseFilterFrom(query url.Values) domain.CaseFilter {
	suiteID, _ := strconv.ParseInt(query.Get("suite"), 10, 64)
	typeID, _ := strconv.ParseInt(query.Get("type"), 10, 64)

	filter := domain.CaseFilter{
		SuiteID:         suiteID,
		TypeID:          typeID,
		Tag:             strings.TrimSpace(query.Get("tag")),
		Query:           strings.TrimSpace(query.Get("q")),
		IncludeArchived: query.Get("archived") == "1",
	}

	if status := query.Get("status"); domain.ValidCaseStatus(status) {
		filter.Status = domain.CaseStatus(status)
	}
	if priority := query.Get("priority"); domain.ValidPriority(priority) {
		filter.Priority = domain.Priority(priority)
	}

	return filter
}

func casePath(projectID, caseID int64) string {
	return projectPath(projectID) + "/cases/" + strconv.FormatInt(caseID, 10)
}

// suiteParam devolve a suíte pedida na URL ou a primeira disponível.
func suiteParam(r *http.Request, fallback int64) int64 {
	if id, err := strconv.ParseInt(r.URL.Query().Get("suite"), 10, 64); err == nil && id > 0 {
		return id
	}
	return fallback
}

func suiteName(suites []*domain.SuiteNode, suiteID int64) string {
	for _, node := range suites {
		if node.Suite.ID == suiteID {
			return node.Suite.Name
		}
	}
	return ""
}

func typeIDValue(typeID *int64) string {
	if typeID == nil {
		return "0"
	}
	return strconv.FormatInt(*typeID, 10)
}

func boolValue(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// redirectOrNoContent responde vazio para chamadas do arrastar e soltar, que
// recarregam a página por conta própria.
func (s *Server) redirectOrNoContent(w http.ResponseWriter, r *http.Request, path string) {
	if r.Header.Get("X-CSRF-Token") != "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}
