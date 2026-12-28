// Package api expõe a API REST /api/v1, usada pelos pipelines de CI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// Server implementa os endpoints da API.
type Server struct {
	svc *service.Services
	log *slog.Logger
}

func New(svc *service.Services, log *slog.Logger) *Server {
	return &Server{svc: svc, log: log}
}

type ctxKey int

const ctxUser ctxKey = 0

// Routes monta as rotas da API. Elas ficam fora do grupo das telas: aqui não há
// sessão nem CSRF, a autenticação é por token.
func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()

	r.Get("/openapi.json", s.handleOpenAPI)

	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)

		r.Get("/me", s.handleMe)
		r.Get("/projects", s.handleProjects)
		r.Get("/attachments/{attachmentID}", s.handleAttachment)

		r.Route("/projects/{projectKey}", func(r chi.Router) {
			r.Get("/", s.handleProject)
			r.Get("/accounts", s.handleAccounts)

			r.Get("/docs", s.handleDocList)
			r.Post("/docs", s.handleDocPropose)
			r.Get("/docs/export.zip", s.handleDocExport)
			r.Post("/docs/attachments", s.handleDocAttachment)
			r.Get("/docs/changes", s.handleDocChanges)
			r.Get("/docs/rules", s.handleDocRules)
			r.Get("/docs/{docID}", s.handleDoc)
			r.Get("/docs/{docID}/versions", s.handleDocVersions)
			r.Get("/docs/{docID}/versions/{number}", s.handleDocVersion)

			r.Get("/cases", s.handleCaseList)
			r.Post("/cases", s.handleCaseCreate)
			r.Get("/cases/{caseKey}", s.handleCase)
			r.Put("/cases/{caseKey}", s.handleCaseUpdate)

			// O pipeline manda tudo de uma vez em /results. Quem executa caso a
			// caso abre a run e usa os endpoints da execução.
			r.Post("/results", s.handleResults)
			r.Get("/runs", s.handleRunList)
			r.Post("/runs", s.handleRunOpen)
			r.Get("/executions/{executionID}", s.handleExecution)
			r.Post("/executions/{executionID}/close", s.handleExecutionClose)
			r.Get("/executions/{executionID}/cases/{caseKey}", s.handleExecutionCase)
			r.Put("/executions/{executionID}/cases/{caseKey}", s.handleExecutionRecord)
			r.Post("/executions/{executionID}/cases/{caseKey}/attachments", s.handleExecutionAttachment)

			r.Get("/bugs", s.handleBugList)
			r.Post("/bugs", s.handleBugs)
			r.Get("/bugs/{bugKey}", s.handleBug)
			r.Patch("/bugs/{bugKey}", s.handleBugUpdate)
			r.Post("/bugs/{bugKey}/attachments", s.handleBugAttachment)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "endpoint não encontrado")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "método não suportado neste endpoint")
	})

	return r
}

// authenticate exige o cabeçalho Authorization: Bearer <token>.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		value, ok := strings.CutPrefix(header, "Bearer ")
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="batata"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "informe o cabeçalho Authorization: Bearer <token>")
			return
		}

		user, err := s.svc.AuthenticateToken(r.Context(), value)
		if err != nil {
			if errors.Is(err, service.ErrInvalidToken) {
				writeError(w, http.StatusUnauthorized, "invalid_token", "token inválido ou revogado")
				return
			}
			s.fail(w, r, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxUser, user)))
	})
}

func userFrom(ctx context.Context) domain.User {
	user, _ := ctx.Value(ctxUser).(domain.User)
	return user
}

// fail traduz os erros de domínio em respostas JSON.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *domain.ValidationError
	switch {
	case errors.As(err, &verr):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":   "validation_failed",
			"message": "corpo inválido",
			"fields":  verr.Fields,
		})
	case errors.Is(err, service.ErrUnknownProject), errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "recurso não encontrado")
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "sem permissão para esta operação")
	case errors.Is(err, service.ErrExecutionClosed):
		writeError(w, http.StatusConflict, "execution_closed", "execução encerrada não pode ser alterada")
	case errors.Is(err, service.ErrRunEmpty):
		writeError(w, http.StatusUnprocessableEntity, "run_empty", "nenhum dos casos enviados tem versão pronta neste projeto")
	case errors.Is(err, service.ErrCaseNotReady):
		writeError(w, http.StatusUnprocessableEntity, "case_not_ready", "apenas casos com versão pronta entram em uma run")
	default:
		s.log.ErrorContext(r.Context(), "erro na API", "erro", err, "rota", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
	}
}

// decode lê o corpo JSON recusando campos desconhecidos, para o pipeline
// perceber erros de digitação em vez de perdê-los em silêncio.
func decode(r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 5<<20))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

// BaseURL é o endereço público da instalação: o configurado ou, na falta dele,
// o mesmo pelo qual a requisição chegou.
func BaseURL(configured string, r *http.Request) string {
	if configured != "" {
		return configured
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// link monta o endereço de uma tela, para quem usa a API mostrar às pessoas.
func (s *Server) link(r *http.Request, format string, args ...any) string {
	return BaseURL(s.svc.BaseURL(), r) + fmt.Sprintf(format, args...)
}

// readBody lê o JSON e já responde o erro, se houver.
func readBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := decode(r, target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "JSON inválido: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}
