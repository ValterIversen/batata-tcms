package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// webhookTimeout limita cada entrega: um endpoint lento não pode segurar a
// aplicação.
const webhookTimeout = 10 * time.Second

func (s *Services) ListWebhooks(ctx context.Context, actor domain.User, projectID int64) ([]domain.Webhook, error) {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	// O segredo aparece na tela, então só quem administra o projeto vê a lista.
	if !access.CanAdmin() {
		return nil, domain.ErrForbidden
	}

	return s.store.ListWebhooks(ctx, projectID, false)
}

func (s *Services) CreateWebhook(ctx context.Context, actor domain.User, projectID int64, url, secret string, events []domain.WebhookEvent) (domain.Webhook, error) {
	if err := s.requireAdmin(ctx, actor, projectID); err != nil {
		return domain.Webhook{}, err
	}

	url = strings.TrimSpace(url)
	if !domain.ValidWebhookURL(url) {
		v := &domain.ValidationError{}
		v.Add("url", "err.link")
		return domain.Webhook{}, v
	}

	return s.store.CreateWebhook(ctx, projectID, url, strings.TrimSpace(secret), events, s.now())
}

func (s *Services) UpdateWebhook(ctx context.Context, actor domain.User, webhookID int64, url, secret string, events []domain.WebhookEvent, active bool) (domain.Webhook, error) {
	hook, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return domain.Webhook{}, err
	}
	if err := s.requireAdmin(ctx, actor, hook.ProjectID); err != nil {
		return domain.Webhook{}, err
	}

	url = strings.TrimSpace(url)
	if !domain.ValidWebhookURL(url) {
		v := &domain.ValidationError{}
		v.Add("url", "err.link")
		return domain.Webhook{}, v
	}

	return s.store.UpdateWebhook(ctx, webhookID, url, strings.TrimSpace(secret), events, active, s.now())
}

func (s *Services) DeleteWebhook(ctx context.Context, actor domain.User, webhookID int64) error {
	hook, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return err
	}
	if err := s.requireAdmin(ctx, actor, hook.ProjectID); err != nil {
		return err
	}

	return s.store.DeleteWebhook(ctx, webhookID)
}

func (s *Services) requireAdmin(ctx context.Context, actor domain.User, projectID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}
	return nil
}

// WithWebhooks liga o disparo de webhooks. Sem isso, os eventos são ignorados,
// o que mantém os testes rápidos e sem rede.
func (s *Services) WithWebhooks(client *http.Client, log *slog.Logger) *Services {
	s.webhookClient = client
	s.log = log
	return s
}

// notify dispara os webhooks de um projeto para um evento. A entrega roda em
// segundo plano: o usuário não espera por sistema de terceiro.
func (s *Services) notify(projectID int64, event domain.WebhookEvent, payload any) {
	if s.webhookClient == nil {
		return
	}

	// O contexto da requisição já pode ter sido cancelado quando a entrega
	// acontecer, então a chamada externa usa um contexto próprio.
	go s.deliver(context.Background(), projectID, event, payload)
}

func (s *Services) deliver(ctx context.Context, projectID int64, event domain.WebhookEvent, payload any) {
	hooks, err := s.store.ListWebhooks(ctx, projectID, true)
	if err != nil {
		s.logWarn("falha ao listar webhooks", "erro", err, "projeto", projectID)
		return
	}

	body, err := json.Marshal(map[string]any{
		"event":      string(event),
		"project_id": projectID,
		"sent_at":    s.now().UTC().Format(time.RFC3339),
		"data":       payload,
	})
	if err != nil {
		s.logWarn("falha ao montar o corpo do webhook", "erro", err)
		return
	}

	for _, hook := range hooks {
		if !hook.Subscribes(event) {
			continue
		}
		s.send(ctx, hook, event, body)
	}
}

func (s *Services) send(ctx context.Context, hook domain.Webhook, event domain.WebhookEvent, body []byte) {
	ctx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(body))
	if err != nil {
		s.recordDelivery(hook.ID, 0, err.Error())
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "batata-tcms-webhook")
	req.Header.Set("X-Batata-Event", string(event))

	// Assinatura HMAC permite ao destino confirmar que a chamada veio daqui.
	if hook.Secret != "" {
		mac := hmac.New(sha256.New, []byte(hook.Secret))
		mac.Write(body)
		req.Header.Set("X-Batata-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}

	resp, err := s.webhookClient.Do(req)
	if err != nil {
		s.recordDelivery(hook.ID, 0, err.Error())
		return
	}
	defer resp.Body.Close()

	message := ""
	if resp.StatusCode >= 400 {
		message = fmt.Sprintf("resposta %d", resp.StatusCode)
	}
	s.recordDelivery(hook.ID, resp.StatusCode, message)
}

func (s *Services) recordDelivery(webhookID int64, status int, message string) {
	if err := s.store.RecordWebhookDelivery(context.Background(), webhookID, status, message, s.now()); err != nil {
		s.logWarn("falha ao registrar entrega de webhook", "erro", err, "webhook", webhookID)
	}
}

func (s *Services) logWarn(msg string, args ...any) {
	if s.log != nil {
		s.log.Warn(msg, args...)
	}
}
