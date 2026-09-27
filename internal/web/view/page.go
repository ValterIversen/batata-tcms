package view

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/i18n"
)

// Page reúne o que toda tela precisa: tradutor, usuário logado, organização,
// token CSRF e a rota atual (para destacar o menu).
type Page struct {
	T     *i18n.Printer
	User  *domain.User
	Org   domain.Organization
	CSRF  string
	Path  string
	Theme string
	Flash *Flash

	// Projeto em foco. Ele fica escolhido no topo e a lateral passa a mostrar
	// as seções dele, de modo que trocar de tela não exige voltar à lista de
	// projetos.
	Project *domain.Project
	// Access é o acesso do usuário ao projeto em foco.
	Access domain.Access
	// Projects alimenta o seletor do topo.
	Projects []domain.ProjectMembership
	// Section identifica a seção aberta ("cases", "runs"...), para destacar a
	// lateral e manter a seção ao trocar de projeto.
	Section string
}

// HasProject diz se há um projeto em foco.
func (p Page) HasProject() bool { return p.Project != nil }

// ProjectSection monta o endereço de uma seção do projeto em foco.
func (p Page) ProjectSection(section string) string {
	if p.Project == nil {
		return "/projects"
	}
	if section == "" {
		return projectURL(p.Project.ID)
	}
	return projectURL(p.Project.ID, section)
}

// SwitchURL leva para a mesma seção em outro projeto, para a troca não jogar a
// pessoa de volta ao começo.
func (p Page) SwitchURL(projectID int64) string {
	switch p.Section {
	case "", "overview":
		return projectURL(projectID)
	default:
		return projectURL(projectID, p.Section)
	}
}

// Flash é a mensagem exibida uma única vez após uma ação.
type Flash struct {
	Kind    string // success | error
	Message string
}

func Success(msg string) *Flash { return &Flash{Kind: "success", Message: msg} }
func Error(msg string) *Flash   { return &Flash{Kind: "error", Message: msg} }

// Form carrega os valores digitados e os erros por campo, para que o
// formulário volte preenchido quando a validação falha.
type Form struct {
	Values map[string]string
	Errors map[string]string
}

func NewForm() Form {
	return Form{Values: map[string]string{}, Errors: map[string]string{}}
}

// FormFrom monta o formulário a partir dos valores enviados.
func FormFrom(values map[string]string) Form {
	f := NewForm()
	for k, v := range values {
		f.Values[k] = v
	}
	return f
}

func (f Form) Value(field string) string { return f.Values[field] }

func (f Form) HasError(field string) bool {
	_, ok := f.Errors[field]
	return ok
}

// Error devolve a mensagem já traduzida do campo.
func (f Form) Error(p *i18n.Printer, field string) string {
	key, ok := f.Errors[field]
	if !ok {
		return ""
	}
	return p.T(key)
}

// WithValidation copia os erros de validação do domínio para o formulário.
func (f Form) WithValidation(err error) Form {
	var verr *domain.ValidationError
	if as(err, &verr) {
		for field, key := range verr.Fields {
			f.Errors[field] = key
		}
	}
	return f
}

// InputClass junta as classes do campo com a marcação de erro.
func (f Form) InputClass(field string) string {
	if f.HasError(field) {
		return "input input-error"
	}
	return "input"
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// cssVars monta as variáveis de cor da organização. As cores são validadas de
// novo aqui porque o resultado vai direto para dentro de uma tag <style>.
func cssVars(org domain.Organization) string {
	colors := map[string]string{
		"--org-primary":   fallbackColor(org.ColorPrimary, "#2563eb"),
		"--org-secondary": fallbackColor(org.ColorSecondary, "#0f172a"),
		"--org-accent":    fallbackColor(org.ColorAccent, "#16a34a"),
	}

	var sb strings.Builder
	sb.WriteString(":root{")
	for _, name := range []string{"--org-primary", "--org-secondary", "--org-accent"} {
		fmt.Fprintf(&sb, "%s:%s;", name, colors[name])
	}
	sb.WriteString("}")
	return sb.String()
}

func fallbackColor(value, fallback string) string {
	if hexColor.MatchString(value) {
		return value
	}
	return fallback
}

// initials gera as iniciais exibidas no avatar quando não há logo.
func initials(name string) string {
	parts := strings.Fields(name)
	switch len(parts) {
	case 0:
		return "?"
	case 1:
		return strings.ToUpper(string([]rune(parts[0])[0:1]))
	default:
		first := []rune(parts[0])[0:1]
		last := []rune(parts[len(parts)-1])[0:1]
		return strings.ToUpper(string(first) + string(last))
	}
}

// roleKey traduz o papel do projeto para a chave de tradução.
func roleKey(role domain.Role) string { return "role." + string(role) }
