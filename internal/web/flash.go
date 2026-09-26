package web

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// templComponent evita importar o pacote templ nos handlers.
type templComponent interface {
	Render(ctx context.Context, w io.Writer) error
}

const flashCookie = "batata_flash"

// setFlash guarda a mensagem para a próxima tela. Só a chave de tradução
// trafega, então o idioma é resolvido na hora de exibir.
func (s *Server) setFlash(w http.ResponseWriter, kind, messageKey string) {
	s.setFlashCookie(w, kind+"|"+messageKey)
}

// setFlashArgs guarda uma mensagem com um número, como "3 caso(s) adicionados".
func (s *Server) setFlashArgs(w http.ResponseWriter, kind, messageKey string, count int) {
	s.setFlashCookie(w, kind+"|"+messageKey+"|"+strconv.Itoa(count))
}

func (s *Server) setFlashCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     flashCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   60,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

// popFlash lê e apaga a mensagem passageira.
func (s *Server) popFlash(w http.ResponseWriter, r *http.Request) *view.Flash {
	c, err := r.Cookie(flashCookie)
	if err != nil || c.Value == "" {
		return nil
	}

	http.SetCookie(w, &http.Cookie{
		Name:     flashCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	kind, rest, found := strings.Cut(c.Value, "|")
	if !found {
		return nil
	}
	key, arg, hasArg := strings.Cut(rest, "|")

	locale := s.bundle.FromContext(r.Context()).Locale()
	if user := auth.UserFrom(r.Context()); user != nil {
		locale = user.Locale
	}

	printer := s.bundle.For(locale)
	message := printer.T(key)
	if hasArg {
		if count, err := strconv.Atoi(arg); err == nil {
			message = printer.T(key, count)
		}
	}

	if kind == "error" {
		return view.Error(message)
	}
	return view.Success(message)
}

// oneshotStore guarda segredos de leitura única, como a senha temporária
// mostrada logo após criar um usuário. Mantê-los em memória evita colocá-los em
// cookies ou na URL.
type oneshotStore struct {
	mu     sync.Mutex
	ttl    time.Duration
	values map[string]oneshotValue
}

type oneshotValue struct {
	label     string
	secret    string
	expiresAt time.Time
}

func newOneshotStore(ttl time.Duration) *oneshotStore {
	return &oneshotStore{ttl: ttl, values: map[string]oneshotValue{}}
}

// put devolve o token que identifica o segredo na próxima requisição.
func (s *oneshotStore) put(label, secret string) (string, error) {
	token, err := auth.RandomToken(16)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked()
	s.values[token] = oneshotValue{label: label, secret: secret, expiresAt: time.Now().Add(s.ttl)}

	return token, nil
}

// take lê o segredo e o remove, de forma que um refresh da página não o mostre
// de novo.
func (s *oneshotStore) take(token string) (label, secret string) {
	if token == "" {
		return "", ""
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	v, ok := s.values[token]
	delete(s.values, token)
	if !ok || time.Now().After(v.expiresAt) {
		return "", ""
	}
	return v.label, v.secret
}

func (s *oneshotStore) pruneLocked() {
	now := time.Now()
	for token, v := range s.values {
		if now.After(v.expiresAt) {
			delete(s.values, token)
		}
	}
}
