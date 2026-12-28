package web

import (
	"errors"
	"net/http"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// codeScreen é uma tela que pede o código enviado por e-mail. restart é por onde
// recomeçar quando o pedido já não vale.
type codeScreen struct {
	path    string
	restart string
}

var (
	loginCode  = codeScreen{path: "/login/code", restart: "/login"}
	enableCode = codeScreen{path: "/account/two-factor", restart: "/account"}
)

// failCode diz por que o código não passou, ou não foi enviado.
func (s *Server) failCode(w http.ResponseWriter, r *http.Request, err error, screen codeScreen) {
	path, message := screen.path, ""
	switch {
	case errors.Is(err, service.ErrWrongCode):
		message = "twofactor.wrong"
	case errors.Is(err, service.ErrCodeTooSoon):
		message = "twofactor.too_soon"
	case errors.Is(err, service.ErrTooManyCodes):
		message = "twofactor.too_many"
	case errors.Is(err, service.ErrCodeNotSent):
		message = "twofactor.not_sent"
	case errors.Is(err, service.ErrAccountLocked):
		message = "login.locked"
	case errors.Is(err, service.ErrAccountInactive):
		path, message = screen.restart, "login.inactive"
	case errors.Is(err, service.ErrCodeExpired):
		path, message = screen.restart, "twofactor.expired"
	default:
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "error", message)
	http.Redirect(w, r, path, http.StatusSeeOther)
}

func (s *Server) handleCodeResend(screen codeScreen) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := s.svc.ResendCode(r.Context(), s.sessions.Code(r))
		if err != nil {
			s.failCode(w, r, err, screen)
			return
		}
		s.sessions.SetCode(w, token)
		s.setFlash(w, "success", "twofactor.resent")
		http.Redirect(w, r, screen.path, http.StatusSeeOther)
	}
}

// --- Entrar ---

func (s *Server) handleLoginCodeForm(w http.ResponseWriter, r *http.Request) {
	if auth.UserFrom(r.Context()) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	user, err := s.svc.PendingLogin(r.Context(), s.sessions.Code(r))
	if err != nil {
		s.failCode(w, r, err, loginCode)
		return
	}
	s.render(w, r, view.LoginCodePage(s.page(w, r), user.Email))
}

func (s *Server) handleLoginCodeSubmit(w http.ResponseWriter, r *http.Request) {
	user, err := s.svc.ConfirmLogin(r.Context(), s.sessions.Code(r), r.FormValue("code"), r.RemoteAddr)
	if err != nil {
		s.failCode(w, r, err, loginCode)
		return
	}
	s.sessions.ClearCode(w)
	s.enter(w, r, user)
}

// --- Minha conta ---

// handleTwoFactorForm pede o código, para ligar, ou a senha, para desligar.
func (s *Server) handleTwoFactorForm(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	if !p.User.TwoFactor && s.sessions.Code(r) == "" {
		http.Redirect(w, r, enableCode.restart, http.StatusSeeOther)
		return
	}
	s.render(w, r, view.TwoFactorPage(p, view.NewForm()))
}

func (s *Server) handleTwoFactorStart(w http.ResponseWriter, r *http.Request) {
	s.startTwoFactor(w, r, *auth.UserFrom(r.Context()), "")
}

// startTwoFactor envia o código que liga a segunda etapa. O aviso, opcional,
// explica por que a pessoa chegou à tela.
func (s *Server) startTwoFactor(w http.ResponseWriter, r *http.Request, user domain.User, message string) {
	token, err := s.svc.SendTwoFactorCode(r.Context(), user)
	if err != nil {
		s.failCode(w, r, err, codeScreen{path: enableCode.restart, restart: enableCode.restart})
		return
	}
	s.sessions.SetCode(w, token)
	if message != "" {
		s.setFlash(w, "success", message)
	}
	http.Redirect(w, r, enableCode.path, http.StatusSeeOther)
}

func (s *Server) handleTwoFactorEnable(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	if err := s.svc.EnableTwoFactor(r.Context(), *user, s.sessions.Code(r), r.FormValue("code"), r.RemoteAddr); err != nil {
		s.failCode(w, r, err, enableCode)
		return
	}
	s.sessions.ClearCode(w)
	s.setFlash(w, "success", "twofactor.enabled")
	http.Redirect(w, r, enableCode.restart, http.StatusSeeOther)
}

func (s *Server) handleTwoFactorDisable(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	err := s.svc.DisableTwoFactor(r.Context(), *p.User, r.FormValue("current_password"))
	var verr *domain.ValidationError
	if errors.As(err, &verr) {
		s.render(w, r, view.TwoFactorPage(p, view.NewForm().WithValidation(err)))
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "success", "twofactor.disabled")
	http.Redirect(w, r, enableCode.restart, http.StatusSeeOther)
}

// --- Organização ---

func (s *Server) handleTwoFactorRequire(w http.ResponseWriter, r *http.Request) {
	on := r.FormValue("require") == "1"
	if err := s.svc.RequireTwoFactor(r.Context(), *auth.UserFrom(r.Context()), on); err != nil {
		s.fail(w, r, err)
		return
	}
	message := "twofactor.org_released"
	if on {
		message = "twofactor.org_enabled"
	}
	s.setFlash(w, "success", message)
	http.Redirect(w, r, "/organization", http.StatusSeeOther)
}
