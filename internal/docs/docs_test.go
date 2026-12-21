package docs

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

func TestRenderIsSafeAndAnchored(t *testing.T) {
	page := Render(strings.Join([]string{
		"Texto **forte** <script>alert(1)</script> [clique](javascript:alert(1))",
		"",
		"## Regras de negócio",
		"",
		"- **RN-01** Desconto máximo de 30%",
		"- rn 2: outra forma de escrever",
		"",
		"RN-03 em um parágrafo.",
		"",
		"### RN-04 Como título",
		"",
		"| Código | Regra |",
		"| --- | --- |",
		"| RN-05 | Na tabela |",
		"",
		"## Regras de negócio",
		"",
		"- [x] feito",
		"",
		"Linha um",
		"linha dois",
	}, "\n"))

	for _, unwanted := range []string{"<script", "javascript:", "alert(1)</script>"} {
		if strings.Contains(page.HTML, unwanted) {
			t.Errorf("o HTML não deveria ter %q:\n%s", unwanted, page.HTML)
		}
	}
	for _, wanted := range []string{
		"<strong>forte</strong>",
		`<h2 id="regras-de-negocio">`, `<h2 id="regras-de-negocio-2">`,
		`<li id="rn-01">`, `<li id="rn-2">`, `<p id="rn-03">`, `<h3 id="rn-04">`, `<td id="rn-05">`,
		`type="checkbox"`, "Linha um<br>",
	} {
		if !strings.Contains(page.HTML, wanted) {
			t.Errorf("faltou %q em:\n%s", wanted, page.HTML)
		}
	}

	want := []Heading{
		{ID: "regras-de-negocio", Text: "Regras de negócio", Level: 2},
		{ID: "rn-04", Text: "RN-04 Como título", Level: 3},
		{ID: "regras-de-negocio-2", Text: "Regras de negócio", Level: 2},
	}
	if len(page.Headings) != len(want) {
		t.Fatalf("sumário = %+v", page.Headings)
	}
	for i := range want {
		if page.Headings[i] != want[i] {
			t.Errorf("título %d = %+v, esperado %+v", i, page.Headings[i], want[i])
		}
	}
}

