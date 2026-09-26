package api

import (
	_ "embed"
	"net/http"
)

// A especificação vai embutida no binário, então a documentação acompanha a
// versão instalada.
//
//go:embed openapi.json
var openAPISpec []byte

// Spec devolve o documento OpenAPI, usado também pela tela de documentação.
func Spec() []byte { return openAPISpec }

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(openAPISpec)
}
