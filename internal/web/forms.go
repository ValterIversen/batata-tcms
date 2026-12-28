package web

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// maxLogoBytes limita o upload da logo. Ela é exibida em 45x45, então não há
// motivo para aceitar arquivos grandes.
const maxLogoBytes = 1 << 20 // 1 MiB

// formValues extrai os campos informados do formulário, já sem espaços nas
// pontas.
func formValues(r *http.Request, fields ...string) map[string]string {
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		values[field] = strings.TrimSpace(r.FormValue(field))
	}
	return values
}

// idParam lê um identificador numérico da rota.
func idParam(r *http.Request, name string) (int64, error) {
	raw := chi.URLParam(r, name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("identificador inválido: %q", raw)
	}
	return id, nil
}

// formID lê um identificador numérico vindo de um campo do formulário.
func formID(r *http.Request, field string) (int64, error) {
	raw := strings.TrimSpace(r.FormValue(field))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("identificador inválido: %q", raw)
	}
	return id, nil
}

// uploadedImage lê um arquivo enviado. Devolve nil quando nenhum arquivo foi
// escolhido, o que mantém a imagem atual.
func uploadedImage(r *http.Request, field string) ([]byte, string, error) {
	file, header, err := r.FormFile(field)
	if err != nil {
		if err == http.ErrMissingFile {
			return nil, "", nil
		}
		return nil, "", err
	}
	defer file.Close()

	if header.Size > maxLogoBytes {
		return nil, "", fmt.Errorf("arquivo maior que o limite de %d bytes", maxLogoBytes)
	}

	data, err := io.ReadAll(io.LimitReader(file, maxLogoBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxLogoBytes {
		return nil, "", fmt.Errorf("arquivo maior que o limite de %d bytes", maxLogoBytes)
	}

	return data, imageMime(header), nil
}

// imageMime confia primeiro na extensão do arquivo, porque navegadores enviam
// tipos diferentes para SVG.
func imageMime(header *multipart.FileHeader) string {
	switch strings.ToLower(filepath.Ext(header.Filename)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	}
	return header.Header.Get("Content-Type")
}

// urlEncode escapa o nome do arquivo no cabeçalho Content-Disposition.
func urlEncode(value string) string { return url.PathEscape(value) }

// formIDs lê todos os valores de um campo repetido, como uma lista de caixas
// marcadas, descartando o que não for número.
func formIDs(r *http.Request, field string) []int64 {
	_ = r.FormValue(field) // garante o formulário lido
	ids := make([]int64, 0, len(r.Form[field]))
	for _, raw := range r.Form[field] {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}
