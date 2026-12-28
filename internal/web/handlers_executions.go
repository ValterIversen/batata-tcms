package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// handleExecutionStart abre uma execução nova e já leva para a tela focada.
func (s *Server) handleExecutionStart(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, ok := s.runFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	execution, err := s.svc.StartExecution(r.Context(), *p.User, runID, r.FormValue("build"))
	if err != nil {
		if errors.Is(err, service.ErrRunEmpty) {
			s.setFlash(w, "error", "err.run_empty")
			http.Redirect(w, r, runPath(project.ID, runID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	http.Redirect(w, r, executionPath(project.ID, runID, execution.ID), http.StatusSeeOther)
}

func (s *Server) handleExecutionDetail(w http.ResponseWriter, r *http.Request) {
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

	execution, run, results, access, err := s.svc.GetExecution(r.Context(), *p.User, executionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if run.ProjectID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	data := view.ExecutionData{
		Project:   project,
		Access:    access,
		Run:       run,
		Execution: execution,
		Results:   results,
	}

	if data.Bugs, err = s.svc.ListBugs(r.Context(), *p.User, project.ID, domain.BugFilter{ExecutionID: executionID}); err != nil {
		s.fail(w, r, err)
		return
	}

	// Sem caso na URL, abre no primeiro pendente para o QA já começar.
	caseID, _ := strconv.ParseInt(r.URL.Query().Get("case"), 10, 64)
	if caseID == 0 {
		if next, ok := domain.NextPendingCase(results, 0, p.User.ID); ok {
			caseID = next
		} else if len(results) > 0 {
			caseID = results[0].CaseID
		}
	}

	if caseID != 0 {
		result, version, err := s.svc.GetResultForCase(r.Context(), *p.User, executionID, caseID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				s.renderStatus(w, r, http.StatusNotFound)
				return
			}
			s.fail(w, r, err)
			return
		}
		data.Current = &result
		data.Version = &version
		if data.Docs, err = s.svc.DocsForTags(r.Context(), *p.User, project.ID, version.Tags); err != nil {
			s.fail(w, r, err)
			return
		}

		if next, ok := domain.NextPendingCase(results, caseID, p.User.ID); ok && next != caseID {
			data.NextCase = next
		}

		if access.Can(domain.RunTests) {
			if data.People, err = s.svc.CaseAssignees(r.Context(), *p.User, project.ID); err != nil {
				s.fail(w, r, err)
				return
			}
		}
	}

	s.render(w, r, view.ExecutionPage(p, data))
}

// handleExecutionRecord grava o resultado de um caso e avança para o próximo
// pendente, que é o fluxo de quem executa em sequência.
func (s *Server) handleExecutionRecord(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, executionID, caseID, ok := s.executionCaseFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	status := domain.ResultStatus(r.FormValue("status"))

	in := service.RecordInput{
		Status:  status,
		Comment: r.FormValue("comment"),
		Steps:   stepResultsFromForm(r),
	}

	if err := s.svc.RecordResult(r.Context(), *p.User, executionID, caseID, in); err != nil {
		if errors.Is(err, service.ErrExecutionClosed) {
			s.setFlash(w, "error", "err.execution_closed")
			http.Redirect(w, r, executionPath(project.ID, runID, executionID), http.StatusSeeOther)
			return
		}
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	// Recarrega os resultados para descobrir o próximo caso pendente.
	_, _, results, _, err := s.svc.GetExecution(r.Context(), *p.User, executionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "exec.recorded")

	if next, ok := domain.NextPendingCase(results, caseID, p.User.ID); ok {
		http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, next), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
}

func (s *Server) handleExecutionAssign(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, executionID, caseID, ok := s.executionCaseFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	assigneeID, _ := strconv.ParseInt(r.FormValue("assignee_id"), 10, 64)

	if err := s.svc.AssignResult(r.Context(), *p.User, executionID, caseID, assigneeID); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
			return
		}
		if errors.Is(err, service.ErrExecutionClosed) {
			s.setFlash(w, "error", "err.execution_closed")
			http.Redirect(w, r, executionPath(project.ID, runID, executionID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "exec.recorded")
	http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
}

func (s *Server) handleExecutionClose(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, ok := s.runFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	executionID, err := idParam(r, "executionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.CloseExecution(r.Context(), *p.User, executionID); err != nil {
		if errors.Is(err, service.ErrExecutionClosed) {
			s.setFlash(w, "error", "err.execution_closed")
			http.Redirect(w, r, executionPath(project.ID, runID, executionID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "exec.closed_ok")
	http.Redirect(w, r, executionPath(project.ID, runID, executionID), http.StatusSeeOther)
}

// handleExecutionAttach recebe prints, vídeos e logs do resultado.
func (s *Server) handleExecutionAttach(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, runID, executionID, caseID, ok := s.executionCaseFromRoute(w, r, *p.User)
	if !ok {
		return
	}

	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.fail(w, r, err)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
		return
	}
	defer file.Close()

	if header.Size > files.MaxSize {
		s.setFlash(w, "error", "err.attachment_too_large")
		http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
		return
	}

	mime := header.Header.Get("Content-Type")

	if _, err := s.svc.AttachToResult(r.Context(), *p.User, executionID, caseID, file, header.Filename, mime); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
			return
		}
		if errors.Is(err, service.ErrExecutionClosed) {
			s.setFlash(w, "error", "err.execution_closed")
			http.Redirect(w, r, executionPath(project.ID, runID, executionID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "exec.attached")
	http.Redirect(w, r, executionCasePath(project.ID, runID, executionID, caseID), http.StatusSeeOther)
}

// handleAttachmentDownload serve o arquivo, validando o acesso ao projeto.
func (s *Server) handleAttachmentDownload(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "attachmentID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	attachment, content, err := s.svc.OpenAttachment(r.Context(), *p.User, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer content.Close()

	if attachment.Mime != "" {
		w.Header().Set("Content-Type", attachment.Mime)
	}
	// Imagem, vídeo e PDF abrem no navegador; o resto é baixado com o nome
	// original.
	disposition := "attachment"
	if attachment.Inline() {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", disposition+"; filename*=UTF-8''"+urlEncode(attachment.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// ServeContent responde a pedidos de trecho, sem os quais o vídeo não avança
	// e nem toca no Safari.
	http.ServeContent(w, r, "", attachment.CreatedAt, content)
}

func (s *Server) handleAttachmentDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "attachmentID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteAttachment(r.Context(), *p.User, id); err != nil {
		if errors.Is(err, service.ErrExecutionClosed) {
			s.setFlash(w, "error", "err.execution_closed")
			s.redirectBack(w, r)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "exec.attachment_removed")
	s.redirectBack(w, r)
}

// executionCaseFromRoute lê projeto, run, execução e caso da URL.
func (s *Server) executionCaseFromRoute(w http.ResponseWriter, r *http.Request, user domain.User) (domain.Project, int64, int64, int64, bool) {
	project, runID, ok := s.runFromRoute(w, r, user)
	if !ok {
		return domain.Project{}, 0, 0, 0, false
	}

	executionID, err := idParam(r, "executionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return domain.Project{}, 0, 0, 0, false
	}

	caseID, err := idParam(r, "caseID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return domain.Project{}, 0, 0, 0, false
	}

	return project, runID, executionID, caseID, true
}

// stepResultsFromForm lê os seletores de status por passo, na ordem em que
// aparecem na tabela.
func stepResultsFromForm(r *http.Request) []domain.StepResult {
	values := r.Form["step_status"]

	steps := make([]domain.StepResult, 0, len(values))
	for i, value := range values {
		if !domain.ValidResultStatus(value) {
			continue
		}
		steps = append(steps, domain.StepResult{
			Position: i,
			Status:   domain.ResultStatus(value),
		})
	}
	return steps
}

// redirectBack volta para a página anterior, usada nas ações de anexo.
func (s *Server) redirectBack(w http.ResponseWriter, r *http.Request) {
	if ref := r.Referer(); ref != "" {
		http.Redirect(w, r, ref, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func executionPath(projectID, runID, executionID int64) string {
	return runPath(projectID, runID) + "/executions/" + strconv.FormatInt(executionID, 10)
}

func executionCasePath(projectID, runID, executionID, caseID int64) string {
	return executionPath(projectID, runID, executionID) + "?case=" + strconv.FormatInt(caseID, 10)
}
