package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// recentRuns limita a listagem de runs: interessa o que está em andamento.
const recentRuns = 50

// handleRunList lista as runs ativas, com a última execução de cada uma.
func (s *Server) handleRunList(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())

	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	runs, err := s.svc.ListRuns(ctx, user, project.ID, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	items := []map[string]any{}
	for _, run := range runs[:min(len(runs), recentRuns)] {
		item := map[string]any{
			"name": run.Name, "description": run.Description, "environment": run.Environment, "build": run.Build,
			"cases": run.CaseCount, "url": s.link(r, "/projects/%d/runs/%d", project.ID, run.ID),
		}
		executions, err := s.svc.Store().ListExecutions(ctx, run.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if len(executions) > 0 {
			item["execution"] = executionPayload(executions[0])
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": items})
}

type runRequest struct {
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Environment  string   `json:"environment,omitempty"`
	Build        string   `json:"build,omitempty"`
	Plan         string   `json:"plan,omitempty"`
	Cases        []string `json:"cases,omitempty"`
	Suite        string   `json:"suite,omitempty"`
	Tag          string   `json:"tag,omitempty"`
	NewExecution bool     `json:"new_execution,omitempty"`
}

// handleRunOpen monta a run e abre a execução, para executar caso a caso.
func (s *Server) handleRunOpen(w http.ResponseWriter, r *http.Request) {
	var body runRequest
	if !readBody(w, r, &body) {
		return
	}

	out, err := s.svc.OpenRun(r.Context(), userFrom(r.Context()), chi.URLParam(r, "projectKey"), service.OpenRunInput{
		Name: body.Name, Description: body.Description, Environment: body.Environment, Build: body.Build,
		Plan: body.Plan, Cases: body.Cases, Suite: body.Suite, Tag: body.Tag, NewExecution: body.NewExecution,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	results, err := s.svc.Store().ListResults(r.Context(), out.Execution.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	payload := s.runPayload(r, out.Project, out.Run, out.Execution, results)
	payload["ignored"] = out.Ignored
	writeJSON(w, http.StatusOK, payload)
}

// handleExecution devolve o andamento de uma execução.
func (s *Server) handleExecution(w http.ResponseWriter, r *http.Request) {
	project, run, execution, results, ok := s.executionFromRoute(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.runPayload(r, project, run, execution, results))
}

func (s *Server) handleExecutionClose(w http.ResponseWriter, r *http.Request) {
	project, run, execution, results, ok := s.executionFromRoute(w, r)
	if !ok {
		return
	}
	if err := s.svc.CloseExecution(r.Context(), userFrom(r.Context()), execution.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	execution.Status = domain.ExecutionClosed
	writeJSON(w, http.StatusOK, s.runPayload(r, project, run, execution, results))
}

// handleExecutionCase devolve o caso na versão fixada na run, que pode não ser a
// mais recente, com o resultado já registrado.
func (s *Server) handleExecutionCase(w http.ResponseWriter, r *http.Request) {
	project, _, execution, result, ok := s.resultFromRoute(w, r)
	if !ok {
		return
	}

	full, version, err := s.svc.GetResultForCase(r.Context(), userFrom(r.Context()), execution.ID, result.CaseID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	bugs, err := s.svc.ListBugs(r.Context(), userFrom(r.Context()), project.ID, domain.BugFilter{CaseID: result.CaseID})
	if err != nil {
		s.fail(w, r, err)
		return
	}

	steps := make([]string, len(version.Steps))
	for i := range steps {
		steps[i] = string(domain.ResultNotRun)
	}
	for _, step := range full.Steps {
		if step.Position < len(steps) {
			steps[step.Position] = string(step.Status)
		}
	}

	payload := versionPayload(version)
	payload["key"] = domain.CaseKey(project.Key, full.Seq)
	payload["result"] = map[string]any{
		"status": string(full.Status), "comment": full.Comment, "steps": steps,
		"attachments": attachmentsPayload(full.Attachments),
	}
	// Bugs já registrados para o caso, para não abrir o mesmo de novo.
	payload["bugs"] = s.bugSummaries(r, project, bugs)
	writeJSON(w, http.StatusOK, payload)
}

type recordRequest struct {
	Status  string                `json:"status"`
	Comment string                `json:"comment,omitempty"`
	Steps   []domain.ResultStatus `json:"steps,omitempty"`
}

func (s *Server) handleExecutionRecord(w http.ResponseWriter, r *http.Request) {
	var body recordRequest
	if !readBody(w, r, &body) {
		return
	}
	project, _, execution, result, ok := s.resultFromRoute(w, r)
	if !ok {
		return
	}

	if err := s.svc.RecordResult(r.Context(), userFrom(r.Context()), execution.ID, result.CaseID, service.RecordInput{
		Status: domain.ResultStatus(body.Status), Comment: body.Comment, Steps: service.StepResults(body.Steps),
	}); err != nil {
		s.fail(w, r, err)
		return
	}

	execution, err := s.svc.Store().GetExecution(r.Context(), execution.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"case": domain.CaseKey(project.Key, result.Seq), "status": body.Status, "execution": executionPayload(execution),
	})
}

// handleExecutionAttachment guarda a evidência do resultado de um caso.
func (s *Server) handleExecutionAttachment(w http.ResponseWriter, r *http.Request) {
	_, _, execution, result, ok := s.resultFromRoute(w, r)
	if !ok {
		return
	}
	s.receiveFile(w, r, func(file upload) (domain.Attachment, error) {
		return s.svc.AttachToResult(r.Context(), userFrom(r.Context()), execution.ID, result.CaseID, file, file.name, file.mime)
	})
}

// executionFromRoute carrega a execução conferindo se ela é do projeto da URL.
func (s *Server) executionFromRoute(w http.ResponseWriter, r *http.Request) (domain.Project, domain.Run, domain.Execution, []domain.Result, bool) {
	user := userFrom(r.Context())

	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return domain.Project{}, domain.Run{}, domain.Execution{}, nil, false
	}
	executionID, err := strconv.ParseInt(chi.URLParam(r, "executionID"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "execução não encontrada")
		return domain.Project{}, domain.Run{}, domain.Execution{}, nil, false
	}
	execution, run, results, _, err := s.svc.GetExecution(r.Context(), user, executionID)
	// Uma execução de outro projeto não deve nem parecer que existe.
	if errors.Is(err, domain.ErrForbidden) || (err == nil && run.ProjectID != project.ID) {
		err = domain.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return domain.Project{}, domain.Run{}, domain.Execution{}, nil, false
	}
	return project, run, execution, results, true
}

func (s *Server) resultFromRoute(w http.ResponseWriter, r *http.Request) (domain.Project, domain.Run, domain.Execution, domain.Result, bool) {
	project, run, execution, results, ok := s.executionFromRoute(w, r)
	if !ok {
		return project, run, execution, domain.Result{}, false
	}
	seq, valid := domain.ParseCaseKey(project.Key, chi.URLParam(r, "caseKey"))
	for _, result := range results {
		if valid && result.Seq == seq {
			return project, run, execution, result, true
		}
	}
	writeError(w, http.StatusNotFound, "not_found", "o caso não faz parte desta execução")
	return project, run, execution, domain.Result{}, false
}

func (s *Server) runPayload(r *http.Request, project domain.Project, run domain.Run, execution domain.Execution, results []domain.Result) map[string]any {
	items := make([]map[string]any, 0, len(results))
	for _, result := range results {
		items = append(items, map[string]any{
			"case":     domain.CaseKey(project.Key, result.Seq),
			"title":    result.Title,
			"priority": string(result.Priority),
			"status":   string(result.Status),
			"comment":  result.Comment,
		})
	}
	return map[string]any{
		"project": project.Key,
		"run": map[string]any{
			"id": run.ID, "name": run.Name, "environment": run.Environment,
			"url": s.link(r, "/projects/%d/runs/%d/executions/%d", project.ID, run.ID, execution.ID),
		},
		"execution": executionPayload(execution),
		"results":   items,
	}
}

func executionPayload(execution domain.Execution) map[string]any {
	return map[string]any{
		"id":     execution.ID,
		"number": execution.Number,
		"status": string(execution.Status),
		"build":  execution.Build,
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
