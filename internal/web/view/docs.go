package view

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/docs"
	"github.com/valteriversen/batata-tcms/internal/domain"
)

// DocsFrame é a moldura das telas de documentação: o projeto e a árvore de
// páginas à esquerda.
type DocsFrame struct {
	Project domain.Project
	Access  domain.Access
	Pages   []domain.DocPage
	Tree    []*domain.DocNode
	// Current é a página aberta, ou zero.
	Current int64
	// Trail são as páginas de cima da atual, da raiz para baixo.
	Trail []domain.DocPage
	Paths map[int64]string
}

func NewDocsFrame(project domain.Project, access domain.Access, pages []domain.DocPage, current int64) DocsFrame {
	frame := DocsFrame{
		Project: project, Access: access, Pages: pages, Current: current,
		Tree: domain.BuildDocTree(pages), Paths: domain.DocPaths(pages),
	}
	for page := frame.page(current); page != nil && page.ParentID != nil && len(frame.Trail) < len(pages); {
		if page = frame.page(*page.ParentID); page != nil {
			frame.Trail = append([]domain.DocPage{*page}, frame.Trail...)
		}
	}
	return frame
}

func (f DocsFrame) page(id int64) *domain.DocPage {
	at := slices.IndexFunc(f.Pages, func(page domain.DocPage) bool { return page.ID == id })
	if at < 0 {
		return nil
	}
	return &f.Pages[at]
}

// maxOpenDocs é até quantas páginas a árvore abre inteira. Acima disso, só o
// caminho até a página atual.
const maxOpenDocs = 40

// open diz se as páginas de dentro aparecem ao abrir a tela.
func (f DocsFrame) open(node *domain.DocNode) bool {
	return len(f.Pages) <= maxOpenDocs || node.Page.ID == f.Current ||
		slices.ContainsFunc(f.Trail, func(page domain.DocPage) bool { return page.ID == node.Page.ID })
}

// children são as páginas dentro da atual, na ordem da árvore.
func (f DocsFrame) children() []domain.DocPage {
	children := []domain.DocPage{}
	for _, page := range f.Pages {
		if page.ParentID != nil && *page.ParentID == f.Current {
			children = append(children, page)
		}
	}
	return children
}

// parents são as páginas que podem receber a atual: todas, menos ela e as que
// estão dentro dela.
func (f DocsFrame) parents() []*domain.DocNode {
	nodes := domain.FlattenDocs(f.Tree)
	if f.Current == 0 {
		return nodes
	}
	inside := domain.DocDescendants(f.Pages, f.Current)
	return slices.DeleteFunc(nodes, func(node *domain.DocNode) bool { return inside[node.Page.ID] })
}

