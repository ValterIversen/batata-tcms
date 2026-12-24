package service

import (
	"context"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/valteriversen/batata-tcms/internal/docs"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// DocInput é o que a pessoa preenche ao escrever uma página.
type DocInput struct {
	ParentID *int64
	Title    string
	Body     string
	Tags     string
	// Note diz o que mudou, para o histórico.
	Note string
	// Behavior registra que o sistema testado passou a funcionar de outro jeito,
	// a partir de SystemVersion, e não só que o texto mudou.
	Behavior      bool
	SystemVersion string
	// Base é a versão que estava na tela quando a edição começou.
	Base int64
	// ProposalID é a proposta que a pessoa ajustou antes de publicar.
	ProposalID int64
}

func (in DocInput) validate() error {
	v := &domain.ValidationError{}
	if strings.TrimSpace(in.Title) == "" {
		v.Add("title", "err.required")
	}
	if utf8.RuneCountInString(in.Body) > domain.MaxDocBody {
		v.Add("body", "err.doc_too_long")
	}
	checkDocChange(v, in.Behavior, in.Note, in.SystemVersion)
	return v.OrNil()
}

// checkDocChange confere a mudança no sistema: a linha do tempo só serve se disser
// o que mudou.
func checkDocChange(v *domain.ValidationError, behavior bool, note, systemVersion string) {
	if behavior && strings.TrimSpace(note) == "" {
		v.Add("note", "err.doc_change_note")
	}
	if utf8.RuneCountInString(strings.TrimSpace(systemVersion)) > domain.MaxSystemVersion {
		v.Add("system_version", "err.doc_system_version_long")
	}
}

// docContent prepara o texto para ser guardado, em nome de quem age.
func docContent(actor domain.User, title, body, tags, note string) store.DocContent {
	title = strings.TrimSpace(title)
	return store.DocContent{
		Title:    title,
		Body:     docs.Clean(title, body),
		Tags:     docTags(tags),
		Note:     strings.TrimSpace(note),
		AuthorID: &actor.ID,
		Via:      actor.Via,
	}
}

// withChange marca o texto como uma mudança no sistema.
func withChange(content store.DocContent, behavior bool, systemVersion string) store.DocContent {
	content.Behavior = behavior
	content.SystemVersion = strings.TrimSpace(systemVersion)
	return content
}

// docTags deixa as tags em ordem alfabética, para a comparação entre versões não
// acusar mudança só porque a ordem é outra.
func docTags(raw string) []string {
	tags := domain.NormalizeTags(raw)
	slices.Sort(tags)
	return tags
}

// sameDoc diz se não há o que gravar: o texto é o publicado e ninguém marcou uma
// mudança no sistema. Quem esqueceu de marcar pode publicar o mesmo texto de novo,
// agora como mudança.
func sameDoc(page domain.DocPage, content store.DocContent) bool {
	return !content.Behavior && page.Title == content.Title && page.Body == content.Body && slices.Equal(page.Tags, content.Tags)
}

func docError(field, message string) error {
	v := &domain.ValidationError{}
	v.Add(field, message)
	return v
}

// requireDocument confere se a pessoa pode escrever na documentação.
func (s *Services) requireDocument(ctx context.Context, actor domain.User, projectID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanDocument() {
		return domain.ErrForbidden
	}
	return nil
}

// DocTree devolve a árvore de páginas do projeto, sem os textos.
func (s *Services) DocTree(ctx context.Context, actor domain.User, projectID int64, archived bool) ([]*domain.DocNode, error) {
	pages, err := s.ListDocs(ctx, actor, projectID, domain.DocFilter{Archived: archived})
	if err != nil {
		return nil, err
	}
	return domain.BuildDocTree(pages), nil
}

func (s *Services) ListDocs(ctx context.Context, actor domain.User, projectID int64, filter domain.DocFilter) ([]domain.DocPage, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListDocs(ctx, projectID, filter)
}

// SearchDocs procura no título, no texto e nas tags das páginas publicadas.
func (s *Services) SearchDocs(ctx context.Context, actor domain.User, projectID int64, query, tag string) ([]domain.DocMatch, error) {
	pages, err := s.ListDocs(ctx, actor, projectID, domain.DocFilter{WithBody: true})
	if err != nil {
		return nil, err
	}
	pages = slices.DeleteFunc(pages, func(page domain.DocPage) bool {
		return !page.Published() || (tag != "" && !slices.Contains(page.Tags, tag))
	})
	if strings.TrimSpace(query) != "" {
		return domain.SearchDocs(pages, query), nil
	}
	matches := make([]domain.DocMatch, 0, len(pages))
	for _, page := range pages {
		matches = append(matches, domain.DocMatch{Page: page})
	}
	return matches, nil
}

// GetDoc devolve a página com o texto publicado. Fora do projeto da URL, ela não
// existe.
func (s *Services) GetDoc(ctx context.Context, actor domain.User, projectID, pageID int64) (domain.DocPage, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return domain.DocPage{}, err
	}
	page, err := s.store.GetDoc(ctx, pageID)
	if err != nil {
		return domain.DocPage{}, err
	}
	if page.ProjectID != projectID {
		return domain.DocPage{}, domain.ErrNotFound
	}
	return page, nil
}

