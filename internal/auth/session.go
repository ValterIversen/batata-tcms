package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

const (
	SessionCookie = "batata_session"
	CSRFCookie    = "batata_csrf"
	CSRFField     = "_csrf"
	// CodeCookie guarda o pedido de código de quem está confirmando o e-mail.
	CodeCookie = "batata_code"
)

// codeCookieTTL passa da validade do código de propósito: quem demora precisa
// ler que ele venceu, e não voltar ao começo sem explicação.
const codeCookieTTL = time.Hour

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxCSRF
)

// Manager cuida das sessões: cria, valida e encerra, sempre com o cookie
// HttpOnly e SameSite=Lax.
type Manager struct {
	store  *store.Store
	ttl    time.Duration
	secure bool
}

func NewManager(s *store.Store, ttl time.Duration, secure bool) *Manager {
	return &Manager{store: s, ttl: ttl, secure: secure}
}

// Start cria a sessão do usuário e grava o cookie na resposta.
func (m *Manager) Start(ctx context.Context, w http.ResponseWriter, r *http.Request, user domain.User) error {
	id, err := RandomToken(32)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	expires := now.Add(m.ttl)

	if err := m.store.CreateSession(ctx, HashToken(id), user.ID, expires, clientIP(r), r.UserAgent(), now); err != nil {
		return err
	}

	m.setCookie(w, SessionCookie, id, expires, true)
	return nil
}

// SetCode guarda no navegador o pedido de código, até ele ser digitado.
func (m *Manager) SetCode(w http.ResponseWriter, token string) {
	m.setCookie(w, CodeCookie, token, time.Now().UTC().Add(codeCookieTTL), true)
}

// Code devolve o pedido de código deste navegador, ou vazio.
func (m *Manager) Code(r *http.Request) string {
	if c, err := r.Cookie(CodeCookie); err == nil {
		return c.Value
	}
	return ""
}

func (m *Manager) ClearCode(w http.ResponseWriter) { m.clearCookie(w, CodeCookie) }

// End encerra a sessão atual e limpa os cookies.
func (m *Manager) End(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
		if err := m.store.DeleteSession(ctx, HashToken(c.Value)); err != nil {
			return err
		}
	}
	m.clearCookie(w, SessionCookie)
	m.clearCookie(w, CSRFCookie)
	return nil
}

// Load é o middleware que coloca o usuário autenticado no contexto. Ele não
// bloqueia requisições anônimas; isso fica a cargo de RequireUser.
func (m *Manager) Load(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
			user, err := m.store.SessionUser(ctx, HashToken(c.Value), time.Now().UTC())
			switch {
			case err == nil && user.Active:
				ctx = context.WithValue(ctx, ctxUser, &user)
			case err == nil && !user.Active:
				// Conta desativada: a sessão deixa de valer imediatamente.
				_ = m.store.DeleteSession(ctx, HashToken(c.Value))
				m.clearCookie(w, SessionCookie)
			case errors.Is(err, domain.ErrNotFound):
				m.clearCookie(w, SessionCookie)
			default:
				http.Error(w, "erro ao carregar sessão", http.StatusInternalServerError)
				return
			}
		}

		token, err := m.ensureCSRFToken(w, r)
		if err != nil {
			http.Error(w, "erro ao preparar o formulário", http.StatusInternalServerError)
			return
		}
		ctx = context.WithValue(ctx, ctxCSRF, token)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ensureCSRFToken usa a estratégia de duplo envio: o mesmo token vai no cookie
// e no campo escondido do formulário.
func (m *Manager) ensureCSRFToken(w http.ResponseWriter, r *http.Request) (string, error) {
	if c, err := r.Cookie(CSRFCookie); err == nil && len(c.Value) >= 20 {
		return c.Value, nil
	}
	token, err := RandomToken(32)
	if err != nil {
		return "", err
	}
	// O cookie de CSRF não é HttpOnly de propósito: o HTMX precisa lê-lo.
	m.setCookie(w, CSRFCookie, token, time.Now().UTC().Add(m.ttl), false)
	return token, nil
}

func (m *Manager) setCookie(w http.ResponseWriter, name, value string, expires time.Time, httpOnly bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: httpOnly,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (m *Manager) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: name != CSRFCookie,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// UserFrom devolve o usuário autenticado, se houver.
func UserFrom(ctx context.Context) *domain.User {
	user, _ := ctx.Value(ctxUser).(*domain.User)
	return user
}

// CSRFToken devolve o token a ser embutido nos formulários.
func CSRFToken(ctx context.Context) string {
	token, _ := ctx.Value(ctxCSRF).(string)
	return token
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
