package docs

import "embed"

// Template é um modelo de página: a estrutura pronta para a pessoa preencher.
type Template string

const (
	// TemplateModule descreve uma parte do sistema e as regras dela.
	TemplateModule Template = "module"
	// TemplateFlow descreve um caminho do usuário, passo a passo.
	TemplateFlow Template = "flow"
)

// Templates lista os modelos na ordem da tela.
var Templates = []Template{TemplateModule, TemplateFlow}

//go:embed templates
var templates embed.FS

// Body devolve o texto do modelo no idioma pedido. Um modelo desconhecido é uma
// página em branco.
func (t Template) Body(locale string) string {
	for _, known := range Templates {
		if t != known {
			continue
		}
		if locale != "en" {
			locale = "pt-BR"
		}
		body, _ := templates.ReadFile("templates/" + string(t) + "." + locale + ".md")
		return string(body)
	}
	return ""
}