// writableDoc carrega a página para uma alteração. Arquivada, ela só pode ser
// restaurada ou excluída.
func (s *Services) writableDoc(ctx context.Context, actor domain.User, projectID, pageID int64) (domain.DocPage, error) {
	if err := s.requireDocument(ctx, actor, projectID); err != nil {
		return domain.DocPage{}, err
	}
	page, err := s.GetDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return domain.DocPage{}, err
	}
	if page.Archived {
		return domain.DocPage{}, docError("doc", "err.doc_archived")
	}
	return page, nil
}

// checkDocPlace confere se a página pode ficar dentro do pai pedido: ele existe,
// não está dentro dela e não tem outra com o mesmo título. Sem títulos repetidos,
// o caminho "Checkout / Cupom" é sempre uma página só.
func (s *Services) checkDocPlace(ctx context.Context, projectID, pageID int64, parentID *int64, title string) error {
	pages, err := s.store.ListDocs(ctx, projectID, domain.DocFilter{})
	if err != nil {
		return err
	}
	if parentID != nil {
		if !slices.ContainsFunc(pages, func(page domain.DocPage) bool { return page.ID == *parentID }) {
			return docError("parent_id", "err.not_found")
		}
		if pageID != 0 && domain.DocDescendants(pages, pageID)[*parentID] {
			return docError("parent_id", "err.doc_cycle")
		}
	}
	for _, page := range pages {
		if page.ID != pageID && sameParent(page.ParentID, parentID) && domain.Fold(page.Title) == domain.Fold(strings.TrimSpace(title)) {
			return docError("title", "err.doc_title_taken")
		}
	}
	return nil
}

func sameParent(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// CreateDoc publica uma página nova.
func (s *Services) CreateDoc(ctx context.Context, actor domain.User, projectID int64, in DocInput) (int64, error) {
	if err := s.requireDocument(ctx, actor, projectID); err != nil {
		return 0, err
	}
	if err := in.validate(); err != nil {
		return 0, err
	}
	if err := s.checkDocPlace(ctx, projectID, 0, in.ParentID, in.Title); err != nil {
		return 0, err
	}
	content := withChange(docContent(actor, in.Title, in.Body, in.Tags, in.Note), in.Behavior, in.SystemVersion)
	return s.store.CreateDoc(ctx, projectID, in.ParentID, content, s.now())
}

// UpdateDoc publica uma nova versão do texto. Sem mudança, nada é gravado.
func (s *Services) UpdateDoc(ctx context.Context, actor domain.User, projectID, pageID int64, in DocInput) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	if in.ProposalID != 0 {
		if _, err := s.docProposal(ctx, page, in.ProposalID); err != nil {
			return err
		}
	}
	if err := s.checkDocPlace(ctx, projectID, pageID, in.ParentID, in.Title); err != nil {
		return err
	}
	// Duas pessoas editando a mesma página: quem salva depois precisa ver o que
	// mudou, em vez de apagar o trabalho da outra.
	if in.Base != page.Version {
		return docError("base", "err.doc_changed")
	}

	if !sameParent(page.ParentID, in.ParentID) {
		if err := s.store.MoveDoc(ctx, projectID, pageID, in.ParentID); err != nil {
			return err
		}
	}
	content := withChange(docContent(actor, in.Title, in.Body, in.Tags, in.Note), in.Behavior, in.SystemVersion)
	if page.Published() && sameDoc(page, content) {
		if in.ProposalID != 0 {
			return s.store.DeleteDocProposal(ctx, pageID)
		}
		return nil
	}
	if err := s.store.PublishDoc(ctx, page, content, in.ProposalID != 0, s.now()); err != nil {
		return err
	}
	return s.publishDocParents(ctx, in.ParentID, content)
}

