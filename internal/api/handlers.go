package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// handleMe confirma qual usuário o token representa, útil para o pipeline
// validar a configuração.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"id":    user.ID,
		"name":  user.Name,
		"email": user.Email,
		"root":  user.IsRoot,
	})
}

// handleProjects lista os projetos que o token enxerga.
func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	memberships, err := s.svc.ListProjects(r.Context(), user, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	projects := make([]map[string]any, 0, len(memberships))
	for _, membership := range memberships {
		projects = append(projects, map[string]any{
			"key":         membership.Project.Key,
			"name":        membership.Project.Name,
			"description": membership.Project.Description,
			"role":        string(membership.Role),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

// resultsRequest é o corpo do envio de resultados.
type resultsRequest struct {
	Run          string `json:"run"`
	Plan         string `json:"plan,omitempty"`
	Environment  string `json:"environment,omitempty"`
	Build        string `json:"build,omitempty"`
	NewExecution bool   `json:"new_execution,omitempty"`
	Close        bool   `json:"close,omitempty"`
	Results      []struct {
		Case    string `json:"case"`
		Status  string `json:"status"`
		Comment string `json:"comment,omitempty"`
	} `json:"results"`
}

// handleResults recebe os resultados de uma rodada automatizada.
func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body resultsRequest
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "JSON inválido: "+err.Error())
		return
	}

	in := service.SubmitResultsInput{
		Run:          body.Run,
		Plan:         body.Plan,
		Environment:  body.Environment,
		Build:        body.Build,
		NewExecution: body.NewExecution,
		Close:        body.Close,
	}
	for _, result := range body.Results {
		in.Results = append(in.Results, service.SubmitResult{
			Case:    result.Case,
			Status:  domain.ResultStatus(result.Status),
			Comment: result.Comment,
		})
	}

	out, err := s.svc.SubmitResults(r.Context(), user, chi.URLParam(r, "projectKey"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project":   out.Project.Key,
		"run":       map[string]any{"id": out.Run.ID, "name": out.Run.Name},
		"execution": executionPayload(out.Execution),
		"applied":   out.Applied,
		"ignored":   out.Ignored,
	})
}

// bugsRequest aceita um bug só ou uma lista, para o pipeline não precisar
// montar um vetor quando tem apenas um.
type bugsRequest struct {
	Bugs []bugPayload `json:"bugs,omitempty"`
	bugPayload
}

type bugPayload struct {
	Title        string `json:"title,omitempty"`
	Description  string `json:"description,omitempty"`
	Steps        string `json:"steps,omitempty"`
	Actual       string `json:"actual,omitempty"`
	Expected     string `json:"expected,omitempty"`
	Severity     string `json:"severity,omitempty"`
	Status       string `json:"status,omitempty"`
	Environment  string `json:"environment,omitempty"`
	ExternalLink string `json:"external_link,omitempty"`
	Case         string `json:"case,omitempty"`
	ExecutionID  int64  `json:"execution_id,omitempty"`
}

func (s *Server) handleBugs(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	projectKey := chi.URLParam(r, "projectKey")

	var body bugsRequest
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "JSON inválido: "+err.Error())
		return
	}

	payloads := body.Bugs
	if len(payloads) == 0 {
		payloads = []bugPayload{body.bugPayload}
	}

	project, err := s.svc.ProjectByKey(r.Context(), user, projectKey)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	inputs := make([]service.BugInput, 0, len(payloads))
	for _, payload := range payloads {
		in := service.BugInput{
			Title:        payload.Title,
			Description:  payload.Description,
			Steps:        payload.Steps,
			Actual:       payload.Actual,
			Expected:     payload.Expected,
			Severity:     domain.Severity(payload.Severity),
			Status:       domain.BugStatus(payload.Status),
			Environment:  payload.Environment,
			ExternalLink: payload.ExternalLink,
			ExecutionID:  payload.ExecutionID,
		}

		// O caso vem como identificador visível (APP-12); aqui vira o id real.
		if payload.Case != "" {
			if seq, ok := domain.ParseCaseKey(project.Key, payload.Case); ok {
				if testCase, err := s.svc.Store().CaseBySeq(r.Context(), project.ID, seq); err == nil {
					in.CaseID = testCase.ID
				}
			}
		}

		inputs = append(inputs, in)
	}

	bugs, err := s.svc.CreateBugs(r.Context(), user, projectKey, inputs)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	created := make([]map[string]any, 0, len(bugs))
	for _, bug := range bugs {
		created = append(created, map[string]any{
			"id":       bug.ID,
			"key":      domain.BugKey(project.Key, bug.Seq),
			"title":    bug.Title,
			"severity": string(bug.Severity),
			"status":   string(bug.Status),
		})
	}

	writeJSON(w, http.StatusCreated, map[string]any{"bugs": created})
}

// handleExecution devolve o andamento de uma execução, para o pipeline poder
// consultar o resultado depois.
func (s *Server) handleExecution(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	executionID, err := strconv.ParseInt(chi.URLParam(r, "executionID"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "execução não encontrada")
		return
	}

	report, err := s.svc.ExecutionReport(r.Context(), user, executionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if report.Project.ID != project.ID {
		writeError(w, http.StatusNotFound, "not_found", "execução não encontrada")
		return
	}

	results := make([]map[string]any, 0, len(report.Results))
	for _, result := range report.Results {
		results = append(results, map[string]any{
			"case":    domain.CaseKey(project.Key, result.Seq),
			"title":   result.Title,
			"status":  string(result.Status),
			"comment": result.Comment,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project":   project.Key,
		"run":       map[string]any{"id": report.Run.ID, "name": report.Run.Name},
		"execution": executionPayload(report.Execution),
		"results":   results,
	})
}

func executionPayload(execution domain.Execution) map[string]any {
	return map[string]any{
		"id":     execution.ID,
		"number": execution.Number,
		"status": string(execution.Status),
		"progress": map[string]any{
			"total":     execution.Progress.Total,
			"passed":    execution.Progress.Passed,
			"failed":    execution.Progress.Failed,
			"blocked":   execution.Progress.Blocked,
			"skipped":   execution.Progress.Skipped,
			"not_run":   execution.Progress.NotRun,
			"pass_rate": execution.Progress.PassRate(),
		},
	}
}
