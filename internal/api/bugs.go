package api

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/docs"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// bugsRequest aceita um bug só ou uma lista, para o pipeline não precisar
// montar um vetor quando tem apenas um.
type bugsRequest struct {
	Bugs []bugPayload `json:"bugs,omitempty"`
	bugPayload
}

type bugPayload struct {
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Steps        string   `json:"steps,omitempty"`
	Actual       string   `json:"actual,omitempty"`
	Expected     string   `json:"expected,omitempty"`
	Severity     string   `json:"severity,omitempty"`
	Status       string   `json:"status,omitempty"`
	Environment  string   `json:"environment,omitempty"`
	ExternalLink string   `json:"external_link,omitempty"`
	FoundVersion string   `json:"found_version,omitempty"`
	FixedVersion string   `json:"fixed_version,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Assignee     string   `json:"assignee,omitempty"`
	Case         string   `json:"case,omitempty"`
	ExecutionID  int64    `json:"execution_id,omitempty"`
}

func (p bugPayload) draft() service.BugDraft {
	return service.BugDraft{
		BugInput: service.BugInput{
			Title:        p.Title,
			Description:  p.Description,
			Steps:        p.Steps,
			Actual:       p.Actual,
			Expected:     p.Expected,
			Severity:     domain.Severity(p.Severity),
			Status:       domain.BugStatus(p.Status),
			Environment:  p.Environment,
			ExternalLink: p.ExternalLink,
			FoundVersion: p.FoundVersion,
			FixedVersion: p.FixedVersion,
			Tags:         strings.Join(p.Tags, ","),
			ExecutionID:  p.ExecutionID,
		},
		Case:     p.Case,
		Assignee: p.Assignee,
	}
}

func (s *Server) handleBugs(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body bugsRequest
	if !readBody(w, r, &body) {
		return
	}
	payloads := body.Bugs
	if len(payloads) == 0 {
		payloads = []bugPayload{body.bugPayload}
	}

	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	drafts := make([]service.BugDraft, 0, len(payloads))
	for _, payload := range payloads {
		drafts = append(drafts, payload.draft())
	}
	bugs, err := s.svc.CreateBugs(r.Context(), user, project.Key, drafts)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"bugs": s.bugSummaries(r, project, bugs)})
}

func (s *Server) handleBugList(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	query := r.URL.Query()
	executionID, _ := strconv.ParseInt(query.Get("execution_id"), 10, 64)
	filter := domain.BugFilter{
		Status:      domain.BugStatus(query.Get("status")),
		Severity:    domain.Severity(query.Get("severity")),
		Tag:         strings.ToLower(strings.TrimSpace(query.Get("tag"))),
		Version:     strings.TrimSpace(query.Get("version")),
		Query:       query.Get("q"),
		ExecutionID: executionID,
	}
	invalid := &domain.ValidationError{}
	if filter.Status != "" && !domain.ValidBugStatus(string(filter.Status)) {
		invalid.Add("status", "err.not_found")
	}
	if filter.Severity != "" && !domain.ValidSeverity(string(filter.Severity)) {
		invalid.Add("severity", "err.not_found")
	}
	if key := query.Get("case"); key != "" {
		_, testCase, _, err := s.svc.CaseByKey(r.Context(), user, project.Key, key)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			s.fail(w, r, err)
			return
		}
		if err != nil {
			invalid.Add("case", "err.not_found")
		}
		filter.CaseID = testCase.ID
	}
	if invalid.Any() {
		s.fail(w, r, invalid)
		return
	}

	bugs, err := s.svc.ListBugs(r.Context(), user, project.ID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bugs": s.bugSummaries(r, project, bugs)})
}

func (s *Server) handleBug(w http.ResponseWriter, r *http.Request) {
	project, bug, err := s.svc.BugByKey(r.Context(), userFrom(r.Context()), chi.URLParam(r, "projectKey"), chi.URLParam(r, "bugKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeBug(w, r, project, bug)
}

// bugPatch usa ponteiros para separar o campo ausente, que fica como está, do
// campo enviado vazio, que é limpo.
type bugPatch struct {
	Title        *string   `json:"title"`
	Description  *string   `json:"description"`
	Steps        *string   `json:"steps"`
	Actual       *string   `json:"actual"`
	Expected     *string   `json:"expected"`
	Severity     *string   `json:"severity"`
	Status       *string   `json:"status"`
	Environment  *string   `json:"environment"`
	ExternalLink *string   `json:"external_link"`
	FoundVersion *string   `json:"found_version"`
	FixedVersion *string   `json:"fixed_version"`
	Tags         *[]string `json:"tags"`
	Assignee     *string   `json:"assignee"`
	// Note explica a mudança de situação, como o resultado do reteste.
	Note string `json:"note"`
}

func (s *Server) handleBugUpdate(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body bugPatch
	if !readBody(w, r, &body) {
		return
	}
	project, bug, err := s.svc.BugByKey(r.Context(), user, chi.URLParam(r, "projectKey"), chi.URLParam(r, "bugKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	in := service.InputFromBug(bug)
	in.Note = body.Note
	set(&in.Title, body.Title)
	set(&in.Description, body.Description)
	set(&in.Steps, body.Steps)
	set(&in.Actual, body.Actual)
	set(&in.Expected, body.Expected)
	set(&in.Severity, body.Severity)
	set(&in.Status, body.Status)
	set(&in.Environment, body.Environment)
	set(&in.ExternalLink, body.ExternalLink)
	set(&in.FoundVersion, body.FoundVersion)
	set(&in.FixedVersion, body.FixedVersion)
	if body.Tags != nil {
		in.Tags = strings.Join(*body.Tags, ",")
	}
	if body.Assignee != nil {
		if in.AssigneeID, err = s.svc.BugAssigneeByName(r.Context(), project.ID, *body.Assignee); err != nil {
			s.fail(w, r, err)
			return
		}
	}

	if _, err := s.svc.UpdateBug(r.Context(), user, bug.ID, in); err != nil {
		s.fail(w, r, err)
		return
	}
	if bug, err = s.svc.Store().GetBug(r.Context(), bug.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeBug(w, r, project, bug)
}

func set[T ~string](field *T, value *string) {
	if value != nil {
		*field = T(*value)
	}
}

func (s *Server) writeBug(w http.ResponseWriter, r *http.Request, project domain.Project, bug domain.Bug) {
	events, err := s.svc.BugHistory(r.Context(), userFrom(r.Context()), bug.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	history := make([]map[string]any, 0, len(events))
	for _, event := range events {
		history = append(history, map[string]any{
			"from": string(event.From), "to": string(event.To), "by": event.UserName, "via": event.Via,
			"note": event.Note, "at": event.CreatedAt.Format(time.RFC3339),
		})
	}

	payload := s.bugSummary(r, project, bug)
	payload["description"] = bug.Description
	payload["steps"] = bug.Steps
	payload["actual"] = bug.Actual
	payload["expected"] = bug.Expected
	payload["environment"] = bug.Environment
	payload["external_link"] = bug.ExternalLink
	payload["attachments"] = attachmentsPayload(bug.Attachments)
	payload["history"] = history
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) bugSummaries(r *http.Request, project domain.Project, bugs []domain.Bug) []map[string]any {
	items := make([]map[string]any, 0, len(bugs))
	for _, bug := range bugs {
		items = append(items, s.bugSummary(r, project, bug))
	}
	return items
}

func (s *Server) bugSummary(r *http.Request, project domain.Project, bug domain.Bug) map[string]any {
	tags := bug.Tags
	if tags == nil {
		tags = []string{}
	}
	item := map[string]any{
		"id":            bug.ID,
		"key":           domain.BugKey(project.Key, bug.Seq),
		"title":         bug.Title,
		"severity":      string(bug.Severity),
		"status":        string(bug.Status),
		"tags":          tags,
		"found_version": bug.FoundVersion,
		"fixed_version": bug.FixedVersion,
		"assignee":      bug.AssigneeName,
		"created_at":    bug.CreatedAt.Format(time.RFC3339),
		"url":           s.link(r, "/projects/%d/bugs/%d", project.ID, bug.ID),
	}
	if bug.CaseSeq != 0 {
		item["case"] = domain.CaseKey(project.Key, bug.CaseSeq)
	}
	if bug.ExecutionID != nil {
		item["execution_id"] = *bug.ExecutionID
	}
	return item
}

// handleBugAttachment recebe um arquivo do bug no campo "file", do jeito que o
// "curl -F" manda.
func (s *Server) handleBugAttachment(w http.ResponseWriter, r *http.Request) {
	s.receiveFile(w, r, func(file upload) (domain.Attachment, error) {
		return s.svc.AttachToBugByKey(r.Context(), userFrom(r.Context()),
			chi.URLParam(r, "projectKey"), chi.URLParam(r, "bugKey"), file, file.name, file.mime)
	})
}

// handleAttachment entrega o arquivo, para o agente de quem corrige ver a
// evidência.
func (s *Server) handleAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "attachmentID"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "anexo não encontrado")
		return
	}
	attachment, content, err := s.svc.OpenAttachment(r.Context(), userFrom(r.Context()), id)
	if err != nil {
		// Para quem está fora do projeto, o anexo não existe.
		if errors.Is(err, domain.ErrForbidden) {
			err = domain.ErrNotFound
		}
		s.fail(w, r, err)
		return
	}
	defer content.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	if attachment.Mime != "" {
		w.Header().Set("Content-Type", attachment.Mime)
	}
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(attachment.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", attachment.CreatedAt, content)
}

// upload é um arquivo recebido pela API.
type upload struct {
	multipart.File
	name string
	mime string
}

var _ io.Reader = upload{}

// receiveFile lê o campo "file" e entrega o arquivo a quem vai guardá-lo.
func (s *Server) receiveFile(w http.ResponseWriter, r *http.Request, save func(upload) (domain.Attachment, error)) {
	file, header, err := r.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("o arquivo passa do limite de %d MB", files.MaxSize>>20))
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_body", "envie o arquivo no campo \"file\" de um multipart/form-data")
		return
	}
	defer file.Close()

	attachment, err := save(upload{File: file, name: header.Filename, mime: header.Header.Get("Content-Type")})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, attachmentPayload(attachment))
}

func attachmentsPayload(attachments []domain.Attachment) []map[string]any {
	items := make([]map[string]any, 0, len(attachments))
	for _, attachment := range attachments {
		items = append(items, attachmentPayload(attachment))
	}
	return items
}

func attachmentPayload(attachment domain.Attachment) map[string]any {
	payload := map[string]any{
		"id":       attachment.ID,
		"filename": attachment.Filename,
		"mime":     attachment.Mime,
		"size":     attachment.Size,
		"download": fmt.Sprintf("/api/v1/attachments/%d", attachment.ID),
	}
	// Na documentação, quem envia a imagem precisa do trecho para pôr no texto.
	if attachment.OwnerType == "doc" {
		payload["markdown"] = docs.AttachmentMarkdown(attachment)
	}
	return payload
}
