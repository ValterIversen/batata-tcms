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
	// Behavior registra que o sistema passou a funcionar de outro jeito, a partir
	// de SystemVersion. Pede Note.
	Behavior      bool   `json:"behavior,omitempty"`
	SystemVersion string `json:"system_version,omitempty"`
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
	item["last_change"] = nil
	if change := page.LastChange; change.Number > 0 {
		item["last_change"] = map[string]any{
			"version": change.Number, "system_version": change.SystemVersion, "at": change.At.Format(time.RFC3339),
		}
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
			"at": proposal.CreatedAt.Format(time.RFC3339), "behavior": proposal.Behavior, "system_version": proposal.SystemVersion,
		}
	}
	writeJSON(w, http.StatusOK, payload)
}

// docFromRoute carrega o projeto e a página da URL. Em erro, já respondeu.
func (s *Server) docFromRoute(w http.ResponseWriter, r *http.Request) (domain.Project, domain.DocPage, []domain.DocVersion, bool) {
	ctx, user := r.Context(), userFrom(r.Context())
	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return project, domain.DocPage{}, nil, false
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "docID"), 10, 64)
	if err != nil {
		s.fail(w, r, domain.ErrNotFound)
		return project, domain.DocPage{}, nil, false
	}
	page, versions, err := s.svc.DocHistory(ctx, user, project.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return project, page, nil, false
	}
	return project, page, versions, true
}

// docVersionJSON é uma versão publicada, com as regras que ela mudou em relação
// à anterior.
func docVersionJSON(version domain.DocVersion, previous string, withBody bool) map[string]any {
	item := map[string]any{
		"version": version.Number, "title": version.Title, "tags": version.Tags, "note": version.Note,
		"behavior": version.Behavior, "system_version": version.SystemVersion,
		"author": version.AuthorName, "via": version.Via, "approved_by": version.ApprovedBy,
		"at": version.CreatedAt.Format(time.RFC3339), "rules": rulesJSON(docs.RuleChanges(previous, version.Body)),
	}
	if withBody {
		item["body"] = version.Body
	}
	return item
}

func rulesJSON(changes []domain.DocRuleChange) []map[string]any {
	items := make([]map[string]any, 0, len(changes))
	for _, change := range changes {
		items = append(items, map[string]any{"code": change.Code, "change": change.Kind, "before": change.Before, "after": change.After})
	}
	return items
}

