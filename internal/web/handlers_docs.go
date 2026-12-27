package web

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/docs"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func docsPath(projectID int64) string { return projectPath(projectID) + "/docs" }

func docPath(projectID, pageID int64) string {
	return docsPath(projectID) + "/" + strconv.FormatInt(pageID, 10)
}

// docsFrame carrega a moldura das telas de documentação: o projeto e a árvore,
// com a página aberta em destaque.
func (s *Server) docsFrame(r *http.Request, user domain.User, project domain.Project, access domain.Access, current int64) (view.DocsFrame, error) {
	pages, err := s.svc.ListDocs(r.Context(), user, project.ID, domain.DocFilter{})
	if err != nil {
		return view.DocsFrame{}, err
	}
	return view.NewDocsFrame(project, access, pages, current), nil
}

// docFromRoute carrega o projeto e a página da URL. Em erro, já respondeu.
func (s *Server) docFromRoute(w http.ResponseWriter, r *http.Request, user domain.User) (domain.Project, domain.Access, domain.DocPage, bool) {
	project, access, err := s.projectFromRoute(r, user)
	if err != nil {
		s.fail(w, r, err)
		return project, access, domain.DocPage{}, false
	}
	pageID, err := idParam(r, "docID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return project, access, domain.DocPage{}, false
	}
	page, err := s.svc.GetDoc(r.Context(), user, project.ID, pageID)
	if err != nil {
		s.fail(w, r, err)
		return project, access, domain.DocPage{}, false
	}
	return project, access, page, true
}

