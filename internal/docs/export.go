package docs

import (
	"archive/zip"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// attachmentsFolder guarda as imagens usadas nas páginas exportadas.
const attachmentsFolder = "anexos"

// Export são as páginas de um projeto a caminho de um .zip.
type Export struct {
	// Pages são as publicadas, com o texto.
	Pages []domain.DocPage
	// BaseURL troca também os links escritos com o endereço completo.
	BaseURL string
	// IndexTitle é o título do arquivo que lista as páginas em ordem.
	IndexTitle string
	// Open entrega o conteúdo de uma imagem. Quem falta fica de fora.
	Open func(attachmentID int64) (domain.Attachment, io.ReadCloser, error)
}

// ZipName é o nome do arquivo baixado, como "docs-loja.zip".
func ZipName(projectKey string) string { return "docs-" + Slug(projectKey) + ".zip" }

// AttachmentMarkdown é o trecho que mostra a imagem na página ou, em outros
// arquivos, o link para baixar.
func AttachmentMarkdown(attachment domain.Attachment) string {
	link := fmt.Sprintf("[%s](/attachments/%d)", escapeLabel(attachment.Filename), attachment.ID)
	if attachment.IsImage() {
		return "!" + link
	}
	return link
}

// Write grava um .zip com uma pasta por página que tem outras dentro. Os links
// entre páginas e as imagens passam a apontar para os arquivos, então o resultado
// serve para um repositório ou para um agente ler do disco.
func (e Export) Write(out io.Writer) error {
	archive := zip.NewWriter(out)
	tree := domain.BuildDocTree(e.Pages)

	files := map[int64]string{}
	placeFiles(files, tree, "", map[string]bool{"readme": true, attachmentsFolder: true})

	used := map[int64]string{}
	for _, node := range domain.FlattenDocs(tree) {
		content := frontMatter(node.Page) + "# " + node.Page.Title + "\n\n" + e.localLinks(node.Page.Body, files[node.Page.ID], files, used)
		if err := writeFile(archive, files[node.Page.ID], node.Page.UpdatedAt, strings.TrimRight(content, "\n")+"\n"); err != nil {
			return err
		}
	}
	if err := e.writeAttachments(archive, used); err != nil {
		return err
	}
	if err := writeFile(archive, "README.md", time.Time{}, e.index(tree, files)); err != nil {
		return err
	}
	return archive.Close()
}

// placeFiles escolhe o arquivo de cada página: "cupom.md" ou, quando há páginas
// dentro dela, "cupom/README.md".
func placeFiles(files map[int64]string, nodes []*domain.DocNode, folder string, used map[string]bool) {
	for _, node := range nodes {
		slug := Slug(node.Page.Title)
		if slug == "" {
			slug = fmt.Sprintf("pagina-%d", node.Page.ID)
		}
		name := slug
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s-%d", slug, n)
		}
		used[name] = true

		if len(node.Children) == 0 {
			files[node.Page.ID] = path.Join(folder, name+".md")
			continue
		}
		inside := path.Join(folder, name)
		files[node.Page.ID] = path.Join(inside, "README.md")
		placeFiles(files, node.Children, inside, map[string]bool{"readme": true})
	}
}

func (e Export) index(tree []*domain.DocNode, files map[int64]string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n", e.IndexTitle)
	for _, node := range domain.FlattenDocs(tree) {
		fmt.Fprintf(&out, "%s- [%s](%s)\n", strings.Repeat("  ", node.Depth), escapeLabel(node.Page.Title), files[node.Page.ID])
	}
	return out.String()
}

func escapeLabel(value string) string {
	return strings.NewReplacer("[", `\[`, "]", `\]`).Replace(value)
}

