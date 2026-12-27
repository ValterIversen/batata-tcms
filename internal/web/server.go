package web

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/config"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// Server monta as rotas HTML da aplicação.
type Server struct {
	svc      *service.Services
	bundle   *i18n.Bundle
	sessions *auth.Manager
	assets   fs.FS
	log      *slog.Logger
	cfg      config.Config
	oneshot  *oneshotStore
	now      func() time.Time
	api      http.Handler
}

// WithAPI monta a API REST em /api/v1.
func (s *Server) WithAPI(handler http.Handler) *Server {
	s.api = handler
	return s
}

func NewServer(svc *service.Services, bundle *i18n.Bundle, sessions *auth.Manager, assets fs.FS, log *slog.Logger, cfg config.Config) *Server {
	return &Server{
		svc:      svc,
		bundle:   bundle,
		sessions: sessions,
		assets:   assets,
		log:      log,
		cfg:      cfg,
		oneshot:  newOneshotStore(2 * time.Minute),
		now:      func() time.Time { return time.Now() },
	}
}

const (
	passwordPath = "/account/password"
	// projectCookie lembra o último projeto aberto, para a navegação não
	// perder o contexto entre as telas.
	projectCookie = "batata_project"
)

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
	r.Use(limitBody)

	// A API REST fica fora do grupo das telas: sem sessão e sem CSRF, porque a
	// autenticação dela é por token.
	if s.api != nil {
		r.Mount("/api/v1", s.api)
	}

	// Arquivos estáticos são imutáveis: a URL carrega a versão do build.
	r.Handle("/static/*", s.staticHandler())
	r.Get("/logo", s.handleLogo)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.Group(func(r chi.Router) {
		r.Use(s.sessions.Load)
		r.Use(limitAnonymous)
		r.Use(auth.VerifyCSRF)
		r.Use(s.requireSetup)

		// Telas públicas.
		r.Get("/setup", s.handleSetupForm)
		r.Post("/setup", s.handleSetupSubmit)
		r.Get("/login", s.handleLoginForm)
		r.Post("/login", s.handleLoginSubmit)
		r.Get(loginCode.path, s.handleLoginCodeForm)
		r.Post(loginCode.path, s.handleLoginCodeSubmit)
		r.Post(loginCode.path+"/resend", s.handleCodeResend(loginCode))
		r.Post("/logout", s.handleLogout)
		r.Get("/forgot-password", s.handleForgotForm)
		r.Post("/forgot-password", s.handleForgotSubmit)
		r.Get("/reset-password", s.handleResetForm)
		r.Post("/reset-password", s.handleResetSubmit)

		// Telas autenticadas.
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireUser(passwordPath))

			r.Get("/", s.handleDashboard)

			r.Get("/account", s.handleAccountForm)
			r.Post("/account", s.handleAccountSubmit)
			r.Get(passwordPath, s.handlePasswordForm)
			r.Post(passwordPath, s.handlePasswordSubmit)
			r.Get(enableCode.path, s.handleTwoFactorForm)
			r.Post(enableCode.path, s.handleTwoFactorStart)
			r.Post(enableCode.path+"/resend", s.handleCodeResend(enableCode))
			r.Post(enableCode.path+"/enable", s.handleTwoFactorEnable)
			r.Post(enableCode.path+"/disable", s.handleTwoFactorDisable)

			r.Get("/account/tokens", s.handleTokenList)
			r.Post("/account/tokens", s.handleTokenCreate)
			r.Post("/account/tokens/{tokenID}/revoke", s.handleTokenRevoke)

			r.Get("/api/docs", s.handleAPIDocs)

			r.Route("/projects", func(r chi.Router) {
				r.Get("/", s.handleProjectList)
				r.Get("/new", s.handleProjectNew)
				r.Post("/", s.handleProjectCreate)
				r.Route("/{projectID}", func(r chi.Router) {
					r.Get("/", s.handleProjectDetail)
					r.Get("/edit", s.handleProjectEdit)
					r.Post("/edit", s.handleProjectUpdate)
					r.Post("/members", s.handleProjectMemberSet)
					r.Post("/members/new", s.handleProjectPersonCreate)
					r.Post("/members/remove", s.handleProjectMemberRemove)

					// Suítes e casos de teste vivem dentro do projeto.
					r.Post("/suites", s.handleSuiteCreate)
					r.Post("/suites/{suiteID}/rename", s.handleSuiteRename)
					r.Post("/suites/{suiteID}/move", s.handleSuiteMove)
					r.Post("/suites/{suiteID}/archive", s.handleSuiteArchive)
					r.Post("/suites/{suiteID}/restore", s.handleSuiteRestore)
					r.Post("/suites/{suiteID}/delete", s.handleSuiteDelete)

					r.Route("/runs", func(r chi.Router) {
						r.Get("/", s.handleRunList)
						r.Get("/new", s.handleRunNew)
						r.Post("/", s.handleRunCreate)
						r.Get("/{runID}", s.handleRunDetail)
						r.Get("/{runID}/edit", s.handleRunEdit)
						r.Post("/{runID}/edit", s.handleRunUpdate)
						r.Post("/{runID}/archive", s.handleRunArchive)
						r.Post("/{runID}/restore", s.handleRunRestore)
						r.Post("/{runID}/delete", s.handleRunDelete)
						r.Post("/{runID}/cases", s.handleRunAddCase)
						r.Post("/{runID}/cases/{caseID}/remove", s.handleRunRemoveCase)
						r.Post("/{runID}/plans", s.handleRunAddPlan)
						r.Post("/{runID}/cases/filter", s.handleRunAddFilter)

						// Execuções da run.
						r.Post("/{runID}/executions", s.handleExecutionStart)
						r.Get("/{runID}/executions/{executionID}", s.handleExecutionDetail)
						r.Post("/{runID}/executions/{executionID}/close", s.handleExecutionClose)
						r.Post("/{runID}/executions/{executionID}/cases/{caseID}/result", s.handleExecutionRecord)
						r.Post("/{runID}/executions/{executionID}/cases/{caseID}/assign", s.handleExecutionAssign)
						r.Post("/{runID}/executions/{executionID}/cases/{caseID}/attachments", s.handleExecutionAttach)
						r.Get("/{runID}/executions/{executionID}/report", s.handleBugReport)
						r.Get("/{runID}/executions/{executionID}/summary", s.handleExecutionSummary)
						r.Get("/{runID}/executions/{executionID}/summary/export.csv", s.handleExecutionSummaryCSV)
					})

					r.Get("/accounts", s.handleAccountList)
					r.Post("/accounts", s.handleAccountCreate)
					r.Post("/accounts/{accountID}", s.handleAccountUpdate)
					r.Post("/accounts/{accountID}/delete", s.handleAccountDelete)

					r.Get("/tags", s.handleTagList)
					r.Post("/tags/delete", s.handleTagDelete)

					r.Get("/agent", s.handleAgent)
					r.Get("/agent/skill.zip", s.handleAgentSkill)

					r.Get("/webhooks", s.handleWebhookList)
					r.Post("/webhooks", s.handleWebhookCreate)
					r.Post("/webhooks/{webhookID}", s.handleWebhookUpdate)
					r.Post("/webhooks/{webhookID}/delete", s.handleWebhookDelete)

					r.Get("/reports", s.handleProjectReport)
					r.Get("/reports/export.csv", s.handleProjectReportCSV)

					r.Route("/bugs", func(r chi.Router) {
						r.Get("/", s.handleBugList)
						r.Get("/new", s.handleBugNew)
						r.Post("/", s.handleBugCreate)
						r.Get("/{bugID}", s.handleBugDetail)
						r.Get("/{bugID}/edit", s.handleBugEdit)
						r.Post("/{bugID}/edit", s.handleBugUpdate)
						r.Post("/{bugID}/status", s.handleBugStatus)
						r.Post("/{bugID}/delete", s.handleBugDelete)
						r.Post("/{bugID}/attachments", s.handleBugAttach)
					})

					r.Route("/docs", func(r chi.Router) {
						r.Get("/", s.handleDocHome)
						r.Get("/new", s.handleDocNew)
						r.Post("/", s.handleDocCreate)
						r.Post("/preview", s.handleDocPreview)
						r.Post("/attachments", s.handleDocAttach)
						r.Get("/export.zip", s.handleDocExport)
						r.Get("/changes", s.handleDocChanges)
						r.Get("/rules", s.handleDocRules)
						r.Get("/{docID}", s.handleDocDetail)
						r.Get("/{docID}/edit", s.handleDocEdit)
						r.Post("/{docID}/edit", s.handleDocUpdate)
						r.Post("/{docID}/move", s.handleDocMove)
						r.Post("/{docID}/shift", s.handleDocShift)
						r.Post("/{docID}/review", s.handleDocReview)
						r.Post("/{docID}/archive", s.handleDocArchive)
						r.Post("/{docID}/restore", s.handleDocRestore)
						r.Post("/{docID}/delete", s.handleDocDelete)
						r.Get("/{docID}/history", s.handleDocHistory)
						r.Post("/{docID}/history/{number}/restore", s.handleDocVersionRestore)
						r.Get("/{docID}/proposal", s.handleDocProposal)
						r.Post("/{docID}/proposal/approve", s.handleDocApprove)
						r.Post("/{docID}/proposal/discard", s.handleDocDiscard)
					})

					r.Route("/plans", func(r chi.Router) {
						r.Get("/", s.handlePlanList)
						r.Get("/new", s.handlePlanNew)
						r.Post("/", s.handlePlanCreate)
						r.Get("/{planID}", s.handlePlanDetail)
						r.Get("/{planID}/edit", s.handlePlanEdit)
						r.Post("/{planID}/edit", s.handlePlanUpdate)
						r.Post("/{planID}/delete", s.handlePlanDelete)
						r.Post("/{planID}/cases", s.handlePlanAddCase)
						r.Post("/{planID}/cases/filter", s.handlePlanAddFilter)
						r.Post("/{planID}/cases/{caseID}/remove", s.handlePlanRemoveCase)
						r.Post("/{planID}/cases/{caseID}/sync", s.handlePlanSyncCase)
					})

					r.Route("/cases", func(r chi.Router) {
						r.Get("/", s.handleCaseList)
						r.Get("/new", s.handleCaseNew)
						r.Post("/", s.handleCaseCreate)
						r.Post("/bulk", s.handleCaseBulk)
						r.Get("/import", s.handleImportForm)
						r.Post("/import", s.handleImport)
						r.Get("/import/template.csv", s.handleImportTemplate)
						r.Get("/{caseID}", s.handleCaseDetail)
						r.Post("/{caseID}/move", s.handleCaseMove)
						r.Post("/{caseID}/duplicate", s.handleCaseDuplicate)
						r.Post("/{caseID}/archive", s.handleCaseArchive)
						r.Post("/{caseID}/restore", s.handleCaseRestore)
						r.Post("/{caseID}/delete", s.handleCaseDelete)
						r.Get("/{caseID}/versions/{versionID}/edit", s.handleCaseEdit)
						r.Post("/{caseID}/versions/{versionID}", s.handleCaseUpdate)
						r.Post("/{caseID}/versions/{versionID}/ready", s.handleCaseMarkReady)
						r.Post("/{caseID}/versions/{versionID}/draft", s.handleCaseNewDraft)
						r.Post("/{caseID}/versions/{versionID}/docs-checked", s.handleCaseDocsChecked)
					})
					r.Post("/archive", s.handleProjectArchive)
					r.Post("/restore", s.handleProjectRestore)
					r.With(auth.RequireRoot).Post("/delete", s.handleProjectDelete)
				})
			})

			r.Route("/users", func(r chi.Router) {
				r.Use(auth.RequireRoot)
				r.Get("/", s.handleUserList)
				r.Get("/new", s.handleUserNew)
				r.Post("/", s.handleUserCreate)
				r.Get("/{userID}/edit", s.handleUserEdit)
				r.Post("/{userID}/edit", s.handleUserUpdate)
				r.Post("/{userID}/active", s.handleUserSetActive)
				r.Post("/{userID}/delete", s.handleUserDelete)
				r.Post("/{userID}/reset-password", s.handleUserResetPassword)
			})

			r.Route("/profiles", func(r chi.Router) {
				r.Use(auth.RequireRoot)
				r.Get("/", s.handleProfileList)
				r.Get("/new", s.handleProfileNew)
				r.Post("/", s.handleProfileCreate)
				r.Get("/{profileID}/edit", s.handleProfileEdit)
				r.Post("/{profileID}", s.handleProfileUpdate)
				r.Post("/{profileID}/delete", s.handleProfileDelete)
			})

			r.With(auth.RequireRoot).Get("/organization", s.handleOrganizationForm)
			r.With(auth.RequireRoot).Post("/organization", s.handleOrganizationSubmit)
			r.With(auth.RequireRoot).Post("/organization/two-factor", s.handleTwoFactorRequire)

			// Anexos são acessados por id, com a permissão resolvida a partir do
			// projeto dono.
			r.Get("/attachments/{attachmentID}", s.handleAttachmentDownload)
			r.Post("/attachments/{attachmentID}/delete", s.handleAttachmentDelete)

			r.Route("/case-types", func(r chi.Router) {
				r.Use(auth.RequireRoot)
				r.Get("/", s.handleCaseTypeList)
				r.Post("/", s.handleCaseTypeCreate)
				r.Post("/{typeID}", s.handleCaseTypeUpdate)
			})
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		s.renderStatus(w, r, http.StatusNotFound)
	})

	return r
}