// handleDocHome abre a documentação: a busca, o que espera uma pessoa e o que
// mudou por último.
func (s *Server) handleDocHome(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	frame, err := s.docsFrame(r, *p.User, project, access, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	data := view.DocHomeData{
		DocsFrame: frame,
		Query:     strings.TrimSpace(r.URL.Query().Get("q")),
		Tag:       r.URL.Query().Get("tag"),
		Now:       s.now(),
	}
	if r.URL.Query().Get("archived") != "" {
		data.ShowArchived = true
		data.Archived, err = s.svc.DocTree(r.Context(), *p.User, project.ID, true)
	} else if data.Query != "" || data.Tag != "" {
		data.Matches, err = s.svc.SearchDocs(r.Context(), *p.User, project.ID, data.Query, data.Tag)
	} else if data.Proposals, err = s.svc.DocProposals(r.Context(), *p.User, project.ID); err == nil {
		data.Changes, err = s.svc.DocChanges(r.Context(), *p.User, project.ID, domain.DocChangeFilter{})
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.DocHomePage(p, data))
}

func (s *Server) handleDocDetail(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, page, ok := s.docFromRoute(w, r, *p.User)
	if !ok {
		return
	}
	frame, err := s.docsFrame(r, *p.User, project, access, page.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	usage, err := s.svc.DocTagUsage(r.Context(), *p.User, project.ID, page.Tags)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rules, err := s.svc.DocRules(r.Context(), *p.User, page)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.DocDetailPage(p, view.DocDetailData{
		DocsFrame: frame, Page: page, Content: docs.Render(page.Body), Rules: rules, Usage: usage, Now: s.now(),
	}))
}

// handleDocRules mostra quais regras de negócio têm caso de teste.
func (s *Server) handleDocRules(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := view.RulesData{Tag: r.URL.Query().Get("tag")}
	if data.DocsFrame, err = s.docsFrame(r, *p.User, project, access, 0); err != nil {
		s.fail(w, r, err)
		return
	}
	if data.Rules, data.Unknown, err = s.svc.RuleCoverage(r.Context(), *p.User, project.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	if data.Tag != "" {
		data.Rules = slices.DeleteFunc(data.Rules, func(rule domain.RuleCoverage) bool { return !slices.Contains(rule.Page.Tags, data.Tag) })
		data.Unknown = slices.DeleteFunc(data.Unknown, func(rule domain.UnknownRule) bool { return !strings.HasPrefix(rule.Tag, data.Tag+":") })
	}
	s.render(w, r, view.RulesPage(p, data))
}

// handleDocNew abre o editor em branco ou com um dos modelos.
func (s *Server) handleDocNew(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	query := r.URL.Query()
	form := view.NewForm()
	form.Values["parent_id"] = query.Get("parent")
	form.Values["body"] = docs.Template(query.Get("template")).Body(p.T.Locale())
	s.renderDocForm(w, r, p, project, access, view.DocFormData{Form: form, Template: query.Get("template")})
}

// handleDocEdit abre o texto publicado ou, com ?proposal=1, a proposta, para a
// pessoa ajustar antes de publicar.
func (s *Server) handleDocEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, page, ok := s.docFromRoute(w, r, *p.User)
	if !ok {
		return
	}
	form := view.NewForm()
	form.Values["title"] = page.Title
	form.Values["body"] = page.Body
	form.Values["tags"] = strings.Join(page.Tags, ", ")
	form.Values["base"] = strconv.FormatInt(page.Version, 10)
	if page.ParentID != nil {
		form.Values["parent_id"] = strconv.FormatInt(*page.ParentID, 10)
	}

	if r.URL.Query().Get("proposal") != "" {
		_, proposal, err := s.svc.DocProposal(r.Context(), *p.User, project.ID, page.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		form.Values["body"] = proposal.Body
		form.Values["tags"] = strings.Join(proposal.Tags, ", ")
		form.Values["note"] = proposal.Note
		form.Values["proposal"] = strconv.FormatInt(proposal.ID, 10)
		if proposal.Behavior {
			form.Values["behavior"] = "1"
			form.Values["system_version"] = proposal.SystemVersion
		}
	}
	s.renderDocForm(w, r, p, project, access, view.DocFormData{Form: form, Page: &page})
}

func (s *Server) renderDocForm(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, access domain.Access, data view.DocFormData) {
	if !access.Can(domain.WriteDocs) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}
	var current int64
	if data.Page != nil {
		current = data.Page.ID
	}
	var err error
	if data.DocsFrame, err = s.docsFrame(r, *p.User, project, access, current); err != nil {
		s.fail(w, r, err)
		return
	}
	registry, err := s.svc.ListTags(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data.Tags = domain.SuggestTags(domain.ModuleTags(registry))
	if data.Versions, err = s.svc.ListVersions(r.Context(), *p.User, project.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.DocFormPage(p, data))
}

func docInputFromForm(r *http.Request) (service.DocInput, view.Form) {
	form := view.FormFrom(formValues(r, "title", "tags", "note", "parent_id", "base", "proposal", "behavior", "system_version"))
	// O espaço no começo de uma linha é formatação no Markdown.
	form.Values["body"] = r.FormValue("body")

	in := service.DocInput{
		Title: form.Value("title"), Body: form.Value("body"), Tags: form.Value("tags"), Note: form.Value("note"),
		Behavior: form.Value("behavior") != "", SystemVersion: form.Value("system_version"),
	}
	if id, err := formID(r, "parent_id"); err == nil {
		in.ParentID = &id
	}
	in.Base, _ = strconv.ParseInt(form.Value("base"), 10, 64)
	in.ProposalID, _ = strconv.ParseInt(form.Value("proposal"), 10, 64)
	return in, form
}

func (s *Server) handleDocCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	in, form := docInputFromForm(r)

	id, err := s.svc.CreateDoc(r.Context(), *p.User, project.ID, in)
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderDocForm(w, r, p, project, access, view.DocFormData{Form: form.WithValidation(err)})
			return
		}
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "success", "docs.saved")
	http.Redirect(w, r, docPath(project.ID, id), http.StatusSeeOther)
}

func (s *Server) handleDocUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, page, ok := s.docFromRoute(w, r, *p.User)
	if !ok {
		return
	}
	in, form := docInputFromForm(r)

	if err := s.svc.UpdateDoc(r.Context(), *p.User, project.ID, page.ID, in); err != nil {
		var verr *domain.ValidationError
		if !errors.As(err, &verr) {
			s.fail(w, r, err)
			return
		}
		data := view.DocFormData{Form: form.WithValidation(err), Page: &page}
		// Alguém publicou enquanto a pessoa escrevia. O texto dela continua na
		// tela, ao lado do que mudou, e salvar de novo passa a valer.
		if form.HasError("base") {
			data.Conflict = docs.Diff(page.Body, in.Body)
			data.Form.Values["base"] = strconv.FormatInt(page.Version, 10)
		}
		s.renderDocForm(w, r, p, project, access, data)
		return
	}
	s.setFlash(w, "success", "docs.saved")
	http.Redirect(w, r, docPath(project.ID, page.ID), http.StatusSeeOther)
}

