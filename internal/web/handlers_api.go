package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/api"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// --- Tokens pessoais ---

func (s *Server) handleTokenList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	tokens, err := s.svc.ListAPITokens(r.Context(), *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// O valor do token só existe na volta da criação, guardado por segundos.
	_, secret := s.oneshot.take(r.URL.Query().Get("tp"))

	s.render(w, r, view.TokensPage(p, view.TokensData{
		Tokens:   tokens,
		Form:     view.NewForm(),
		NewToken: secret,
	}))
}

func (s *Server) handleTokenCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "name"))

	_, value, err := s.svc.CreateAPIToken(r.Context(), *p.User, form.Value("name"))
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			tokens, listErr := s.svc.ListAPITokens(r.Context(), *p.User)
			if listErr != nil {
				s.fail(w, r, listErr)
				return
			}
			s.render(w, r, view.TokensPage(p, view.TokensData{
				Tokens: tokens,
				Form:   form.WithValidation(err),
			}))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.redirectWithSecret(w, r, "/account/tokens", form.Value("name"), value, "tokens.created")
}

func (s *Server) handleTokenRevoke(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	tokenID, err := idParam(r, "tokenID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.RevokeAPIToken(r.Context(), *p.User, tokenID); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "tokens.revoked")
	http.Redirect(w, r, "/account/tokens", http.StatusSeeOther)
}

// --- Webhooks do projeto ---

func (s *Server) handleWebhookList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	hooks, err := s.svc.ListWebhooks(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.WebhooksPage(p, view.WebhooksData{
		Project:  project,
		Webhooks: hooks,
		Form:     view.NewForm(),
	}))
}

func (s *Server) handleWebhookCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(formValues(r, "url", "secret"))

	if _, err := s.svc.CreateWebhook(r.Context(), *p.User, project.ID, form.Value("url"), form.Value("secret"), eventsFromForm(r)); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			hooks, listErr := s.svc.ListWebhooks(r.Context(), *p.User, project.ID)
			if listErr != nil {
				s.fail(w, r, listErr)
				return
			}
			s.render(w, r, view.WebhooksPage(p, view.WebhooksData{
				Project:  project,
				Webhooks: hooks,
				Form:     form.WithValidation(err),
			}))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "webhooks.created")
	http.Redirect(w, r, projectPath(project.ID)+"/webhooks", http.StatusSeeOther)
}

func (s *Server) handleWebhookUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	webhookID, err := idParam(r, "webhookID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	active := r.FormValue("active") == "true"

	if _, err := s.svc.UpdateWebhook(r.Context(), *p.User, webhookID, r.FormValue("url"), r.FormValue("secret"), eventsFromForm(r), active); err != nil {
		s.flashValidationOrFail(w, r, err, projectPath(project.ID)+"/webhooks")
		return
	}

	s.setFlash(w, "success", "webhooks.updated")
	http.Redirect(w, r, projectPath(project.ID)+"/webhooks", http.StatusSeeOther)
}

func (s *Server) handleWebhookDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	webhookID, err := idParam(r, "webhookID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteWebhook(r.Context(), *p.User, webhookID); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "webhooks.deleted")
	http.Redirect(w, r, projectPath(project.ID)+"/webhooks", http.StatusSeeOther)
}

func eventsFromForm(r *http.Request) []domain.WebhookEvent {
	events := []domain.WebhookEvent{}
	for _, value := range r.Form["events"] {
		if domain.ValidWebhookEvent(value) {
			events = append(events, domain.WebhookEvent(value))
		}
	}
	return events
}

// --- Documentação ---

// handleAPIDocs monta a página a partir do próprio documento OpenAPI, então a
// documentação nunca fica fora de sincronia com a especificação publicada.
func (s *Server) handleAPIDocs(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	endpoints, err := parseEndpoints(api.Spec())
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.APIDocsPage(p, view.APIDocsData{
		BaseURL:   api.BaseURL(s.cfg.BaseURL, r) + "/api/v1",
		Endpoints: endpoints,
	}))
}

// parseEndpoints lê os caminhos do OpenAPI na ordem em que aparecem.
func parseEndpoints(spec []byte) ([]view.APIEndpoint, error) {
	var document struct {
		Paths map[string]map[string]struct {
			Summary     string `json:"summary"`
			Description string `json:"description"`
		} `json:"paths"`
	}

	if err := json.Unmarshal(spec, &document); err != nil {
		return nil, err
	}

	paths := make([]string, 0, len(document.Paths))
	for path := range document.Paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	endpoints := make([]view.APIEndpoint, 0, len(paths))
	for _, path := range paths {
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			operation, ok := document.Paths[path][method]
			if !ok {
				continue
			}
			endpoints = append(endpoints, view.APIEndpoint{
				Method:      upper(method),
				Path:        path,
				Summary:     operation.Summary,
				Description: operation.Description,
			})
		}
	}

	return endpoints, nil
}

func upper(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 32
		}
	}
	return string(out)
}

func webhookPath(projectID, webhookID int64) string {
	return projectPath(projectID) + "/webhooks/" + strconv.FormatInt(webhookID, 10)
}