// publishDocParents publica as páginas de cima que só existem para organizar esta
// e nunca tiveram texto. Quem aprovou a de dentro aprovou o lugar dela.
func (s *Services) publishDocParents(ctx context.Context, parentID *int64, content store.DocContent) error {
	for parentID != nil {
		parent, err := s.store.GetDoc(ctx, *parentID)
		if err != nil {
			return err
		}
		if parent.Published() || parent.Pending {
			return nil
		}
		empty := store.DocContent{Title: parent.Title, AuthorID: content.AuthorID, Via: content.Via}
		if err := s.store.PublishDoc(ctx, parent, empty, false, s.now()); err != nil {
			return err
		}
		parentID = parent.ParentID
	}
	return nil
}

// MoveDoc leva a página, com as de dentro, para outro lugar da árvore.
func (s *Services) MoveDoc(ctx context.Context, actor domain.User, projectID, pageID int64, parentID *int64) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	if err := s.checkDocPlace(ctx, projectID, pageID, parentID, page.Title); err != nil {
		return err
	}
	return s.store.MoveDoc(ctx, projectID, pageID, parentID)
}

// ShiftDoc sobe ou desce a página entre as vizinhas: a ordem é a de leitura.
func (s *Services) ShiftDoc(ctx context.Context, actor domain.User, projectID, pageID int64, down bool) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	pages, err := s.store.ListDocs(ctx, projectID, domain.DocFilter{})
	if err != nil {
		return err
	}

	siblings := []int64{}
	for _, other := range pages {
		if sameParent(other.ParentID, page.ParentID) {
			siblings = append(siblings, other.ID)
		}
	}
	from := slices.Index(siblings, pageID)
	to := from - 1
	if down {
		to = from + 1
	}
	if from < 0 || to < 0 || to >= len(siblings) {
		return nil
	}
	siblings[from], siblings[to] = siblings[to], siblings[from]
	return s.store.OrderDocs(ctx, page.ParentID, siblings)
}

// ReviewDoc registra que a pessoa conferiu a página e ela continua certa.
func (s *Services) ReviewDoc(ctx context.Context, actor domain.User, projectID, pageID int64) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	if !page.Published() {
		return domain.ErrNotFound
	}
	return s.store.ReviewDoc(ctx, pageID, actor.ID, s.now())
}

// SetDocArchived arquiva ou restaura a página com tudo que está dentro dela.
func (s *Services) SetDocArchived(ctx context.Context, actor domain.User, projectID, pageID int64, archived bool) error {
	if err := s.requireEdit(ctx, actor, projectID); err != nil {
		return err
	}
	page, err := s.GetDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	if archived {
		return s.store.ArchiveDoc(ctx, pageID, s.now())
	}
	if !page.Archived {
		return nil
	}

	if page.ParentID != nil {
		parent, err := s.store.GetDoc(ctx, *page.ParentID)
		if err != nil {
			return err
		}
		// Restaurar só a de dentro a deixaria escondida sob uma arquivada.
		if parent.Archived {
			return docError("doc", "err.doc_parent_archived")
		}
	}
	if err := s.checkDocPlace(ctx, projectID, pageID, page.ParentID, page.Title); err != nil {
		return err
	}
	return s.store.RestoreDoc(ctx, pageID)
}