// handleDocPreview devolve o texto como ele vai ficar, para o editor.
func (s *Server) handleDocPreview(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	_, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.WriteDocs) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}
	s.render(w, r, view.DocBody(docs.Render(r.FormValue("body"))))
}

// handleDocAttach recebe a imagem colada no editor e devolve o Markdown dela.
func (s *Server) handleDocAttach(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.renderStatus(w, r, http.StatusBadRequest)
		return
	}
	defer file.Close()

	attachment, err := s.svc.AttachToDocs(r.Context(), *p.User, project.ID, file, header.Filename, header.Header.Get("Content-Type"))
	var verr *domain.ValidationError
	if errors.As(err, &verr) {
		http.Error(w, p.T.T(firstErrorKey(verr)), http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(docs.AttachmentMarkdown(attachment)))
}

// docAction roda uma ação de um clique sobre a página da URL e volta para onde
// back disser.
func (s *Server) docAction(w http.ResponseWriter, r *http.Request, messageKey string, back func(projectID, pageID int64) string, action func(ctx context.Context, user domain.User, projectID, pageID int64) error) {
	p := s.page(w, r)

	project, _, page, ok := s.docFromRoute(w, r, *p.User)
	if !ok {
		return
	}
	if err := action(r.Context(), *p.User, project.ID, page.ID); err != nil {
		s.flashValidationOrFail(w, r, err, docPath(project.ID, page.ID))
		return
	}
	s.setFlash(w, "success", messageKey)
	s.redirectOrNoContent(w, r, back(project.ID, page.ID))
}

// docHome é o destino das ações que tiram a página da tela.
func docHome(projectID, _ int64) string { return docsPath(projectID) }

// handleDocMove atende o arrastar e soltar: sem parent_id, a página vai para o
// primeiro nível.
func (s *Server) handleDocMove(w http.ResponseWriter, r *http.Request) {
	var parentID *int64
	if id, err := formID(r, "parent_id"); err == nil {
		parentID = &id
	}
	s.docAction(w, r, "docs.moved", docPath, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.MoveDoc(ctx, user, projectID, pageID, parentID)
	})
}

func (s *Server) handleDocShift(w http.ResponseWriter, r *http.Request) {
	down := r.FormValue("direction") == "down"
	s.docAction(w, r, "docs.moved", docPath, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.ShiftDoc(ctx, user, projectID, pageID, down)
	})
}

func (s *Server) handleDocReview(w http.ResponseWriter, r *http.Request) {
	s.docAction(w, r, "docs.reviewed_ok", docPath, s.svc.ReviewDoc)
}

func (s *Server) handleDocArchive(w http.ResponseWriter, r *http.Request) {
	s.docAction(w, r, "docs.archived_ok", docHome, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.SetDocArchived(ctx, user, projectID, pageID, true)
	})
}

func (s *Server) handleDocRestore(w http.ResponseWriter, r *http.Request) {
	s.docAction(w, r, "docs.restored_ok", docPath, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.SetDocArchived(ctx, user, projectID, pageID, false)
	})
}

func (s *Server) handleDocDelete(w http.ResponseWriter, r *http.Request) {
	s.docAction(w, r, "docs.deleted", docHome, s.svc.DeleteDoc)
}

