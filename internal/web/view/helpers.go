package view

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// AssetVersion entra na URL dos arquivos estáticos para invalidar o cache do
// navegador a cada nova versão. É preenchido na subida do servidor.
var AssetVersion = "dev"

func assetURL(name string) templ.SafeURL {
	return templ.SafeURL("/static/" + name + "?v=" + AssetVersion)
}

// isActive marca o item de menu da rota atual. A raiz e a visão geral do
// projeto exigem igualdade: sem isso, "/projects/1" ficaria aceso em todas as
// seções do projeto, que começam pelo mesmo caminho.
func isActive(path, href string) bool {
	// "/projects" é a lista: dentro de um projeto ela não deve ficar acesa.
	if href == "/" || href == "/projects" || isProjectRoot(href) {
		return path == href
	}
	return path == href || strings.HasPrefix(path, href+"/")
}

// isProjectRoot reconhece "/projects/{id}", sem seção depois.
func isProjectRoot(href string) bool {
	rest, ok := strings.CutPrefix(href, "/projects/")
	if !ok || rest == "" {
		return false
	}
	return !strings.Contains(rest, "/")
}

func sizeAttr(size int) string { return strconv.Itoa(size) }

func sizeStyle(size int) templ.SafeCSS {
	return templ.SafeCSS(fmt.Sprintf("width:%dpx;height:%dpx;", size, size))
}

// logoFallbackStyle desenha o quadrado com as iniciais quando não há logo.
func logoFallbackStyle(size int) templ.SafeCSS {
	return templ.SafeCSS(fmt.Sprintf(
		"width:%dpx;height:%dpx;font-size:%dpx;background-color:var(--org-primary);",
		size, size, size/2,
	))
}

// colorState monta o estado do Alpine que mantém o seletor de cor e o campo de
// texto em sincronia.
func colorState(value, fallback string) string {
	return fmt.Sprintf("{ color: '%s' }", fallbackColor(value, fallback))
}

// copyScript copia a senha temporária para a área de transferência.
func copyScript(value string) string {
	escaped := strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(value)
	return fmt.Sprintf("navigator.clipboard.writeText('%s'); copied = true; setTimeout(() => copied = false, 2000)", escaped)
}

func projectFormAction(project *domain.Project) string {
	if project == nil {
		return "/projects"
	}
	return projectURL(project.ID, "edit")
}

func projectFormTitle(p Page, project *domain.Project) string {
	if project == nil {
		return p.T.T("projects.new")
	}
	return p.T.T("projects.edit")
}

// errorTitle e errorText traduzem a página de erro. Status sem texto próprio
// caem no 500.
func errorTitle(p Page, status int) string {
	return p.T.T("error." + statusKey(status) + ".title")
}

func errorText(p Page, status int) string {
	return p.T.T("error." + statusKey(status) + ".text")
}

func statusKey(status int) string {
	switch status {
	case 400, 403, 404:
		return statusText(status)
	default:
		return "500"
	}
}

func statusText(status int) string { return strconv.Itoa(status) }

func userFormAction(user *domain.User) string {
	if user == nil {
		return "/users"
	}
	return userURL(user.ID, "edit")
}

func userFormTitle(p Page, user *domain.User) string {
	if user == nil {
		return p.T.T("users.new")
	}
	return p.T.T("users.edit")
}

// toggleActiveValue devolve o valor oposto ao estado atual, usado no botão que
// ativa ou desativa a conta.
func toggleActiveValue(active bool) string {
	if active {
		return "false"
	}
	return "true"
}

// firstName deixa a saudação do painel mais curta e pessoal.
func firstName(name string) string {
	if parts := strings.Fields(name); len(parts) > 0 {
		return parts[0]
	}
	return name
}

func projectURL(id int64, suffix ...string) string {
	url := "/projects/" + strconv.FormatInt(id, 10)
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func userURL(id int64, suffix ...string) string {
	url := "/users/" + strconv.FormatInt(id, 10)
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

// stepsState monta o estado do Alpine com os passos já preenchidos. Sempre
// existe ao menos uma linha em branco para o usuário começar a digitar.
func stepsState(steps []domain.Step) string {
	type jsStep struct {
		Action   string `json:"action"`
		Expected string `json:"expected"`
	}

	items := make([]jsStep, 0, len(steps))
	for _, step := range steps {
		items = append(items, jsStep{Action: step.Action, Expected: step.Expected})
	}
	if len(items) == 0 {
		items = append(items, jsStep{})
	}

	encoded, err := json.Marshal(items)
	if err != nil {
		return "{ steps: [{ action: '', expected: '' }] }"
	}
	return "{ steps: " + string(encoded) + " }"
}

// Os placeholders vão como expressão do Alpine, então precisam de aspas.
func actionPlaceholder(p Page) string   { return quoteJS(p.T.T("cases.step_action")) }
func expectedPlaceholder(p Page) string { return quoteJS(p.T.T("cases.step_expected")) }

func quoteJS(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "''"
	}
	return string(encoded)
}

// toJSON leva dados do servidor para um script da página, num atributo data-.
func toJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(encoded)
}