// DeleteDoc apaga de vez uma página arquivada, com o histórico e as de dentro.
func (s *Services) DeleteDoc(ctx context.Context, actor domain.User, projectID, pageID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}
	page, err := s.GetDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	if !page.Archived {
		return docError("doc", "err.archive_first")
	}
	return s.store.DeleteDoc(ctx, pageID)
}

// DocHistory lista as versões publicadas da página.
func (s *Services) DocHistory(ctx context.Context, actor domain.User, projectID, pageID int64) (domain.DocPage, []domain.DocVersion, error) {
	page, err := s.GetDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return domain.DocPage{}, nil, err
	}
	versions, err := s.store.ListDocVersions(ctx, pageID)
	return page, versions, err
}

// DocChanges monta a linha do tempo do projeto: as mudanças no sistema
// registradas na documentação, da mais nova para a mais antiga, com as regras de
// negócio que cada uma alterou.
func (s *Services) DocChanges(ctx context.Context, actor domain.User, projectID int64, filter domain.DocChangeFilter) ([]domain.DocChange, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	rows, err := s.store.ListDocChanges(ctx, projectID)
	if err != nil {
		return nil, err
	}
	changes := []domain.DocChange{}
	for _, row := range rows {
		if filter.Matches(row.Version) {
			changes = append(changes, domain.DocChange{Version: row.Version, Rules: docs.RuleChanges(row.Previous, row.Version.Body)})
		}
	}
	return changes, nil
}

// RestoreDocVersion publica de novo um texto antigo, como uma versão a mais: o
// histórico nunca anda para trás.
func (s *Services) RestoreDocVersion(ctx context.Context, actor domain.User, projectID, pageID, number int64, note string) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	versions, err := s.store.ListDocVersions(ctx, pageID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(versions, func(version domain.DocVersion) bool { return version.Number == number })
	if at < 0 {
		return domain.ErrNotFound
	}
	old := versions[at]
	return s.UpdateDoc(ctx, actor, projectID, pageID, DocInput{
		ParentID: page.ParentID, Title: old.Title, Body: old.Body, Tags: strings.Join(old.Tags, ","),
		Note: note, Base: page.Version,
	})
}

// DocDraft é um texto vindo da API, com o lugar da página pelo caminho.
type DocDraft struct {
	// Path é o caminho, como "Checkout / Cupom". O que faltar é criado.
	Path string
	Body string
	// Tags nulo mantém as que a página já tem.
	Tags          *[]string
	Note          string
	Behavior      bool
	SystemVersion string
}

// DocDraftResult diz o que aconteceu com cada texto enviado, na mesma ordem.
type DocDraftResult struct {
	Page domain.DocPage
	Path string
	// Unchanged marca um texto igual ao publicado, que não virou proposta.
	Unchanged bool
}