// tags são as tags usadas na documentação, para o filtro.
func (f DocsFrame) tags() []string {
	tags := []string{}
	for _, page := range f.Pages {
		tags = append(tags, page.Tags...)
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

// DocHomeData é a entrada da documentação.
type DocHomeData struct {
	DocsFrame
	Query string
	Tag   string
	Now   time.Time

	Matches   []domain.DocMatch
	Proposals []domain.DocVersion
	// Changes são as mudanças no sistema, das quais a entrada mostra as últimas.
	Changes []domain.DocChange

	ShowArchived bool
	Archived     []*domain.DocNode
}

func (d DocHomeData) searching() bool { return d.Query != "" || d.Tag != "" }

// recentChanges é quantas mudanças no sistema a entrada mostra.
const recentChanges = 4

func (d DocHomeData) recentChanges() []domain.DocChange {
	return d.Changes[:min(len(d.Changes), recentChanges)]
}

// recentDocs é quantas páginas a entrada mostra entre as alteradas por último.
const recentDocs = 6

func (d DocHomeData) recent() []domain.DocPage {
	pages := slices.DeleteFunc(slices.Clone(d.Pages), func(page domain.DocPage) bool { return !page.Published() })
	slices.SortStableFunc(pages, func(a, b domain.DocPage) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return pages[:min(len(pages), recentDocs)]
}

// stale são as páginas que ninguém confere há tempo demais, das mais antigas para
// as mais novas.
func (d DocHomeData) stale() []domain.DocPage {
	pages := slices.DeleteFunc(slices.Clone(d.Pages), func(page domain.DocPage) bool { return !page.Stale(d.Now) })
	slices.SortStableFunc(pages, func(a, b domain.DocPage) int { return a.ReviewedAt.Compare(b.ReviewedAt) })
	return pages
}

// DocDetailData é a tela de uma página.
type DocDetailData struct {
	DocsFrame
	Page    domain.DocPage
	Content docs.Page
	Rules   []domain.RuleCoverage
	Usage   []domain.DocTagUsage
	Now     time.Time
}

// DocFormData é o editor.
type DocFormData struct {
	DocsFrame
	// Page é nula em uma página nova.
	Page *domain.DocPage
	Form Form
	// Tags são as do registro do projeto, sugeridas ao digitar.
	Tags []domain.TagSuggestion
	// Versions são as versões do sistema já usadas no projeto, como sugestão.
	Versions []string
	Template string
	// Conflict é o que muda entre o que está publicado e o texto da pessoa,
	// quando alguém publicou no meio da edição.
	Conflict []docs.Line
}

// changing diz se a mudança no sistema vem marcada, como na proposta da IA ou
// no formulário devolvido com erro.
func (d DocFormData) changing() bool { return d.Form.Value("behavior") != "" }

func docFormState(data DocFormData) string {
	if data.changing() {
		return "{ preview: false, behavior: true }"
	}
	return "{ preview: false, behavior: false }"
}

func docFormTitle(p Page, data DocFormData) string {
	if data.Page == nil {
		return p.T.T("docs.new")
	}
	return p.T.T("docs.edit")
}

func docFormAction(data DocFormData) string {
	if data.Page == nil {
		return docsURL(data.Project.ID)
	}
	return docURL(data.Project.ID, data.Page.ID, "edit")
}

func docFormBack(data DocFormData) string {
	if data.Page == nil {
		return docsURL(data.Project.ID)
	}
	return docURL(data.Project.ID, data.Page.ID)
}

// DocChanges é a comparação entre duas versões.
type DocChanges struct {
	Before, After domain.DocVersion
	Lines         []docs.Line
	// Rules são as regras de negócio que entraram, mudaram ou saíram.
	Rules []domain.DocRuleChange
	// ProjectID e PageID, quando dados, levam cada regra à história dela.
	ProjectID, PageID int64
}

func NewDocChanges(before, after domain.DocVersion) DocChanges {
	return DocChanges{
		Before: before, After: after,
		Lines: docs.Diff(before.Body, after.Body), Rules: docs.RuleChanges(before.Body, after.Body),
	}
}

// Linked faz cada regra levar à história dela na página.
func (c DocChanges) Linked(projectID, pageID int64) DocChanges {
	c.ProjectID, c.PageID = projectID, pageID
	return c
}

// empty diz se nada mudou, como em uma versão que só confirma a anterior.
func (c DocChanges) empty() bool {
	return len(c.Lines) == 0 && c.Before.Title == c.After.Title && slices.Equal(c.Before.Tags, c.After.Tags)
}

func joinTags(tags []string) string {
	if len(tags) == 0 {
		return "—"
	}
	return strings.Join(tags, ", ")
}

// DocHistoryData é a tela de versões.
type DocHistoryData struct {
	DocsFrame
	Page     domain.DocPage
	Versions []domain.DocVersion
	Selected *domain.DocVersion
	// Compare é a versão escolhida para comparar, no lugar da anterior.
	Compare *domain.DocVersion
	Content docs.Page
	Changes DocChanges

	// Rules são todas as regras que a página já teve. Com Rule escolhida, a tela
	// mostra só a história dela.
	Rules     []domain.DocRule
	Rule      *domain.DocRule
	RuleSteps []domain.DocRuleStep
}

// DocChangesData é a linha do tempo das mudanças no sistema.
type DocChangesData struct {
	DocsFrame
	// All são todas as mudanças, de onde saem as opções dos filtros; Changes, as
	// que passam neles.
	All     []domain.DocChange
	Changes []domain.DocChange
	Period  domain.ReportPeriod
	Tag     string
	Version string
}

func (d DocChangesData) filtering() bool {
	return d.Period != domain.PeriodAll || d.Tag != "" || d.Version != ""
}

// versions são as versões do sistema que aparecem nas mudanças, na ordem da
// linha do tempo.
func (d DocChangesData) versions() []string {
	versions := []string{}
	for _, change := range d.All {
		if version := change.Version.SystemVersion; version != "" && !slices.Contains(versions, version) {
			versions = append(versions, version)
		}
	}
	return versions
}

// tags são os módulos que aparecem nas mudanças.
func (d DocChangesData) tags() []string {
	tags := []string{}
	for _, change := range d.All {
		tags = append(tags, change.Version.Tags...)
	}
	slices.Sort(tags)
	return slices.Compact(tags)
}

// changeLabel é a versão do sistema da mudança, ou a data quando ninguém disse.
func changeLabel(mark domain.DocChangeMark) string {
	if mark.SystemVersion != "" {
		return mark.SystemVersion
	}
	return longDate(mark.At)
}

func versionMark(version domain.DocVersion) domain.DocChangeMark {
	return domain.DocChangeMark{Number: version.Number, SystemVersion: version.SystemVersion, At: version.CreatedAt}
}

// historyURL abre o histórico em uma versão. Com compare, comparada a outra.
func historyURL(projectID, pageID, number, compare int64) string {
	url := docURL(projectID, pageID, "history") + "?version=" + idString(number)
	if compare != 0 {
		url += "&compare=" + idString(compare)
	}
	return url
}

func ruleURL(projectID, pageID int64, rule string) string {
	return docURL(projectID, pageID, "history") + "?rule=" + url.QueryEscape(rule)
}

// ruleTitle é o texto da regra, para ler sem abrir a história.
func ruleTitle(rule domain.DocRuleChange) string {
	if rule.Kind == domain.RuleRemoved {
		return rule.Before
	}
	return rule.After
}

// otherVersions são as versões com que a escolhida pode ser comparada.
func (d DocHistoryData) otherVersions() []domain.DocVersion {
	return slices.DeleteFunc(slices.Clone(d.Versions), func(version domain.DocVersion) bool {
		return d.Selected != nil && version.Number == d.Selected.Number
	})
}

func ruleKindClass(kind domain.DocRuleKind) string {
	switch kind {
	case domain.RuleAdded:
		return "bg-accent/15 text-body"
	case domain.RuleRemoved:
		return "bg-danger/10 text-danger"
	default:
		return "bg-brand/15 text-brand-text"
	}
}

// DocProposalData é a tela em que uma pessoa decide sobre uma proposta.
type DocProposalData struct {
	DocsFrame
	Page     domain.DocPage
	Proposal domain.DocVersion
	Content  docs.Page
	Changes  DocChanges
}

func docsURL(projectID int64, suffix ...string) string {
	return projectURL(projectID, append([]string{"docs"}, suffix...)...)
}

func docURL(projectID, pageID int64, suffix ...string) string {
	return docsURL(projectID, append([]string{idString(pageID)}, suffix...)...)
}

// newDocURL abre o editor dentro de uma página e com um modelo, os dois opcionais.
func newDocURL(projectID, parentID int64, template string) string {
	query := []string{}
	if parentID != 0 {
		query = append(query, "parent="+idString(parentID))
	}
	if template != "" {
		query = append(query, "template="+template)
	}
	url := docsURL(projectID, "new")
	if len(query) > 0 {
		url += "?" + strings.Join(query, "&")
	}
	return url
}

func docOptionLabel(node *domain.DocNode) string {
	return strings.Repeat("— ", node.Depth) + node.Page.Title
}

// docLink é o link de uma página dentro do texto de outra. Pelo id, ele continua
// valendo quando a página muda de nome ou de lugar.
func docLink(projectID int64, page domain.DocPage) string {
	return "[" + strings.NewReplacer("[", `\[`, "]", `\]`).Replace(page.Title) + "](" + docURL(projectID, page.ID) + ")"
}

func docLineClass(kind docs.LineKind) string {
	switch kind {
	case docs.LineAdded:
		return "bg-accent/15"
	case docs.LineRemoved:
		return "bg-danger/10"
	case docs.LineSkipped:
		return "bg-surface-2 text-muted"
	default:
		return ""
	}
}

func docLineSign(kind docs.LineKind) string {
	switch kind {
	case docs.LineAdded:
		return "+"
	case docs.LineRemoved:
		return "−"
	default:
		return ""
	}
}

// reviewedLabel diz quem conferiu a página por último.
func reviewedLabel(p Page, page domain.DocPage) string {
	if page.ReviewedBy == "" {
		return p.T.T("docs.reviewed_at", longDate(page.ReviewedAt))
	}
	return p.T.T("docs.reviewed_by", page.ReviewedBy, longDate(page.ReviewedAt))
}

// docNodeState abre ou recolhe as páginas de dentro.
func docNodeState(frame DocsFrame, node *domain.DocNode) string {
	if frame.open(node) {
		return "{ open: true }"
	}
	return "{ open: false }"
}

// docProposalState escolhe a aba: em uma página nova não há com o que comparar.
func docProposalState(data DocProposalData) string {
	if data.Page.Published() {
		return "{ result: false }"
	}
	return "{ result: true }"
}

// editedAt é a última revisão do caso, que a documentação compara com as
// mudanças no sistema. Sem caso, como em um bug, não há o que comparar.
func editedAt(version *domain.CaseVersion) time.Time {
	if version == nil {
		return time.Time{}
	}
	return version.LastReview()
}

// changedSince diz se alguma página registrou uma mudança no sistema depois da
// última revisão do caso.
func changedSince(pages []domain.DocPage, since time.Time) bool {
	return slices.ContainsFunc(pages, func(page domain.DocPage) bool { return page.LastChange.After(since) })
}

// caseDocsCheckURL tira o aviso de mudança no sistema da versão do caso.
func caseDocsCheckURL(projectID int64, version domain.CaseVersion) string {
	return projectURL(projectID, "cases", idString(version.CaseID), "versions", idString(version.ID), "docs-checked")
}

// tagURL abre uma lista já filtrada por uma tag.
func tagURL(list, tag string) string { return list + "?tag=" + url.QueryEscape(tag) }

func parseID(value string) int64 {
	id, _ := strconv.ParseInt(value, 10, 64)
	return id
}
