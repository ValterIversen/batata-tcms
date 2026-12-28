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

// Version resume o conteúdo dos arquivos em um hash curto, usado para invalidar o
// cache do navegador a cada build.
func Version() string {
	sum := sha256.New()
	err := fs.WalkDir(static, "static", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := static.ReadFile(path)
		sum.Write(data)
		return err
	})
	if err != nil {
		return "dev"
	}
	return hex.EncodeToString(sum.Sum(nil))[:12]
}
