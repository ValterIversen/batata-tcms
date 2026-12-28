package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
)

// formMemory é quanto de um envio fica em memória; o resto vai para arquivos
// temporários.
const formMemory = 8 << 20

// VerifyCSRF bloqueia métodos que alteram estado quando o token do formulário
// não bate com o do cookie.
func VerifyCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}

		cookie, err := r.Cookie(CSRFCookie)
		if err != nil || cookie.Value == "" {
			http.Error(w, "sessão expirada, recarregue a página", http.StatusForbidden)
			return
		}

		sent := r.Header.Get("X-CSRF-Token")
		if sent == "" {
			// Um corpo grande demais deixa o formulário sem o token. Sem esta
			// checagem, a pessoa leria que a sessão expirou.
			var tooLarge *http.MaxBytesError
			if err := r.ParseMultipartForm(formMemory); errors.As(err, &tooLarge) {
				http.Error(w, "o envio passa do tamanho permitido", http.StatusRequestEntityTooLarge)
				return
			}
			sent = r.FormValue(CSRFField)
		}

		if subtle.ConstantTimeCompare([]byte(sent), []byte(cookie.Value)) != 1 {
			http.Error(w, "sessão expirada, recarregue a página", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// RequireUser exige autenticação e força a troca da senha temporária antes de
// liberar qualquer outra tela.
func RequireUser(passwordPath string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFrom(r.Context())
			if user == nil {
				redirectToLogin(w, r)
				return
			}
			if user.MustChangePassword && r.URL.Path != passwordPath {
				http.Redirect(w, r, passwordPath, http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRoot restringe telas de organização e de gestão global ao Root.
func RequireRoot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFrom(r.Context())
		if user == nil {
			redirectToLogin(w, r)
			return
		}
		if !user.IsRoot {
			http.Error(w, "sem permissão", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func redirectToLogin(w http.ResponseWriter, r *http.Request) {
	// O HTMX não segue redirecionamentos de navegação, então pedimos a ele
	// para trocar a página inteira.
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
