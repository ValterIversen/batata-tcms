package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// casesPerPage é o tamanho da página na listagem de casos.
const casesPerPage = 200

type stepPayload struct {
	Action   string `json:"action"`
	Expected string `json:"expected,omitempty"`
}

// casePayload é um caso com suíte, tipo e contas pelo nome.
type casePayload struct {
	Suite         string        `json:"suite,omitempty"`
	Title         string        `json:"title,omitempty"`
	Description   string        `json:"description,omitempty"`
	Preconditions string        `json:"preconditions,omitempty"`
	TestData      string        `json:"test_data,omitempty"`
	Priority      string        `json:"priority,omitempty"`
	Type          string        `json:"type,omitempty"`
	Automated     bool          `json:"automated,omitempty"`
	Tags          []string      `json:"tags,omitempty"`
	Accounts      []string      `json:"accounts,omitempty"`
	Steps         []stepPayload `json:"steps,omitempty"`
}

func (p casePayload) draft() service.CaseDraft {
	steps := make([]domain.Step, 0, len(p.Steps))
	for _, step := range p.Steps {
		steps = append(steps, domain.Step{Action: step.Action, Expected: step.Expected})
	}
	return service.CaseDraft{
		CaseInput: service.CaseInput{
			Title:         p.Title,
			Description:   p.Description,
			Preconditions: p.Preconditions,
			TestData:      p.TestData,
			Priority:      domain.Priority(p.Priority),
			Automated:     p.Automated,
			Tags:          strings.Join(p.Tags, ","),
			Steps:         steps,
		},
		Suite:    domain.SuitePath(p.Suite),
		Type:     p.Type,
		Accounts: p.Accounts,
	}
}

// casesRequest aceita um caso só ou uma lista, como nos bugs.
type casesRequest struct {
	Cases []casePayload `json:"cases,omitempty"`
	casePayload
}

// handleCaseList lista os casos sem os passos: serve para achar o que já existe
// antes de criar outro.
func (s *Server) handleCaseList(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())

	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	suites, err := s.svc.Store().ListSuites(ctx, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	paths := domain.SuitePaths(suites)

	query := r.URL.Query()
	filter := domain.CaseFilter{
		Status:   domain.CaseStatus(query.Get("status")),
		Priority: domain.Priority(query.Get("priority")),
		Tag:      strings.ToLower(strings.TrimSpace(query.Get("tag"))),
		Query:    query.Get("q"),
	}
	invalid := &domain.ValidationError{}
	if filter.Status != "" && !domain.ValidCaseStatus(string(filter.Status)) {
		invalid.Add("status", "err.not_found")
	}
	if filter.Priority != "" && !domain.ValidPriority(string(filter.Priority)) {
		invalid.Add("priority", "err.not_found")
	}
	if want := strings.Join(domain.SuitePath(query.Get("suite")), " / "); want != "" {
		for id, path := range paths {
			if strings.EqualFold(path, want) {
				filter.SuiteID, filter.IncludeSubSuites = id, true
			}
		}
		if filter.SuiteID == 0 {
			invalid.Add("suite", "err.not_found")
		}
	}
	if invalid.Any() {
		s.fail(w, r, invalid)
		return
	}

	total, err := s.svc.CountCases(ctx, user, project.ID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, _ := strconv.Atoi(query.Get("page"))
	page = max(page, 1)
	filter.Limit, filter.Offset = casesPerPage, (page-1)*casesPerPage

	summaries, err := s.svc.ListCases(ctx, user, project.ID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cases := make([]map[string]any, 0, len(summaries))
	for _, summary := range summaries {
		tags, err := s.svc.Store().CaseTags(ctx, summary.Version.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		cases = append(cases, map[string]any{
			"key":       domain.CaseKey(project.Key, summary.Case.Seq),
			"title":     summary.Version.Title,
			"suite":     paths[summary.Case.SuiteID],
			"status":    string(summary.Version.Status),
			"priority":  string(summary.Version.Priority),
			"type":      summary.Version.TypeName,
			"automated": summary.Version.Automated,
			"tags":      tags,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"cases": cases,
		"total": total,
		"page":  page,
		"pages": max((total+casesPerPage-1)/casesPerPage, 1),
	})
}

func (s *Server) handleCase(w http.ResponseWriter, r *http.Request) {
	project, testCase, version, err := s.svc.CaseByKey(r.Context(), userFrom(r.Context()),
		chi.URLParam(r, "projectKey"), chi.URLParam(r, "caseKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeCase(w, r, http.StatusOK, project, testCase, version)
}

// handleCaseCreate cria casos em rascunho. Aprovar é decisão de uma pessoa, na
// tela.
func (s *Server) handleCaseCreate(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body casesRequest
	if !readBody(w, r, &body) {
		return
	}
	payloads := body.Cases
	if len(payloads) == 0 {
		payloads = []casePayload{body.casePayload}
	}

	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	drafts := make([]service.CaseDraft, 0, len(payloads))
	for _, payload := range payloads {
		drafts = append(drafts, payload.draft())
	}
	results, err := s.svc.CreateCases(r.Context(), user, project.ID, drafts)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	created := 0
	cases := make([]map[string]any, 0, len(results))
	for _, result := range results {
		if !result.Existing {
			created++
		}
		cases = append(cases, map[string]any{
			"key":      domain.CaseKey(project.Key, result.Case.Seq),
			"title":    result.Version.Title,
			"status":   string(result.Version.Status),
			"url":      s.link(r, "/projects/%d/cases/%d", project.ID, result.Case.ID),
			"existing": result.Existing,
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{"cases": cases, "created": created, "existing": len(cases) - created})
}

func (s *Server) handleCaseUpdate(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body casePayload
	if !readBody(w, r, &body) {
		return
	}
	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	testCase, version, err := s.svc.SaveCaseDraft(r.Context(), user, project.Key, chi.URLParam(r, "caseKey"), body.draft())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeCase(w, r, http.StatusOK, project, testCase, version)
}

func (s *Server) writeCase(w http.ResponseWriter, r *http.Request, status int, project domain.Project, testCase domain.TestCase, version domain.CaseVersion) {
	suites, err := s.svc.Store().ListSuites(r.Context(), project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	payload := versionPayload(version)
	payload["key"] = domain.CaseKey(project.Key, testCase.Seq)
	payload["suite"] = domain.SuitePaths(suites)[testCase.SuiteID]
	payload["status"] = string(version.Status)
	payload["archived"] = testCase.Archived
	payload["url"] = s.link(r, "/projects/%d/cases/%d", project.ID, testCase.ID)
	writeJSON(w, status, payload)
}

// versionPayload é o conteúdo que se lê para executar um caso.
func versionPayload(version domain.CaseVersion) map[string]any {
	steps := make([]stepPayload, 0, len(version.Steps))
	for _, step := range version.Steps {
		steps = append(steps, stepPayload{Action: step.Action, Expected: step.Expected})
	}
	return map[string]any{
		"version":       version.Version,
		"title":         version.Title,
		"description":   version.Description,
		"preconditions": version.Preconditions,
		"test_data":     version.TestData,
		"priority":      string(version.Priority),
		"type":          version.TypeName,
		"automated":     version.Automated,
		"tags":          version.Tags,
		"accounts":      accountsPayload(version.Accounts),
		"steps":         steps,
	}
}