func TestCleanDropsWhatThePageAlreadyShows(t *testing.T) {
	for name, body := range map[string]string{
		"título repetido":   "# Cupom de Desconto\n\nTexto.",
		"arquivo exportado": "---\ntitle: \"Cupom\"\nversion: 3\n---\n\n# Cupom de desconto\r\n\r\nTexto.\r\n",
		"só o texto":        "Texto.",
	} {
		if got := Clean("Cupom de desconto", body); got != "Texto." {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Uma linha separadora no começo não é cabeçalho, e outro título fica.
	for _, body := range []string{"---\n\nTexto\n\n---\n\nFim", "# Outro título\n\nTexto"} {
		if got := Clean("Cupom", body); got != body {
			t.Errorf("não deveria mudar: %q", got)
		}
	}
}

func TestDiffShowsOnlyWhatChanged(t *testing.T) {
	before := "um\ndois\ntrês\nquatro\ncinco\nseis\nsete\noito\nnove\ndez"
	after := strings.Replace(before, "cinco", "cinco e meio", 1) + "\nonze"

	got := []string{}
	for _, line := range Diff(before, strings.ReplaceAll(after, "\n", "\r\n")) {
		got = append(got, string(line.Kind)+":"+line.Text)
	}
	want := []string{
		"skipped:", "same:dois", "same:três", "same:quatro", "removed:cinco", "added:cinco e meio",
		"same:seis", "same:sete", "same:oito", "same:nove", "same:dez", "added:onze",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("diff = %q", got)
	}

	if lines := Diff("igual\n", "igual"); lines != nil {
		t.Errorf("quebra no fim não é mudança: %+v", lines)
	}
	if lines := Diff("", "novo"); len(lines) != 1 || lines[0].Kind != LineAdded {
		t.Errorf("página nova = %+v", lines)
	}
}

// Um texto enorme trocado por inteiro não pode travar a tela.
func TestDiffOfHugeTextsFallsBack(t *testing.T) {
	line := func(prefix string) string {
		return strings.TrimSpace(strings.Repeat(prefix+"\n", 3000))
	}
	lines := Diff(line("a"), line("b"))
	if len(lines) != 6000 || lines[0].Kind != LineRemoved || lines[5999].Kind != LineAdded {
		t.Errorf("linhas = %d", len(lines))
	}
}

func TestTemplatesExistInEveryLanguage(t *testing.T) {
	for _, template := range Templates {
		pt, en := template.Body("pt-BR"), template.Body("en")
		if pt == "" || en == "" || pt == en {
			t.Errorf("modelo %s: pt=%d en=%d", template, len(pt), len(en))
		}
		if !strings.Contains(Render(pt).HTML, `id="rn-01"`) || !strings.Contains(Render(en).HTML, `id="br-01"`) {
			t.Errorf("modelo %s sem a primeira regra", template)
		}
	}
	if body := Template("../secret").Body("en"); body != "" {
		t.Errorf("modelo desconhecido = %q", body)
	}
}

func TestExportWritesFoldersAndLocalLinks(t *testing.T) {
	id := func(n int64) *int64 { return &n }
	day := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	err := Export{
		IndexTitle: "Documentação da Loja",
		BaseURL:    "https://tcms.empresa.com",
		Pages: []domain.DocPage{
			{ID: 1, Title: "Checkout", Version: 2, UpdatedAt: day, ReviewedAt: day, Tags: []string{"checkout"},
				Body: "Veja [cupom](/projects/1/docs/2#rn-01) e [frete](https://tcms.empresa.com/projects/1/docs/3).\n\n![Tela](/attachments/9)"},
			{ID: 2, ParentID: id(1), Title: "Cupom de desconto", Version: 1, UpdatedAt: day,
				Body: "Volta para [checkout](/projects/1/docs/1), [fora](https://outro.com/projects/1/docs/1), [some](/projects/1/docs/99).\n![Tela](/attachments/9)\n![Sumiu](/attachments/10)"},
			{ID: 3, Title: "README", Version: 1, UpdatedAt: day, Body: "Frete"},
			{ID: 4, ParentID: id(1), Title: "Cupom de desconto!", Version: 1, UpdatedAt: day},
			{ID: 5, Title: "結帳", Version: 1, UpdatedAt: day},
		},
		Open: func(attachmentID int64) (domain.Attachment, io.ReadCloser, error) {
			if attachmentID != 9 {
				return domain.Attachment{}, nil, domain.ErrNotFound
			}
			return domain.Attachment{ID: 9, Filename: "Tela Inicial.PNG"}, io.NopCloser(strings.NewReader("imagem")), nil
		},
	}.Write(&out)
	if err != nil {
		t.Fatal(err)
	}

	files := map[string]string{}
	archive, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range archive.File {
		content, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(content)
		files[file.Name] = string(data)
	}

	want := map[string][]string{
		"README.md": {"# Documentação da Loja", "- [Checkout](checkout/README.md)\n  - [Cupom de desconto](checkout/cupom-de-desconto.md)", "(readme-2.md)"},
		"checkout/README.md": {
			"title: \"Checkout\"", "tags: [\"checkout\"]", "version: 2", "reviewed: 2026-12-21", "# Checkout\n",
			"[cupom](cupom-de-desconto.md#rn-01)", "[frete](../readme-2.md)", "![Tela](../anexos/9-tela-inicial.png)",
		},
		"checkout/cupom-de-desconto.md": {
			"[checkout](README.md)", "(https://outro.com/projects/1/docs/1)", "(/projects/1/docs/99)",
			"(../anexos/9-tela-inicial.png)", "(/attachments/10)",
		},
		"checkout/cupom-de-desconto-2.md": {"# Cupom de desconto!"},
		"readme-2.md":                     {"Frete"},
		"pagina-5.md":                     {"# 結帳"},
		"anexos/9-tela-inicial.png":       {"imagem"},
	}
	for name, parts := range want {
		content, ok := files[name]
		if !ok {
			t.Errorf("faltou o arquivo %s", name)
			continue
		}
		for _, part := range parts {
			if !strings.Contains(content, part) {
				t.Errorf("%s sem %q:\n%s", name, part, content)
			}
		}
	}
	if len(files) != len(want) {
		t.Errorf("arquivos = %d, esperado %d", len(files), len(want))
	}
}
