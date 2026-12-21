package service

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// Services reúne os casos de uso da aplicação. As telas e a API chamam os
// mesmos métodos, então as duas nunca divergem de comportamento.
type Services struct {
	store *store.Store
	files *files.Storage
	now   func() time.Time

	// Usados pelos webhooks; nulos nos testes, que não falam com a rede.
	webhookClient *http.Client
	log           *slog.Logger

	// Usados nos textos que saem do sistema: e-mails e webhooks.
	bundle  *i18n.Bundle
	baseURL string
	mailer  Mailer
}

// Mailer envia um e-mail de texto simples.
type Mailer interface {
	Send(to, subject, body string) error
}

func New(s *store.Store) *Services {
	return &Services{store: s, now: func() time.Time { return time.Now().UTC() }}
}

// WithFiles liga o armazenamento de anexos. Sem ele, o sistema funciona, mas
// recusa uploads.
func (s *Services) WithFiles(storage *files.Storage) *Services {
	s.files = storage
	return s
}

// WithMessages liga os textos enviados para fora: o idioma vem do bundle e os
// links começam pela URL pública da instalação.
func (s *Services) WithMessages(bundle *i18n.Bundle, baseURL string) *Services {
	s.bundle = bundle
	s.baseURL = baseURL
	return s
}

// WithMailer liga o envio de e-mails, que é opcional.
func (s *Services) WithMailer(mailer Mailer) *Services {
	s.mailer = mailer
	return s
}

// link monta o endereço completo de uma tela. Sem URL pública configurada,
// devolve vazio.
func (s *Services) link(path string) string {
	if s.baseURL == "" {
		return ""
	}
	return s.baseURL + path
}

// BaseURL é a URL pública configurada, ou vazio.
func (s *Services) BaseURL() string { return s.baseURL }

// orgPrinter traduz no idioma padrão da organização, para mensagens que não têm
// um destinatário específico.
func (s *Services) orgPrinter(ctx context.Context) *i18n.Printer {
	var org domain.Organization
	if found, err := s.store.GetOrganization(ctx); err == nil {
		org = found
	}
	return s.bundle.For(org.DefaultLocale)
}

// WithClock permite fixar o relógio nos testes.
func (s *Services) WithClock(now func() time.Time) *Services {
	s.now = now
	return s
}

// Store expõe o repositório para leituras simples feitas pelos handlers.
func (s *Services) Store() *store.Store { return s.store }