// requireSetup leva para a tela de configuração inicial enquanto a organização
// não existir, e a esconde depois que ela é criada.
func (s *Server) requireSetup(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		needs, err := s.svc.NeedsSetup(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}

		switch {
		case needs && r.URL.Path != "/setup":
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
		case !needs && r.URL.Path == "/setup":
			http.Redirect(w, r, "/", http.StatusSeeOther)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// page monta o contexto comum das telas: idioma, usuário, organização, tema,
// CSRF e a mensagem passageira.
func (s *Server) page(w http.ResponseWriter, r *http.Request) view.Page {
	ctx := r.Context()
	user := auth.UserFrom(ctx)

	var org domain.Organization
	if o, err := s.svc.GetOrganization(ctx); err == nil {
		org = o
	}

	userLocale := ""
	theme := "system"
	if user != nil {
		userLocale = user.Locale
		theme = user.Theme
	}

	locale := i18n.Resolve(userLocale, org.DefaultLocale, r)

	page := view.Page{
		T:     s.bundle.For(locale),
		User:  user,
		Org:   org,
		CSRF:  auth.CSRFToken(ctx),
		Path:  r.URL.Path,
		Theme: theme,
		Flash: s.popFlash(w, r),
	}

	if user != nil {
		s.attachProject(w, r, &page, *user)
	}

	return page
}

// attachProject descobre o projeto em foco e a seção aberta. O projeto vem da
// URL e, na falta dela, do último visitado — assim a lateral continua mostrando
// as seções mesmo em telas fora do projeto, como a conta do usuário.
func (s *Server) attachProject(w http.ResponseWriter, r *http.Request, page *view.Page, user domain.User) {
	ctx := r.Context()

	all, err := s.svc.ListProjects(ctx, user, true)
	if err != nil {
		s.log.WarnContext(ctx, "falha ao listar projetos para a navegação", "erro", err)
		return
	}
	// Os arquivados ficam fora da navegação, mas quem gerencia só um deles ainda
	// pode criar outro projeto.
	page.CanCreateProjects = user.IsRoot
	memberships := make([]domain.ProjectMembership, 0, len(all))
	for _, membership := range all {
		page.CanCreateProjects = page.CanCreateProjects || membership.Access.Can(domain.ManageProject)
		if !membership.Project.Archived {
			memberships = append(memberships, membership)
		}
	}
	page.Projects = memberships
	page.Section = sectionFromPath(r.URL.Path)

	projectID := projectIDFromPath(r.URL.Path)
	if projectID == 0 {
		projectID = s.lastProject(r)
	}

	// O projeto precisa existir e estar entre os que o usuário enxerga.
	for _, membership := range memberships {
		if membership.Project.ID == projectID {
			project := membership.Project
			page.Project = &project
			break
		}
	}
	// Sem escolha válida, abre no primeiro projeto disponível.
	if page.Project == nil && len(memberships) > 0 {
		project := memberships[0].Project
		page.Project = &project
	}

	if page.Project == nil {
		return
	}

	if access, err := s.svc.AccessFor(ctx, user, page.Project.ID); err == nil {
		page.Access = access
	}

	s.rememberProject(w, page.Project.ID)
}

// lastProject lê o projeto guardado no cookie.
func (s *Server) lastProject(r *http.Request) int64 {
	c, err := r.Cookie(projectCookie)
	if err != nil {
		return 0
	}
	id, err := strconv.ParseInt(c.Value, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func (s *Server) rememberProject(w http.ResponseWriter, projectID int64) {
	http.SetCookie(w, &http.Cookie{
		Name:     projectCookie,
		Value:    strconv.FormatInt(projectID, 10),
		Path:     "/",
		MaxAge:   int((90 * 24 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

// projectIDFromPath lê o id em /projects/{id}/...
func projectIDFromPath(path string) int64 {
	rest, ok := strings.CutPrefix(path, "/projects/")
	if !ok {
		return 0
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// sectionFromPath identifica a seção aberta dentro do projeto.
func sectionFromPath(path string) string {
	rest, ok := strings.CutPrefix(path, "/projects/")
	if !ok {
		return ""
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[1] == "" {
		return "overview"
	}
	switch parts[1] {
	case "cases", "plans", "runs", "bugs", "docs", "reports", "webhooks", "accounts", "agent":
		return parts[1]
	default:
		return "overview"
	}
}

// limitBody barra corpos maiores que o maior upload aceito. Vale para todas as
// rotas porque o formulário é lido já na checagem de CSRF, antes do login. A
// folga cobre os demais campos do formulário.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, files.MaxSize+1<<20)
		next.ServeHTTP(w, r)
	})
}

// limitAnonymous aperta o limite para quem não entrou: sem sessão, o maior envio
// é a logo da configuração inicial.
func limitAnonymous(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.UserFrom(r.Context()) == nil {
			r.Body = http.MaxBytesReader(w, r.Body, 2*maxLogoBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// render escreve um componente templ na resposta.
func (s *Server) render(w http.ResponseWriter, r *http.Request, component templComponent) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := component.Render(r.Context(), w); err != nil {
		s.log.ErrorContext(r.Context(), "falha ao renderizar", "erro", err, "rota", r.URL.Path)
	}
}

// fail traduz os erros de domínio em páginas de erro.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		s.renderStatus(w, r, http.StatusNotFound)
	case errors.Is(err, domain.ErrForbidden):
		s.renderStatus(w, r, http.StatusForbidden)
	case errors.Is(err, http.ErrNotMultipart):
		// Um arquivo que não veio como arquivo é erro de quem enviou.
		s.renderStatus(w, r, http.StatusBadRequest)
	default:
		s.log.ErrorContext(r.Context(), "erro interno", "erro", err, "rota", r.URL.Path)
		s.renderStatus(w, r, http.StatusInternalServerError)
	}
}

func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, status int) {
	p := s.page(w, r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := view.ErrorPage(p, status).Render(r.Context(), w); err != nil {
		s.log.ErrorContext(r.Context(), "falha ao renderizar erro", "erro", err)
	}
}

func (s *Server) staticHandler() http.Handler {
	fileServer := http.FileServer(http.FS(s.assets))
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A URL já carrega a versão do build, então o cache pode ser longo.
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, r)
	}))
}

// handleLogo serve a logo guardada no banco.
func (s *Server) handleLogo(w http.ResponseWriter, r *http.Request) {
	logo, mime, err := s.svc.OrganizationLogo(r.Context())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(logo)
}