// frontMatter leva o que não está no texto: tags, versão e última revisão.
func frontMatter(page domain.DocPage) string {
	var out strings.Builder
	out.WriteString("---\n")
	fmt.Fprintf(&out, "title: %s\n", strconv.Quote(page.Title))
	if len(page.Tags) > 0 {
		quoted := make([]string, 0, len(page.Tags))
		for _, tag := range page.Tags {
			quoted = append(quoted, strconv.Quote(tag))
		}
		fmt.Fprintf(&out, "tags: [%s]\n", strings.Join(quoted, ", "))
	}
	fmt.Fprintf(&out, "version: %d\nupdated: %s\n", page.Version, page.UpdatedAt.Format(time.DateOnly))
	if !page.ReviewedAt.IsZero() {
		fmt.Fprintf(&out, "reviewed: %s\n", page.ReviewedAt.Format(time.DateOnly))
	}
	// A última mudança no sistema diz a quem lê do disco desde quando o texto vale.
	if change := page.LastChange; change.Number > 0 {
		fmt.Fprintf(&out, "changed: %s\n", change.At.Format(time.DateOnly))
		if change.SystemVersion != "" {
			fmt.Fprintf(&out, "changed_in: %s\n", strconv.Quote(change.SystemVersion))
		}
	}
	out.WriteString("---\n\n")
	return out.String()
}

// linkRe acha o destino de um link ou de uma imagem que aponta para dentro do
// Batata, nas duas formas do Markdown.
var linkRe = regexp.MustCompile(`(\]\(\s*|(?m:^)\s*\[[^\]]+\]:\s*)((?:https?://[^\s/)]+)?)/(?:projects/(\d+)/docs|attachments)/(\d+)(#[^\s)"]*)?`)

// localLinks troca os endereços do Batata pelos arquivos do .zip e anota em used
// as imagens que precisam ir junto.
func (e Export) localLinks(body, from string, files, used map[int64]string) string {
	return linkRe.ReplaceAllStringFunc(body, func(match string) string {
		parts := linkRe.FindStringSubmatch(match)
		host, projectID, anchor := parts[2], parts[3], parts[5]
		if host != "" && host != strings.TrimRight(e.BaseURL, "/") {
			return match
		}
		id, err := strconv.ParseInt(parts[4], 10, 64)
		if err != nil {
			return match
		}

		if projectID != "" {
			target, ok := files[id]
			if !ok {
				return match
			}
			return parts[1] + relative(from, target) + anchor
		}

		target, ok := used[id]
		if !ok {
			if target = e.attachmentFile(id); target == "" {
				return match
			}
			used[id] = target
		}
		return parts[1] + relative(from, target)
	})
}

func (e Export) attachmentFile(id int64) string {
	attachment, content, err := e.Open(id)
	if err != nil {
		return ""
	}
	_ = content.Close()
	extension := path.Ext(attachment.Filename)
	name := strings.TrimSuffix(fmt.Sprintf("%d-%s", id, Slug(strings.TrimSuffix(attachment.Filename, extension))), "-")
	return attachmentsFolder + "/" + name + strings.ToLower(extension)
}

func (e Export) writeAttachments(archive *zip.Writer, used map[int64]string) error {
	for id, name := range used {
		attachment, content, err := e.Open(id)
		if err != nil {
			continue
		}
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: attachment.CreatedAt})
		if err == nil {
			_, err = io.Copy(entry, content)
		}
		_ = content.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeFile(archive *zip.Writer, name string, modified time.Time, content string) error {
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	if err != nil {
		return err
	}
	_, err = io.WriteString(entry, content)
	return err
}

// relative é o caminho de um arquivo do .zip até outro.
func relative(from, to string) string {
	fromParts := strings.Split(path.Dir(from), "/")
	if path.Dir(from) == "." {
		fromParts = nil
	}
	toParts := strings.Split(to, "/")

	shared := 0
	for shared < len(fromParts) && shared < len(toParts)-1 && fromParts[shared] == toParts[shared] {
		shared++
	}
	return strings.Repeat("../", len(fromParts)-shared) + strings.Join(toParts[shared:], "/")
}
