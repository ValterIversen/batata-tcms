package view

import (
	"fmt"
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

// isActive marca o item de menu da rota atual. A raiz exige igualdade para não
// ficar sempre ativa.
func isActive(path, href string) bool {
	if href == "/" {
		return path == "/"
	}
	return path == href || strings.HasPrefix(path, href+"/")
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
	case 403, 404:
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
