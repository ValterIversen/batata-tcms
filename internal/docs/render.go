// Package docs cuida do texto da documentação: transforma o Markdown em HTML,
// compara versões, traz os modelos de página e exporta tudo em arquivos .md.
package docs

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// Heading é um título do texto, para o sumário da página.
type Heading struct {
	ID    string
	Text  string
	Level int
}

// Page é o texto pronto para a tela.
type Page struct {
	HTML     string
	Headings []Heading
}

// markdown usa o Markdown do GitHub, com tabela e lista de tarefas. HTML escrito
// no meio do texto não passa: a página é lida por outras pessoas do projeto, e o
// goldmark também recusa links "javascript:".
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(html.WithHardWraps()),
)

// Render transforma o Markdown em HTML. Os títulos e as regras de negócio ganham
// âncora, então dá para mandar o link de uma regra (#rn-03).
func Render(source string) Page {
	src := []byte(source)
	ids := &anchors{used: map[string]bool{}}
	root := markdown.Parser().Parse(text.NewReader(src), parser.WithContext(parser.NewContext(parser.WithIDs(ids))))

	page := Page{}
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *ast.Heading:
			if id, ok := node.AttributeString("id"); ok && (node.Level == 2 || node.Level == 3) {
				page.Headings = append(page.Headings, Heading{ID: string(id.([]byte)), Text: plainText(node, src), Level: node.Level})
			}
		case *ast.ListItem, *extast.TableCell:
			ids.markRule(node, src)
		case *ast.Paragraph:
			// Dentro de uma lista, a âncora já é do item.
			if _, inList := node.Parent().(*ast.ListItem); !inList {
				ids.markRule(node, src)
			}
		}
		return ast.WalkContinue, nil
	})

	var out bytes.Buffer
	if err := markdown.Renderer().Render(&out, src, root); err != nil {
		return page
	}
	page.HTML = out.String()
	return page
}

// ruleRe reconhece o código de uma regra no começo do texto: RN-03 em português,
// BR-03 em inglês.
var ruleRe = regexp.MustCompile(`^(?i:RN|BR)[-_ ]?(\d+)\b`)

// anchors dá um id único a cada título e regra da página.
type anchors struct{ used map[string]bool }

// Generate atende o goldmark, que pede um id por título. Uma regra escrita como
// título fica só com o código, igual às das listas.
func (a *anchors) Generate(value []byte, _ ast.NodeKind) []byte {
	title := strings.Trim(string(value), "*_ ")
	if code := ruleRe.FindString(title); code != "" {
		title = code
	}
	return []byte(a.unique(Slug(title)))
}

func (a *anchors) Put(value []byte) { a.used[string(value)] = true }

func (a *anchors) unique(id string) string {
	if id == "" {
		id = "secao"
	}
	candidate := id
	for n := 2; a.used[candidate]; n++ {
		candidate = fmt.Sprintf("%s-%d", id, n)
	}
	a.used[candidate] = true
	return candidate
}

// markRule põe a âncora no item, parágrafo ou célula que começa pelo código de
// uma regra.
func (a *anchors) markRule(node ast.Node, src []byte) {
	code := ruleRe.FindString(strings.TrimSpace(plainText(node, src)))
	if code == "" {
		return
	}
	if id := Slug(code); !a.used[id] {
		a.used[id] = true
		node.SetAttributeString("id", []byte(id))
	}
}

// plainText junta o texto de um nó, sem a formatação.
func plainText(node ast.Node, src []byte) string {
	var out strings.Builder
	_ = ast.Walk(node, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch child := child.(type) {
		case *ast.Text:
			out.Write(child.Segment.Value(src))
			if child.SoftLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.String:
			out.Write(child.Value)
		}
		return ast.WalkContinue, nil
	})
	return out.String()
}

// Clean prepara o texto que vai ser guardado. Quem cola um arquivo .md inteiro
// traz junto o cabeçalho e o título, que a página já mostra.
func Clean(title, body string) string {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if rest, ok := strings.CutPrefix(body, "---\ntitle:"); ok {
		if _, after, closed := strings.Cut(rest, "\n---\n"); closed {
			body = strings.TrimSpace(after)
		}
	}
	if first, rest, _ := strings.Cut(body, "\n"); strings.HasPrefix(first, "# ") && Slug(first) == Slug(title) {
		body = strings.TrimSpace(rest)
	}
	return body
}

// Slug prepara um texto para endereço e nome de arquivo: "Regras de negócio" vira
// "regras-de-negocio".
func Slug(value string) string {
	var out strings.Builder
	for _, r := range domain.Fold(value) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			out.WriteRune(r)
		case out.Len() > 0 && !strings.HasSuffix(out.String(), "-"):
			out.WriteByte('-')
		}
	}
	return strings.TrimSuffix(out.String(), "-")
}
