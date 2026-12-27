// Package htmltext troca HTML por texto simples, para aproveitar o que foi escrito
// no editor rico de outro sistema.
package htmltext

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Image marca no texto o lugar de uma imagem, que não vem junto.
const Image = "[img]"

// maxIndent limita o recuo das listas aninhadas. Sem ele, um arquivo com listas
// demais umas dentro das outras viraria um texto de tamanho quadrático.
const maxIndent = 6

var (
	// blocks são os elementos que começam e terminam em uma linha própria.
	blocks = names(`address article aside blockquote caption center dd div dl dt fieldset figcaption figure
		footer form h1 h2 h3 h4 h5 h6 header hr li main nav ol p pre section table tbody tfoot thead tr ul`)
	// inlines somem e deixam o texto no lugar.
	inlines = names(`a abbr acronym b big body br button cite code col colgroup del em font html i img input ins
		kbd label link mark meta option q s samp select small span strike strong sub sup td textarea th tt u var wbr`)
	// hidden somem com o texto junto.
	hidden = names(`head script style title`)

	tagName = regexp.MustCompile(`</?([a-zA-Z][a-zA-Z0-9]*)`)
)

func names(list string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(list) {
		set[name] = true
	}
	return set
}

func known(name string) bool { return blocks[name] || inlines[name] || hidden[name] }

// Plain devolve o texto com um bloco por linha, listas com marcador ou número e
// as células de uma tabela separadas por " | ". Diz também se havia imagens.
//
// Sem nenhum elemento conhecido, o texto não é HTML: as quebras de linha são de
// quem escreveu, e algo como "<usuario>" faz parte do que a pessoa quis dizer.
func Plain(raw string) (text string, images bool) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	if !hasTags(raw) {
		return tidy(strings.Split(strings.Map(visible, html.UnescapeString(raw)), "\n")), false
	}

	w := writer{}
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			w.block()
			return tidy(w.lines), w.images
		}
		// Token pode mudar o conteúdo que Raw devolve.
		source := string(tokenizer.Raw())
		token := tokenizer.Token()
		switch kind {
		case html.TextToken:
			w.write(token.Data)
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			switch {
			case hidden[token.Data]:
				w.hidden = kind == html.StartTagToken
			case !known(token.Data):
				// O Word deixa os seus próprios elementos, como <o:p>.
				if !strings.Contains(source, ":") {
					w.write(source)
				}
			case kind == html.EndTagToken:
				w.end(token.Data)
			default:
				w.start(token)
			}
		}
	}
}

func hasTags(raw string) bool {
	for _, match := range tagName.FindAllStringSubmatch(raw, -1) {
		if known(strings.ToLower(match[1])) {
			return true
		}
	}
	return false
}

// visible troca por espaço comum o que ocupa lugar e tira o que não aparece,
// como o espaço de largura zero que os editores deixam para trás.
func visible(r rune) rune {
	switch {
	case r == '\n' || r == '\t':
		return r
	case unicode.IsSpace(r):
		return ' '
	case unicode.IsControl(r) || r == '\u200b' || r == '\ufeff':
		return -1
	}
	return r
}

// tidy junta as linhas sem espaço sobrando no fim e com no máximo uma em branco
// entre dois trechos.
func tidy(lines []string) string {
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if line == "" && (len(kept) == 0 || kept[len(kept)-1] == "") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// writer monta o texto enquanto os elementos passam.
type writer struct {
	lines []string
	line  strings.Builder
	// space é um espaço visto e ainda não escrito: no fim da linha ele não vale.
	space  bool
	images bool
	hidden bool
	pre    bool

	// lists guarda o próximo número de cada lista aberta, ou zero sem número.
	lists  []int
	marker string

	// row diz que o texto é de uma linha de tabela, que não pode ser quebrada.
	row   bool
	cells int

	href string
	link strings.Builder
}

func (w *writer) start(token html.Token) {
	switch token.Data {
	case "br":
		w.newline()
	case "ul":
		w.block()
		w.lists = append(w.lists, 0)
	case "ol":
		w.block()
		number, err := strconv.Atoi(attribute(token, "start"))
		if err != nil || number < 1 {
			number = 1
		}
		w.lists = append(w.lists, number)
	case "li":
		w.block()
		w.marker = "- "
		if depth := len(w.lists); depth > 0 && w.lists[depth-1] > 0 {
			w.marker = strconv.Itoa(w.lists[depth-1]) + ". "
			w.lists[depth-1]++
		}
	case "tr":
		w.block()
		w.row, w.cells = true, 0
	case "td", "th":
		if w.cells > 0 {
			w.write(" | ")
		}
		w.cells++
	case "pre":
		w.block()
		w.pre = true
	case "img":
		w.images = true
		w.write(Image)
	case "a":
		w.href = attribute(token, "href")
		w.link.Reset()
	default:
		if blocks[token.Data] {
			w.block()
		}
	}
}

func (w *writer) end(name string) {
	switch name {
	case "ul", "ol":
		w.block()
		if len(w.lists) > 0 {
			w.lists = w.lists[:len(w.lists)-1]
		}
	case "li":
		w.block()
		w.marker = ""
	case "tr", "table":
		w.row = false
		w.block()
	case "pre":
		w.block()
		w.pre = false
	case "p":
		// Um parágrafo vazio é a linha em branco de quem apertou Enter duas vezes.
		if w.line.Len() == 0 && w.marker == "" && !w.row {
			w.lines = append(w.lines, "")
		}
		w.block()
	case "a":
		if address := w.href; strings.HasPrefix(address, "http") && bareURL(address) != bareURL(w.link.String()) {
			w.write(" (" + address + ")")
		}
		w.href = ""
	default:
		if blocks[name] {
			w.block()
		}
	}
}

// write junta o texto à linha atual, com um espaço só entre as palavras.
func (w *writer) write(text string) {
	if w.hidden {
		return
	}
	if w.href != "" {
		w.link.WriteString(text)
	}
	for _, r := range strings.Map(visible, text) {
		switch {
		case w.pre && r == '\n':
			w.newline()
		case w.pre:
			w.line.WriteRune(r)
		case unicode.IsSpace(r):
			w.space = true
		default:
			if w.space && w.line.Len() > 0 {
				w.line.WriteByte(' ')
			}
			w.space = false
			w.line.WriteRune(r)
		}
	}
}

// block faz o que vem a seguir começar em uma linha nova.
func (w *writer) block() {
	if w.row || w.line.Len() > 0 {
		w.newline()
	}
}

// newline encerra a linha, mesmo vazia. Dentro de uma tabela ela vira um espaço.
func (w *writer) newline() {
	if w.row {
		w.space = true
		return
	}
	indent := ""
	if depth := len(w.lists); depth > 0 {
		indent = strings.Repeat("  ", min(depth-1, maxIndent))
		if w.marker == "" {
			// A continuação de um item fica alinhada com o texto dele.
			indent += "  "
		}
	}
	line := ""
	if w.line.Len() > 0 {
		line = indent + w.marker + w.line.String()
		w.marker = ""
	}
	w.lines = append(w.lines, line)
	w.line.Reset()
	w.space = false
}

func attribute(token html.Token, name string) string {
	for _, attr := range token.Attr {
		if attr.Key == name {
			return strings.TrimSpace(attr.Val)
		}
	}
	return ""
}

// bareURL tira do endereço o que a pessoa costuma não escrever.
func bareURL(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	_, rest, found := strings.Cut(address, "://")
	if !found {
		rest = address
	}
	return strings.TrimSuffix(strings.TrimPrefix(rest, "www."), "/")
}