// handleDocHistory mostra as versões e o que mudou em uma delas, comparada com a
// anterior ou com outra que a pessoa escolher. Com ?rule=rn-02, mostra só a
// história daquela regra.
func (s *Server) handleDocHistory(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, page, ok := s.docFromRoute(w, r, *p.User)
	if !ok {
		return
	}
	_, versions, err := s.svc.DocHistory(r.Context(), *p.User, project.ID, page.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	query := r.URL.Query()
	data := view.DocHistoryData{Page: page, Versions: versions, Rules: docs.AllRules(versions)}
	if data.DocsFrame, err = s.docsFrame(r, *p.User, project, access, page.ID); err != nil {
		s.fail(w, r, err)
		return
	}

	if rule := query.Get("rule"); rule != "" {
		at := slices.IndexFunc(data.Rules, func(known domain.DocRule) bool { return known.ID == rule })
		if at < 0 {
			s.renderStatus(w, r, http.StatusNotFound)
			return
		}
		data.Rule = &data.Rules[at]
		data.RuleSteps = docs.RuleHistory(versions, rule)
		s.render(w, r, view.DocHistoryPage(p, data))
		return
	}

	number, _ := strconv.ParseInt(query.Get("version"), 10, 64)
	compare, _ := strconv.ParseInt(query.Get("compare"), 10, 64)
	for i, version := range versions {
		if version.Number != number && (number != 0 || i != 0) {
			continue
		}
		data.Selected = &versions[i]
		data.Content = docs.Render(version.Body)
		previous := domain.DocVersion{Title: version.Title}
		if i+1 < len(versions) {
			previous = versions[i+1]
		}
		after := version
		if at := slices.IndexFunc(versions, func(other domain.DocVersion) bool { return other.Number == compare }); at >= 0 && compare != version.Number {
			data.Compare = &versions[at]
			// A comparação vai sempre da mais antiga para a mais nova.
			previous = versions[at]
			if previous.Number > after.Number {
				previous, after = after, previous
			}
		}
		data.Changes = view.NewDocChanges(previous, after).Linked(project.ID, page.ID)
	}
	if data.Selected == nil && number != 0 {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	s.render(w, r, view.DocHistoryPage(p, data))
}

// handleDocChanges é a linha do tempo: as mudanças no sistema registradas nas
// páginas, com filtros por período, versão do sistema e módulo.
func (s *Server) handleDocChanges(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	query := r.URL.Query()
	data := view.DocChangesData{Period: domain.PeriodAll, Tag: query.Get("tag"), Version: query.Get("version")}
	if value := query.Get("period"); value != "" {
		data.Period = domain.ParseReportPeriod(value)
	}
	if data.DocsFrame, err = s.docsFrame(r, *p.User, project, access, 0); err != nil {
		s.fail(w, r, err)
		return
	}
	// As opções dos filtros saem de todas as mudanças, e não só das filtradas.
	if data.All, err = s.svc.DocChanges(r.Context(), *p.User, project.ID, domain.DocChangeFilter{}); err != nil {
		s.fail(w, r, err)
		return
	}
	filter := domain.DocChangeFilter{Tag: data.Tag, SystemVersion: data.Version, From: data.Period.Since(s.now())}
	for _, change := range data.All {
		if filter.Matches(change.Version) {
			data.Changes = append(data.Changes, change)
		}
	}
	s.render(w, r, view.DocChangesPage(p, data))
}

func (s *Server) handleDocVersionRestore(w http.ResponseWriter, r *http.Request) {
	number, err := idParam(r, "number")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}
	note := s.page(w, r).T.T("docs.restored_note", number)
	s.docAction(w, r, "docs.version_restored", docPath, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.RestoreDocVersion(ctx, user, projectID, pageID, number, note)
	})
}

// handleDocProposal mostra o que a proposta muda, para uma pessoa decidir.
func (s *Server) handleDocProposal(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, page, ok := s.docFromRoute(w, r, *p.User)
	if !ok {
		return
	}
	_, proposal, err := s.svc.DocProposal(r.Context(), *p.User, project.ID, page.ID)
	if errors.Is(err, domain.ErrNotFound) {
		// Outra pessoa já decidiu: a página é o melhor lugar para voltar.
		http.Redirect(w, r, docPath(project.ID, page.ID), http.StatusSeeOther)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := view.DocProposalData{
		Page:     page,
		Proposal: proposal,
		Content:  docs.Render(proposal.Body),
		Changes:  view.NewDocChanges(domain.DocVersion{Title: page.Title, Body: page.Body, Tags: page.Tags}, proposal),
	}
	if data.DocsFrame, err = s.docsFrame(r, *p.User, project, access, page.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.DocProposalPage(p, data))
}

func (s *Server) handleDocApprove(w http.ResponseWriter, r *http.Request) {
	proposalID, _ := formID(r, "proposal")
	s.docAction(w, r, "docs.approved", docPath, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.ApproveDoc(ctx, user, projectID, pageID, proposalID)
	})
}

func (s *Server) handleDocDiscard(w http.ResponseWriter, r *http.Request) {
	proposalID, _ := formID(r, "proposal")
	s.docAction(w, r, "docs.discarded", docHome, func(ctx context.Context, user domain.User, projectID, pageID int64) error {
		return s.svc.DiscardDoc(ctx, user, projectID, pageID, proposalID)
	})
}

// handleDocExport baixa a documentação em arquivos .md.
func (s *Server) handleDocExport(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	export, err := s.svc.DocExport(r.Context(), *p.User, project.ID, p.T.T("docs.title")+" · "+project.Name)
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
