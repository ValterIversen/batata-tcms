package htmltext_test

import (
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/htmltext"
)

func TestPlain(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		raw, want string
		images    bool
	}{
		"vazio":                  {"", "", false},
		"parágrafos":             {"<p>Abrir&nbsp;o carrinho</p>\r\n<p>Aplicar o <strong>cupom</strong>  de\n10%</p>", "Abrir o carrinho\nAplicar o cupom de 10%", false},
		"linha em branco":        {"<p>Um</p><p>&nbsp;</p><p></p><p>Dois</p><p>&nbsp;</p>", "Um\n\nDois", false},
		"quebras":                {"Um<br />Dois<br><br/>Três<BR>", "Um\nDois\n\nTrês", false},
		"negrito no meio":        {"Clique em <b>Salvar</b>, <i>depois</i> em<u> Fechar</u>.", "Clique em Salvar, depois em Fechar.", false},
		"lista":                  {"Confira:<ul>\n<li>frete</li>\n<li><p>desconto</p></li><li></li></ul>e feche", "Confira:\n- frete\n- desconto\ne feche", false},
		"lista numerada":         {"<ol><li>Entrar</li><li>Pagar<ul><li>Pix</li><li>Cartão</li></ul></li><li>Sair</li></ol>", "1. Entrar\n2. Pagar\n  - Pix\n  - Cartão\n3. Sair", false},
		"lista que continua":     {`<ol start="4"><li><p>Quatro</p><p>ainda o quatro</p></li><li>Cinco</li></ol>`, "4. Quatro\n  ainda o quatro\n5. Cinco", false},
		"tabela":                 {"<table><tbody><tr><th>Cupom</th><th>Desconto</th></tr>\n<tr><td><p>VERAO</p></td><td>10%<br>no pix</td></tr></tbody></table><p>Fim</p>", "Cupom | Desconto\nVERAO | 10% no pix\nFim", false},
		"imagem":                 {`<p>Tela: <img src="data:image/png;base64,AAAA" /></p>`, "Tela: [img]", true},
		"link":                   {`Abra a <a href="https://loja.test/sacola">sacola</a> em <a href="https://loja.test/">loja.test</a> ou <a href="#topo">volte</a>`, "Abra a sacola (https://loja.test/sacola) em loja.test ou volte", false},
		"código":                 {"<pre>{\n  \"cupom\": 1\n}</pre>", "{\n  \"cupom\": 1\n}", false},
		"escapado":               {"<p>Se total &lt; 10 &amp;&amp; frete &gt; 0, use &lt;b&gt;</p>", "Se total < 10 && frete > 0, use <b>", false},
		"sem tag":                {"Abrir o site\n\n\n\nInformar <usuario> e <senha>\n  {\"a\": 1} \ntotal < 10 &amp; frete", "Abrir o site\n\nInformar <usuario> e <senha>\n  {\"a\": 1}\ntotal < 10 & frete", false},
		"marcador e HTML":        {"<p>Informar <Usuario> e sair</p>", "Informar <Usuario> e sair", false},
		"colado do Word":         {"<!--[if gte mso 9]><xml>lixo</xml><![endif]--><style>p { color: red }</style><p class=\"MsoNormal\">Texto<o:p></o:p></p>", "Texto", false},
		"tag sem fim":            {"<p>Um<div>Dois<script>alert(1)", "Um\nDois", false},
		"fim sem começo":         {"Um</ul></li></ol></td></p></table>Dois", "Um\n\nDois", false},
		"caracteres invisíveis":  {"<p>\ufeff\u200bCupom\x0b vencido\x02</p>", "Cupom vencido", false},
		"invisíveis sem tag":     {"\ufeffCupom\x02\u00a0vencido", "Cupom vencido", false},
		"menor que perto de tag": {"<p>x <5 e y< 3</p>", "x <5 e y< 3", false},
	} {
		got, images := htmltext.Plain(test.raw)
		if got != test.want || images != test.images {
			t.Errorf("%s:\n obtido   %q (imagens: %v)\n esperado %q", name, got, images, test.want)
		}
	}
}

// O texto vem de um arquivo enviado: marcação aninhada demais não pode derrubar
// o servidor nem demorar.
func TestPlainDeepNesting(t *testing.T) {
	t.Parallel()
	const depth = 200_000
	text, _ := htmltext.Plain(strings.Repeat("<div><b>", depth) + "fundo" + strings.Repeat("</b></div>", depth))
	if text != "fundo" {
		t.Errorf("texto inesperado, com %d bytes", len(text))
	}
	if text, _ = htmltext.Plain(strings.Repeat("<ul><li>x", depth)); strings.Count(text, "- x") != depth || len(text) > 20*depth {
		t.Errorf("listas aninhadas: %d itens em %d bytes", strings.Count(text, "- x"), len(text))
	}
}