// suiteOptionLabel indenta a suíte no campo de seleção para mostrar a
// hierarquia.
func suiteOptionLabel(node *domain.SuiteNode) string {
	return strings.Repeat("— ", node.Depth) + node.Suite.Name
}

func caseFormTitle(p Page, data CaseFormData) string {
	if data.Case == nil {
		return p.T.T("cases.new")
	}
	return p.T.T("cases.edit")
}

func caseFormAction(data CaseFormData) string {
	if data.Case == nil {
		return projectURL(data.Project.ID, "cases")
	}
	return caseURL(data.Project.ID, data.Case.ID, "versions", idString(data.Version.ID))
}

func caseFormBackURL(data CaseFormData) string {
	if data.Case == nil {
		return projectURL(data.Project.ID, "cases")
	}
	return caseURL(data.Project.ID, data.Case.ID)
}

func bugsURL(projectID int64, suffix ...string) string {
	url := projectURL(projectID, "bugs")
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func bugURL(projectID, bugID int64, suffix ...string) string {
	url := bugsURL(projectID) + "/" + strconv.FormatInt(bugID, 10)
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func bugFormTitle(p Page, bug *domain.Bug) string {
	if bug == nil {
		return p.T.T("bugs.new")
	}
	return p.T.T("bugs.edit")
}

func bugFormAction(data BugFormData) string {
	if data.Bug == nil {
		return bugsURL(data.Project.ID)
	}
	return bugURL(data.Project.ID, data.Bug.ID, "edit")
}

// reverseSeverities lista as gravidades da mais alta para a mais baixa, que é a
// ordem em que o relatório resume.
func reverseSeverities() []domain.Severity {
	return []domain.Severity{
		domain.SeverityCritical,
		domain.SeverityHigh,
		domain.SeverityMedium,
		domain.SeverityLow,
	}
}

func executionTitle(p Page, data ExecutionData) string {
	return data.Run.Name + " · " + p.T.T("runs.execution_number", data.Execution.Number)
}

// stepStatusOptions são as opções por passo, incluindo "não executado".
func stepStatusOptions() []domain.ResultStatus {
	return append([]domain.ResultStatus{domain.ResultNotRun}, domain.ResultStatuses...)
}

// stepStatusAt devolve o status gravado para um passo, ou "não executado".
func stepStatusAt(steps []domain.StepResult, position int) domain.ResultStatus {
	for _, step := range steps {
		if step.Position == position {
			return step.Status
		}
	}
	return domain.ResultNotRun
}

// statusButtonClass colore cada botão de resultado.
func statusButtonClass(status domain.ResultStatus) string {
	switch status {
	case domain.ResultPassed:
		return "btn btn-primary"
	case domain.ResultFailed:
		return "btn border border-danger text-danger hover:bg-danger/10"
	default:
		return "btn-secondary"
	}
}

// shortcutKey é a tecla de atalho mostrada em cada botão.
func shortcutKey(status domain.ResultStatus) string {
	switch status {
	case domain.ResultPassed:
		return "P"
	case domain.ResultFailed:
		return "F"
	case domain.ResultBlocked:
		return "B"
	case domain.ResultSkipped:
		return "S"
	}
	return ""
}

func runsURL(projectID int64, suffix ...string) string {
	url := projectURL(projectID, "runs")
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func runURL(projectID, runID int64, suffix ...string) string {
	url := runsURL(projectID) + "/" + strconv.FormatInt(runID, 10)
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func executionURL(projectID, runID, executionID int64, suffix ...string) string {
	url := runURL(projectID, runID) + "/executions/" + strconv.FormatInt(executionID, 10)
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

// executionCaseURL abre a execução com um caso selecionado.
func executionCaseURL(projectID, runID, executionID, caseID int64) string {
	return executionURL(projectID, runID, executionID) + "?case=" + strconv.FormatInt(caseID, 10)
}

func runFormTitle(p Page, run *domain.Run) string {
	if run == nil {
		return p.T.T("runs.new")
	}
	return p.T.T("runs.edit")
}

func runFormAction(projectID int64, run *domain.Run) string {
	if run == nil {
		return runsURL(projectID)
	}
	return runURL(projectID, run.ID, "edit")
}

// barStyle dimensiona cada fatia da barra de progresso.
func barStyle(part, total int) templ.SafeCSS {
	return templ.SafeCSS(fmt.Sprintf("width:%d%%;", domain.Percent(part, total)))
}

// resultBadgeClass dá a cor de fundo do status na lista de casos da execução.
func resultBadgeClass(status domain.ResultStatus) string {
	switch status {
	case domain.ResultPassed:
		return "bg-accent/15 text-accent-text"
	case domain.ResultFailed:
		return "bg-danger/10 text-danger"
	case domain.ResultBlocked:
		return "bg-brand/15 text-brand-text"
	case domain.ResultSkipped:
		return "bg-surface-3 text-muted"
	default:
		return "bg-surface-3 text-muted"
	}
}

// resultDotClass é o pontinho de status à esquerda de cada caso.
func resultDotClass(status domain.ResultStatus) string {
	switch status {
	case domain.ResultPassed:
		return "bg-accent"
	case domain.ResultFailed:
		return "bg-danger"
	case domain.ResultBlocked:
		return "bg-brand"
	case domain.ResultSkipped:
		return "bg-muted"
	default:
		return "bg-surface-3 border border-line"
	}
}

// humanSize formata o tamanho do anexo.
func humanSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func attachmentURL(id int64) string {
	return "/attachments/" + strconv.FormatInt(id, 10)
}

func plansURL(projectID int64, suffix ...string) string {
	url := projectURL(projectID, "plans")
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func planURL(projectID, planID int64, suffix ...string) string {
	url := plansURL(projectID) + "/" + strconv.FormatInt(planID, 10)
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

func planFormTitle(p Page, plan *domain.TestPlan) string {
	if plan == nil {
		return p.T.T("plans.new")
	}
	return p.T.T("plans.edit")
}

func planFormAction(projectID int64, plan *domain.TestPlan) string {
	if plan == nil {
		return plansURL(projectID)
	}
	return planURL(projectID, plan.ID, "edit")
}

// casesURL abre a listagem de casos, opcionalmente filtrada por suíte.
func casesURL(projectID, suiteID int64) string {
	url := projectURL(projectID, "cases")
	if suiteID != 0 {
		url += "?suite=" + strconv.FormatInt(suiteID, 10)
	}
	return url
}

func newCaseURL(projectID, suiteID int64) string {
	url := projectURL(projectID, "cases/new")
	if suiteID != 0 {
		url += "?suite=" + strconv.FormatInt(suiteID, 10)
	}
	return url
}

func caseURL(projectID, caseID int64, suffix ...string) string {
	url := projectURL(projectID, "cases/"+strconv.FormatInt(caseID, 10))
	for _, s := range suffix {
		url += "/" + s
	}
	return url
}

// caseVersionURL abre o caso em uma versão específica do histórico.
func caseVersionURL(projectID, caseID, versionID int64) string {
	return caseURL(projectID, caseID) + "?version=" + strconv.FormatInt(versionID, 10)
}

// indentStyle desenha a hierarquia da árvore de suítes.
func indentStyle(depth int) templ.SafeCSS {
	return templ.SafeCSS(fmt.Sprintf("padding-left:%dpx;", 8+depth*14))
}

func countLabel(n int) string { return strconv.Itoa(n) }

func boolJS(v bool) string { return strconv.FormatBool(v) }

// suitePanelJS abre o menu único das suítes junto do botão clicado. Perto do
// fim da tela, o menu abre para cima.
const suitePanelJS = `{
	menu: null,
	openSuiteMenu(el) {
		if (this.menu && this.menu.id === el.dataset.id) { this.menu = null; return }
		const r = el.getBoundingClientRect()
		this.menu = {
			id: el.dataset.id, name: el.dataset.name,
			archived: !!el.dataset.archived, deletable: !!el.dataset.deletable,
			top: r.bottom + 240 > window.innerHeight ? Math.max(8, r.top - 244) : r.bottom + 4,
			left: Math.max(8, r.right - 256),
		}
		this.$nextTick(() => this.$refs.suiteMenu.querySelector('input[type=text]')?.focus())
	},
}`

// hasFilters diz se algum filtro está ativo, para mostrar o botão de limpar.
// tagOptions são as tags de um filtro. As de regra ficam de fora, porque são
// muitas, menos quando foi por uma delas que a pessoa chegou à lista.
func tagOptions(tags []string, selected string) []string {
	options := domain.ModuleTags(tags)
	if domain.IsRuleTag(selected) {
		options = append(slices.Clone(options), selected)
	}
	return options
}

func hasFilters(filter domain.CaseFilter) bool {
	return filter.Query != "" || filter.Status != "" || filter.Priority != "" ||
		filter.TypeID != 0 || filter.Tag != "" || filter.IncludeArchived
}

func localeLabel(locale string) string {
	switch locale {
	case "pt-BR":
		return "Português (Brasil)"
	case "en":
		return "English"
	}
	return locale
}

func orgOrAppName(p Page) string {
	if p.Org.Name != "" {
		return p.Org.Name
	}
	return "Batata"
}

// newBugFromResultURL abre o formulário de bug já preenchido com os dados do
// caso que falhou.
func newBugFromResultURL(projectID, executionID, caseID int64) string {
	return bugsURL(projectID, "new") +
		"?execution=" + strconv.FormatInt(executionID, 10) +
		"&case=" + strconv.FormatInt(caseID, 10)
}

// assigneeNames lista os responsáveis da run em uma linha.
func assigneeNames(assignees []domain.Assignee) string {
	names := make([]string, 0, len(assignees))
	for _, assignee := range assignees {
		names = append(names, assignee.Name)
	}
	return strings.Join(names, ", ")
}