// ProposeDocs guarda textos à espera de aprovação: o que uma IA ou um pipeline
// escreve só vale depois que uma pessoa lê. Tudo é conferido antes; se um tiver
// problema, nenhum entra.
func (s *Services) ProposeDocs(ctx context.Context, actor domain.User, projectID int64, drafts []DocDraft) ([]DocDraftResult, error) {
	if err := s.requireDocument(ctx, actor, projectID); err != nil {
		return nil, err
	}
	pages, err := s.store.ListDocs(ctx, projectID, domain.DocFilter{WithBody: true})
	if err != nil {
		return nil, err
	}
	paths := domain.DocPaths(pages)
	known := make(map[string]domain.DocPage, len(pages))
	for _, page := range pages {
		known[domain.DocPathKey(paths[page.ID])] = page
	}

	problems := &domain.ValidationError{}
	for i, draft := range drafts {
		if err := collectErrors(problems, "docs", i, len(drafts), s.checkDocDraft(ctx, actor, draft, known)); err != nil {
			return nil, err
		}
	}
	if problems.Any() {
		return nil, problems
	}

	results := make([]DocDraftResult, 0, len(drafts))
	for _, draft := range drafts {
		page, err := s.ensureDoc(ctx, projectID, known, draft.Path)
		if err != nil {
			return results, err
		}
		tags := strings.Join(page.Tags, ",")
		if draft.Tags != nil {
			tags = strings.Join(*draft.Tags, ",")
		}
		content := withChange(docContent(actor, page.Title, draft.Body, tags, draft.Note), draft.Behavior, draft.SystemVersion)
		result := DocDraftResult{Page: page, Path: strings.Join(domain.SuitePath(draft.Path), " / ")}
		if page.Published() && sameDoc(page, content) {
			result.Unchanged = true
		} else if err := s.store.ProposeDoc(ctx, page, content, s.now()); err != nil {
			return results, err
		}
		results = append(results, result)
	}
	return results, nil
}

func (s *Services) checkDocDraft(ctx context.Context, actor domain.User, draft DocDraft, known map[string]domain.DocPage) error {
	v := &domain.ValidationError{}
	if len(domain.SuitePath(draft.Path)) == 0 {
		v.Add("path", "err.required")
	}
	if strings.TrimSpace(draft.Body) == "" {
		v.Add("body", "err.required")
	}
	if utf8.RuneCountInString(draft.Body) > domain.MaxDocBody {
		v.Add("body", "err.doc_too_long")
	}
	checkDocChange(v, draft.Behavior, draft.Note, draft.SystemVersion)

	// Mandar de novo troca a própria proposta. A de outra pessoa precisa ser
	// resolvida antes, senão o texto dela sumiria sem ninguém ler.
	if page, ok := known[domain.DocPathKey(draft.Path)]; ok && page.Pending {
		proposal, err := s.store.GetDocProposal(ctx, page.ID)
		if err != nil {
			return err
		}
		if proposal.AuthorID == nil || *proposal.AuthorID != actor.ID {
			v.Add("path", "err.doc_pending")
		}
	}
	return v.OrNil()
}

// ensureDoc devolve a página do caminho. As que faltarem são criadas sem texto
// publicado.
func (s *Services) ensureDoc(ctx context.Context, projectID int64, known map[string]domain.DocPage, path string) (domain.DocPage, error) {
	if page, ok := known[domain.DocPathKey(path)]; ok {
		return page, nil
	}
	var page domain.DocPage
	var parentID *int64
	names := domain.SuitePath(path)
	for i, name := range names {
		key := domain.DocPathKey(strings.Join(names[:i+1], " / "))
		found, ok := known[key]
		if !ok {
			id, err := s.store.CreateDocDraft(ctx, projectID, parentID, name, s.now())
			if err != nil {
				return domain.DocPage{}, err
			}
			if found, err = s.store.GetDoc(ctx, id); err != nil {
				return domain.DocPage{}, err
			}
			known[key] = found
		}
		page = found
		parentID = &found.ID
	}
	return page, nil
}

// DocProposal devolve a página e a proposta que espera aprovação.
func (s *Services) DocProposal(ctx context.Context, actor domain.User, projectID, pageID int64) (domain.DocPage, domain.DocVersion, error) {
	page, err := s.GetDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return domain.DocPage{}, domain.DocVersion{}, err
	}
	proposal, err := s.store.GetDocProposal(ctx, pageID)
	return page, proposal, err
}

// DocProposals lista o que espera aprovação no projeto.
func (s *Services) DocProposals(ctx context.Context, actor domain.User, projectID int64) ([]domain.DocVersion, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListDocProposals(ctx, projectID)
}

// docProposal confere se a proposta ainda é a que a pessoa leu: quem escreveu
// pode ter mandado outra enquanto isso.
func (s *Services) docProposal(ctx context.Context, page domain.DocPage, proposalID int64) (domain.DocVersion, error) {
	proposal, err := s.store.GetDocProposal(ctx, page.ID)
	if err != nil && !errIsNotFound(err) {
		return domain.DocVersion{}, err
	}
	if err != nil || proposal.ID != proposalID {
		return domain.DocVersion{}, docError("proposal", "err.doc_proposal_changed")
	}
	return proposal, nil
}

