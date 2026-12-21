// Package agentkit monta o que se entrega a um agente de IA: a skill do projeto
// e o pedido que gera uma planilha de casos em um chat comum.
package agentkit

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"strings"
	"text/template"
	"time"
)

//go:embed templates
var files embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	// Uma string JSON também é uma string YAML válida.
	"quote": func(value string) (string, error) {
		quoted, err := json.Marshal(value)
		return string(quoted), err
	},
}).ParseFS(files, "templates/*.md"))

// Project é o que a skill precisa saber do projeto.
type Project struct {
	BaseURL string
	ID      int64
	Key     string
	Name    string
}

// Slug é o nome da skill, e também da pasta em que ela é instalada.
func (p Project) Slug() string { return "batata-" + strings.ToLower(p.Key) }

// Skill devolve o SKILL.md do projeto no idioma pedido.
func Skill(locale string, project Project) ([]byte, error) {
	// O nome entra em títulos e no cabeçalho: uma linha só.
	project.Name = strings.Join(strings.Fields(project.Name), " ")
	var out bytes.Buffer
	if err := templates.ExecuteTemplate(&out, "skill."+language(locale)+".md", project); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SkillZip devolve a skill dentro da pasta dela, pronta para descompactar na
// pasta de skills do agente.
func SkillZip(locale string, project Project, now time.Time) ([]byte, error) {
	skill, err := Skill(locale, project)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	file, err := archive.CreateHeader(&zip.FileHeader{Name: project.Slug() + "/SKILL.md", Method: zip.Deflate, Modified: now})
	if err != nil {
		return nil, err
	}
	if _, err := file.Write(skill); err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// CSVPrompt é o pedido para um chat de IA devolver a planilha de casos.
func CSVPrompt(locale string) string {
	content, err := files.ReadFile("templates/csv." + language(locale) + ".txt")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func language(locale string) string {
	if strings.HasPrefix(locale, "pt") {
		return "pt-BR"
	}
	return "en"
}