// handleDocVersions lista as versões publicadas da página, da mais nova para a
// mais antiga. Com body=true vêm também os textos.
func (s *Server) handleDocVersions(w http.ResponseWriter, r *http.Request) {
	_, _, versions, ok := s.docFromRoute(w, r)
	if !ok {
		return
	}
	withBody := r.URL.Query().Get("body") == "true"
	items := make([]map[string]any, 0, len(versions))
	for i, version := range versions {
		previous := ""
		if i+1 < len(versions) {
			previous = versions[i+1].Body
		}
		items = append(items, docVersionJSON(version, previous, withBody))
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": items, "total": len(items)})
}

// handleDocVersion entrega uma versão antiga com o texto, para comparar o que o
// sistema fazia com o que ele faz hoje.
func (s *Server) handleDocVersion(w http.ResponseWriter, r *http.Request) {
	_, _, versions, ok := s.docFromRoute(w, r)
	if !ok {
		return
	}
	number, _ := strconv.ParseInt(chi.URLParam(r, "number"), 10, 64)
	for i, version := range versions {
		if version.Number != number {
			continue
		}
		previous := ""
		if i+1 < len(versions) {
			previous = versions[i+1].Body
		}
		writeJSON(w, http.StatusOK, docVersionJSON(version, previous, true))
		return
	}
	s.fail(w, r, domain.ErrNotFound)
}

// handleDocChanges é a linha do tempo: as mudanças no sistema registradas na
// documentação, da mais nova para a mais antiga.
func (s *Server) handleDocChanges(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())
	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	query := r.URL.Query()
	filter := domain.DocChangeFilter{
		Tag:           strings.ToLower(strings.TrimSpace(query.Get("tag"))),
		SystemVersion: strings.TrimSpace(query.Get("system_version")),
	}
	problems := &domain.ValidationError{}
	filter.From = parseDay(problems, "since", query.Get("since"), false)
	filter.To = parseDay(problems, "until", query.Get("until"), true)
	if problems.Any() {
		s.fail(w, r, problems)
		return
	}

	changes, err := s.svc.DocChanges(ctx, user, project.ID, filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pages, err := s.svc.ListDocs(ctx, user, project.ID, domain.DocFilter{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	paths := domain.DocPaths(pages)
	byID := make(map[int64]domain.DocPage, len(pages))
	for _, page := range pages {
		byID[page.ID] = page
	}

	under := domain.DocPathKey(query.Get("path"))
	items := []map[string]any{}
	for _, change := range changes {
		version := change.Version
		key := domain.DocPathKey(paths[version.PageID])
		if under != "" && key != under && !strings.HasPrefix(key, under+" / ") {
			continue
		}
		items = append(items, map[string]any{
			"doc_id": version.PageID, "path": paths[version.PageID], "url": s.docURL(r, project, byID[version.PageID]),
			"version": version.Number, "system_version": version.SystemVersion, "note": version.Note, "tags": version.Tags,
			"author": version.AuthorName, "via": version.Via, "at": version.CreatedAt.Format(time.RFC3339),
			"rules": rulesJSON(change.Rules),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"changes": items, "total": len(items)})
}

// parseDay lê uma data como 2026-12-31 ou com o horário completo. O fim de um
// período vale até o último segundo do dia.
func parseDay(problems *domain.ValidationError, field, value string, endOfDay bool) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	if at, err := time.Parse(time.RFC3339, value); err == nil {
		return at
	}
	day, err := time.ParseInLocation(time.DateOnly, value, time.Local)
	if err != nil {
		problems.Add(field, "err.invalid_date")
		return time.Time{}
	}
	if endOfDay {
		return day.AddDate(0, 0, 1).Add(-time.Second)
	}
	return day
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

// handleDocRules diz quais regras de negócio têm caso de teste. É por onde o
// agente descobre o que falta testar e com que tag criar cada caso.
func (s *Server) handleDocRules(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())
	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rules, unknown, err := s.svc.RuleCoverage(ctx, user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pages, err := s.svc.ListDocs(ctx, user, project.ID, domain.DocFilter{})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	paths := domain.DocPaths(pages)

	query := r.URL.Query()
	if tag := strings.ToLower(strings.TrimSpace(query.Get("tag"))); tag != "" {
		rules = slices.DeleteFunc(rules, func(rule domain.RuleCoverage) bool { return !slices.Contains(rule.Page.Tags, tag) })
		unknown = slices.DeleteFunc(unknown, func(rule domain.UnknownRule) bool { return !strings.HasPrefix(rule.Tag, tag+":") })
	}
	total, covered := len(rules), domain.CountCovered(rules)
	if only := query.Get("covered"); only != "" {
		rules = slices.DeleteFunc(rules, func(rule domain.RuleCoverage) bool { return rule.Covered() != (only == "true") })
	}

	items := make([]map[string]any, 0, len(rules))
	for _, rule := range rules {
		items = append(items, map[string]any{
			"code": rule.Code,
			"text": rule.Statement(),
			"tag":  rule.Tag(),
			"page": map[string]any{
				"id": rule.Page.ID, "path": paths[rule.Page.ID], "url": s.docURL(r, project, rule.Page) + "#" + rule.ID,
			},
			"covered":   rule.Covered(),
			"ambiguous": rule.Shared,
			"cases":     caseKeys(project, rule.Cases),
			"open_bugs": rule.OpenBugs,
		})
	}
	lost := make([]map[string]any, 0, len(unknown))
	for _, rule := range unknown {
		lost = append(lost, map[string]any{"tag": rule.Tag, "cases": caseKeys(project, rule.Cases)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": items, "total": total, "covered": covered, "unknown_tags": lost})
}

func caseKeys(project domain.Project, refs []domain.CaseRef) []string {
	keys := make([]string, 0, len(refs))
	for _, ref := range refs {
		keys = append(keys, domain.CaseKey(project.Key, ref.Seq))
	}
	return keys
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
