package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/docs"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// docPayload é uma página enviada pela API, no lugar dado pelo caminho.
type docPayload struct {
	Path string `json:"path,omitempty"`
	Body string `json:"body,omitempty"`
	// Tags ausente mantém as que a página já tem.
	Tags *[]string `json:"tags,omitempty"`
	Note string    `json:"note,omitempty"`
}

// docsRequest aceita uma página só ou uma lista, como nos casos e nos bugs.
type docsRequest struct {
	Docs []docPayload `json:"docs,omitempty"`
	docPayload
}

// handleDocList lista as páginas. Com body=true vêm também os textos, para o
// agente ler o módulo inteiro em um pedido só.
func (s *Server) handleDocList(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())

	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	query := r.URL.Query()
	withBody := query.Get("body") == "true"

	pages, err := s.svc.ListDocs(ctx, user, project.ID, domain.DocFilter{WithBody: withBody})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	paths := domain.DocPaths(pages)

	ordered := make([]domain.DocPage, 0, len(pages))
	for _, node := range domain.FlattenDocs(domain.BuildDocTree(pages)) {
		ordered = append(ordered, node.Page)
	}
	snippets := map[int64]string{}
	if text := strings.TrimSpace(query.Get("q")); text != "" {
		matches, err := s.svc.SearchDocs(ctx, user, project.ID, text, "")
		if err != nil {
			s.fail(w, r, err)
			return
		}
		ordered = ordered[:0]
		for _, match := range matches {
			ordered = append(ordered, match.Page)
			snippets[match.Page.ID] = match.Snippet
		}
	}

	tag := strings.ToLower(strings.TrimSpace(query.Get("tag")))
	under := domain.DocPathKey(query.Get("path"))
	items := []map[string]any{}
	for _, page := range ordered {
		key := domain.DocPathKey(paths[page.ID])
		if under != "" && key != under && !strings.HasPrefix(key, under+" / ") {
			continue
		}
		if tag != "" && !slices.Contains(page.Tags, tag) {
			continue
		}
		item := s.docSummary(r, project, page, paths[page.ID])
		if snippet, ok := snippets[page.ID]; ok {
			item["snippet"] = snippet
		}
		if withBody {
			item["body"] = page.Body
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"docs": items, "total": len(items)})
}

func (s *Server) docSummary(r *http.Request, project domain.Project, page domain.DocPage, path string) map[string]any {
	item := map[string]any{
		"id":           page.ID,
		"path":         path,
		"title":        page.Title,
		"tags":         page.Tags,
		"version":      page.Version,
		"pending":      page.Pending,
		"needs_review": page.Stale(time.Now()),
		"reviewed_at":  nil,
		"updated_at":   page.UpdatedAt.Format(time.RFC3339),
		"url":          s.docURL(r, project, page),
		"link":         docLink(project, page),
	}
	if !page.ReviewedAt.IsZero() {
		item["reviewed_at"] = page.ReviewedAt.Format(time.RFC3339)
	}
	return item
}

func (s *Server) docURL(r *http.Request, project domain.Project, page domain.DocPage) string {
	return s.link(r, "%s", docLink(project, page))
}

// docLink é o endereço para usar em um link dentro do texto de outra página.
func docLink(project domain.Project, page domain.DocPage) string {
	return "/projects/" + strconv.FormatInt(project.ID, 10) + "/docs/" + strconv.FormatInt(page.ID, 10)
}

// handleDoc entrega uma página com o texto e, se houver, a proposta que espera
// aprovação.
func (s *Server) handleDoc(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())

	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "docID"), 10, 64)
	if err != nil {
		s.fail(w, r, domain.ErrNotFound)
		return
	}
	page, err := s.svc.GetDoc(ctx, user, project.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pages, err := s.svc.ListDocs(ctx, user, project.ID, domain.DocFilter{Archived: page.Archived})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	paths := domain.DocPaths(pages)

	payload := s.docSummary(r, project, page, paths[page.ID])
	payload["body"] = page.Body
	payload["author"] = page.AuthorName
	payload["via"] = page.Via
	payload["archived"] = page.Archived
	children := []map[string]any{}
	for _, other := range pages {
		if other.ParentID != nil && *other.ParentID == page.ID {
			children = append(children, map[string]any{"id": other.ID, "path": paths[other.ID]})
		}
	}
	payload["children"] = children
	if page.Pending {
		_, proposal, err := s.svc.DocProposal(ctx, user, project.ID, page.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		payload["proposal"] = map[string]any{
			"body": proposal.Body, "tags": proposal.Tags, "note": proposal.Note, "author": proposal.AuthorName, "via": proposal.Via,
			"at": proposal.CreatedAt.Format(time.RFC3339),
		}
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleDocPropose guarda os textos como propostas. Publicar é decisão de uma
// pessoa, na tela.
func (s *Server) handleDocPropose(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body docsRequest
	if !readBody(w, r, &body) {
		return
	}
	payloads := body.Docs
	if len(payloads) == 0 {
		payloads = []docPayload{body.docPayload}
	}
	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	drafts := make([]service.DocDraft, 0, len(payloads))
	for _, payload := range payloads {
		drafts = append(drafts, service.DocDraft(payload))
	}
	results, err := s.svc.ProposeDocs(r.Context(), user, project.ID, drafts)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	proposed := 0
	items := make([]map[string]any, 0, len(results))
	for _, result := range results {
		status := "unchanged"
		if !result.Unchanged {
			status = "proposed"
			proposed++
		}
		items = append(items, map[string]any{
			"id": result.Page.ID, "path": result.Path, "status": status,
			"url": s.docURL(r, project, result.Page), "link": docLink(project, result.Page),
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{"docs": items, "proposed": proposed, "unchanged": len(items) - proposed})
}

// handleDocAttachment recebe uma imagem para usar no texto das páginas.
func (s *Server) handleDocAttachment(w http.ResponseWriter, r *http.Request) {
	project, err := s.svc.ProjectByKey(r.Context(), userFrom(r.Context()), chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.receiveFile(w, r, func(file upload) (domain.Attachment, error) {
		return s.svc.AttachToDocs(r.Context(), userFrom(r.Context()), project.ID, file, file.name, file.mime)
	})
}

// handleDocExport entrega a documentação em arquivos .md, para um agente ler do
// disco ou para guardar no repositório.
func (s *Server) handleDocExport(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	export, err := s.svc.DocExport(r.Context(), user, project.ID, project.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+docs.ZipName(project.Key)+`"`)
	if err := export.Write(w); err != nil {
		s.log.ErrorContext(r.Context(), "falha ao exportar a documentação", "erro", err)
	}
}
