package assets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
)

// static traz os arquivos servidos em /static: o CSS compilado pelo Tailwind,
// o HTMX, o Alpine e o favicon. Tudo embutido no binário.
//
//go:embed static
var static embed.FS

// FS devolve o sistema de arquivos já com a raiz em "static".
func FS() (fs.FS, error) {
	return fs.Sub(static, "static")
}

// Version resume o conteúdo do CSS em um hash curto, usado para invalidar o
// cache do navegador a cada build.
func Version() string {
	data, err := static.ReadFile("static/app.css")
	if err != nil {
		return "dev"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:12]
}
