package domain

import (
	"strings"
	"time"
)

// APIToken é um token pessoal usado pelo pipeline de CI. O valor em si nunca é
// guardado: o banco tem apenas o hash e o prefixo, que serve para identificar o
// token na tela.
type APIToken struct {
	ID         int64
	UserID     int64
	Name       string
	Prefix     string
	LastUsedAt time.Time
	RevokedAt  time.Time
	CreatedAt  time.Time
}

// Active diz se o token ainda pode ser usado.
func (t APIToken) Active() bool { return t.RevokedAt.IsZero() }

// Used diz se o token já foi usado alguma vez.
func (t APIToken) Used() bool { return !t.LastUsedAt.IsZero() }

// WebhookEvent é um acontecimento que dispara um webhook.
type WebhookEvent string

const (
	// EventExecutionClosed avisa quando uma execução é encerrada.
	EventExecutionClosed WebhookEvent = "execution.closed"
	// EventBugCreated avisa quando um bug é registrado.
	EventBugCreated WebhookEvent = "bug.created"
)

// WebhookEvents lista os eventos disponíveis.
var WebhookEvents = []WebhookEvent{EventExecutionClosed, EventBugCreated}

func ValidWebhookEvent(s string) bool {
	for _, event := range WebhookEvents {
		if string(event) == s {
			return true
		}
	}
	return false
}

// Webhook é um endereço avisado quando algo acontece no projeto.
type Webhook struct {
	ID        int64
	ProjectID int64
	URL       string
	Secret    string
	Events    []WebhookEvent
	Active    bool

	LastStatus int
	LastError  string
	LastSentAt time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

// Subscribes diz se o webhook quer ser avisado de um evento. Sem eventos
// escolhidos, ele recebe todos.
func (w Webhook) Subscribes(event WebhookEvent) bool {
	if len(w.Events) == 0 {
		return true
	}
	for _, subscribed := range w.Events {
		if subscribed == event {
			return true
		}
	}
	return false
}

// EncodeEvents guarda os eventos como uma lista separada por vírgula.
func EncodeEvents(events []WebhookEvent) string {
	parts := make([]string, 0, len(events))
	for _, event := range events {
		parts = append(parts, string(event))
	}
	return strings.Join(parts, ",")
}

// DecodeEvents lê a lista guardada, descartando o que não for conhecido.
func DecodeEvents(raw string) []WebhookEvent {
	events := []WebhookEvent{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if ValidWebhookEvent(part) {
			events = append(events, WebhookEvent(part))
		}
	}
	return events
}

// ValidWebhookURL aceita apenas http e https, e recusa endereços vazios.
func ValidWebhookURL(url string) bool {
	lower := strings.ToLower(strings.TrimSpace(url))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

// ParseCaseKey extrai o número do caso a partir do identificador visível
// ("APP-12" → 12). Também aceita só o número, que é como alguns pipelines
// mandam.
func ParseCaseKey(projectKey, value string) (int64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}

	// Remove o prefixo do projeto, se vier.
	if prefix := strings.ToUpper(projectKey) + "-"; strings.HasPrefix(strings.ToUpper(value), prefix) {
		value = value[len(prefix):]
	}

	var seq int64
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, false
		}
		seq = seq*10 + int64(r-'0')
	}
	if seq == 0 {
		return 0, false
	}

	return seq, true
}

// ParseBugKey extrai o número do bug a partir do identificador visível
// ("APP-B7" → 7). Também aceita "B7" e "7".
func ParseBugKey(projectKey, value string) (int64, bool) {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, strings.ToUpper(projectKey)+"-")
	return ParseCaseKey("", strings.TrimPrefix(value, "B"))
}
