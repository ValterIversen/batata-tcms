package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// handleSetupForm mostra a tela de boas-vindas com a paleta padrão.
func (s *Server) handleSetupForm(w http.ResponseWriter, r *http.Request) {
	form := view.NewForm()
	form.Values["color_primary"] = "#2563eb"
	form.Values["color_secondary"] = "#0f172a"
	form.Values["color_accent"] = "#16a34a"

	s.render(w, r, view.SetupPage(s.page(w, r), form))
}

func (s *Server) handleSetupSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxLogoBytes); err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(formValues(r,
		"org_name", "color_primary", "color_secondary", "color_accent",
		"locale", "root_name", "root_email",
	))

	logo, mime, err := uploadedImage(r, "logo")
	if err != nil {
		form.Errors["logo"] = "err.logo_format"
		s.render(w, r, view.SetupPage(s.page(w, r), form))
		return
	}

	user, err := s.svc.Setup(r.Context(), service.SetupInput{
		OrgName:        form.Value("org_name"),
		ColorPrimary:   form.Value("color_primary"),
		ColorSecondary: form.Value("color_secondary"),
		ColorAccent:    form.Value("color_accent"),
		Locale:         form.Value("locale"),
		Logo:           logo,
		LogoMime:       mime,
		RootName:       form.Value("root_name"),
		RootEmail:      form.Value("root_email"),
		RootPassword:   r.FormValue("root_password"),
	})
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.SetupPage(s.page(w, r), form.WithValidation(err)))
			return
		}
		if errors.Is(err, service.ErrAlreadySetup) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	// Já entra logado: a organização acabou de ser criada por esta pessoa.
	if err := s.sessions.Start(r.Context(), w, r, user); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "setup.done")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	if auth.UserFrom(r.Context()) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, view.LoginPage(s.page(w, r), view.NewForm()))
}

func (s *Server) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	form := view.FormFrom(formValues(r, "email"))

	user, err := s.svc.Authenticate(r.Context(), form.Value("email"), r.FormValue("password"), r.RemoteAddr)
	if errors.Is(err, service.ErrNeedsCode) {
		token, err := s.svc.SendLoginCode(r.Context(), user)
		if err != nil {
			s.failCode(w, r, err, codeScreen{path: "/login", restart: "/login"})
			return
		}
		s.sessions.SetCode(w, token)
		http.Redirect(w, r, loginCode.path, http.StatusSeeOther)
		return
	}
	if err != nil {
		page := s.page(w, r)
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			page.Flash = view.Error(page.T.T("login.invalid"))
		case errors.Is(err, service.ErrAccountLocked):
			page.Flash = view.Error(page.T.T("login.locked"))
		case errors.Is(err, service.ErrAccountInactive):
			page.Flash = view.Error(page.T.T("login.inactive"))
		default:
			s.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		s.render(w, r, view.LoginPage(page, form))
		return
	}

	s.enter(w, r, user)
}

// enter abre a sessão de quem passou por todas as etapas.
func (s *Server) enter(w http.ResponseWriter, r *http.Request, user domain.User) {
	if err := s.sessions.Start(r.Context(), w, r, user); err != nil {
		s.fail(w, r, err)
		return
	}
	if user.MustChangePassword {
		http.Redirect(w, r, passwordPath, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.End(r.Context(), w, r); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) handlePasswordForm(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	s.render(w, r, view.ChangePasswordPage(p, view.NewForm(), p.User.MustChangePassword))
}

func (s *Server) handlePasswordSubmit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.NewForm()

	current := r.FormValue("current_password")
	next := r.FormValue("new_password")
	confirm := r.FormValue("confirm_password")

	if next != confirm {
		form.Errors["confirm_password"] = "err.password_mismatch"
		s.render(w, r, view.ChangePasswordPage(p, form, p.User.MustChangePassword))
		return
	}

	if err := s.svc.ChangePassword(r.Context(), p.User.ID, current, next); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.ChangePasswordPage(p, form.WithValidation(err), p.User.MustChangePassword))
			return
		}
		s.fail(w, r, err)
		return
	}
	// As outras sessões da conta acabaram; esta recomeça.
	if err := s.sessions.Start(r.Context(), w, r, *p.User); err != nil {
		s.fail(w, r, err)
		return
	}

	message := "password.changed"
	if !p.User.MustChangePassword {
		message = "password.changed_everywhere"
	}
	s.setFlash(w, "success", message)
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}

func (s *Server) handleForgotForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, view.ForgotPasswordPage(s.page(w, r), s.svc.CanRecoverByEmail()))
}

// handleForgotSubmit responde sempre igual, para não revelar quais contas
// existem.
func (s *Server) handleForgotSubmit(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.RequestPasswordReset(r.Context(), strings.TrimSpace(r.FormValue("email"))); err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "success", "recover.sent")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) handleResetForm(w http.ResponseWriter, r *http.Request) {
	// O link carrega o token: ele não pode vazar para outros sites.
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.render(w, r, view.ResetPasswordPage(s.page(w, r), view.NewForm(), r.URL.Query().Get("token")))
}

func (s *Server) handleResetSubmit(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	next := r.FormValue("new_password")

	if next != r.FormValue("confirm_password") {
		form := view.NewForm()
		form.Errors["confirm_password"] = "err.password_mismatch"
		s.render(w, r, view.ResetPasswordPage(s.page(w, r), form, token))
		return
	}

	err := s.svc.ResetPasswordWithLink(r.Context(), token, next)
	var verr *domain.ValidationError
	switch {
	case errors.As(err, &verr):
		s.render(w, r, view.ResetPasswordPage(s.page(w, r), view.NewForm().WithValidation(err), token))
	case errors.Is(err, service.ErrInvalidResetLink):
		s.setFlash(w, "error", "recover.invalid")
		http.Redirect(w, r, "/forgot-password", http.StatusSeeOther)
	case err != nil:
		s.fail(w, r, err)
	default:
		s.setFlash(w, "success", "recover.done")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}