// ApproveDoc publica a proposta como está.
func (s *Services) ApproveDoc(ctx context.Context, actor domain.User, projectID, pageID, proposalID int64) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	proposal, err := s.docProposal(ctx, page, proposalID)
	if err != nil {
		return err
	}
	if err := s.store.ApproveDoc(ctx, page, proposal, actor.ID, s.now()); err != nil {
		return err
	}
	return s.publishDocParents(ctx, page.ParentID, store.DocContent{AuthorID: proposal.AuthorID, Via: proposal.Via})
}

// DiscardDoc joga a proposta fora. Uma página que só existia por causa dela sai
// junto, e o mesmo vale para as de cima.
func (s *Services) DiscardDoc(ctx context.Context, actor domain.User, projectID, pageID, proposalID int64) error {
	page, err := s.writableDoc(ctx, actor, projectID, pageID)
	if err != nil {
		return err
	}
	if _, err := s.docProposal(ctx, page, proposalID); err != nil {
		return err
	}
	if err := s.store.DeleteDocProposal(ctx, pageID); err != nil {
		return err
	}

	for id := &pageID; id != nil; {
		pages, err := s.store.ListDocs(ctx, projectID, domain.DocFilter{})
		if err != nil {
			return err
		}
		// Uma página arquivada dentro dela também conta: excluir a levaria junto.
		archived, err := s.store.ListDocs(ctx, projectID, domain.DocFilter{Archived: true})
		if err != nil {
			return err
		}
		pages = append(pages, archived...)
		at := slices.IndexFunc(pages, func(page domain.DocPage) bool { return page.ID == *id })
		if at < 0 || pages[at].Published() || pages[at].Pending || len(domain.DocDescendants(pages, *id)) > 1 {
			return nil
		}
		if err := s.store.DeleteDoc(ctx, *id); err != nil {
			return err
		}
		id = pages[at].ParentID
	}
	return nil
}

// DocsForTags devolve as páginas do módulo de um caso ou de um bug.
func (s *Services) DocsForTags(ctx context.Context, actor domain.User, projectID int64, tags []string) ([]domain.DocPage, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListDocsByTags(ctx, projectID, tags)
}

// DocTagUsage diz quantos casos e bugs em aberto existem em cada tag da página.
func (s *Services) DocTagUsage(ctx context.Context, actor domain.User, projectID int64, tags []string) ([]domain.DocTagUsage, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.DocTagUsage(ctx, projectID, tags)
}

// AttachToDocs guarda uma imagem da documentação. Ela é do projeto, e não da
// página: a página nova ainda nem existe quando a imagem é colada no texto.
func (s *Services) AttachToDocs(ctx context.Context, actor domain.User, projectID int64, r io.Reader, filename, mime string) (domain.Attachment, error) {
	if err := s.requireDocument(ctx, actor, projectID); err != nil {
		return domain.Attachment{}, err
	}
	return s.saveAttachment(ctx, actor, "doc", projectID, r, filename, mime)
}

// DocExport prepara as páginas publicadas para baixar em arquivos .md.
func (s *Services) DocExport(ctx context.Context, actor domain.User, projectID int64, title string) (docs.Export, error) {
	pages, err := s.ListDocs(ctx, actor, projectID, domain.DocFilter{WithBody: true})
	if err != nil {
		return docs.Export{}, err
	}
	return docs.Export{
		Pages:      slices.DeleteFunc(pages, func(page domain.DocPage) bool { return !page.Published() }),
		BaseURL:    s.baseURL,
		IndexTitle: title,
		Open: func(attachmentID int64) (domain.Attachment, io.ReadCloser, error) {
			return s.OpenAttachment(ctx, actor, attachmentID)
		},
	}, nil
}
