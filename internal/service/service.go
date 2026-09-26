package service

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/valteriversen/batata-tcms/internal/files"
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

// WithClock permite fixar o relógio nos testes.
func (s *Services) WithClock(now func() time.Time) *Services {
	s.now = now
	return s
}

// Store expõe o repositório para leituras simples feitas pelos handlers.
func (s *Services) Store() *store.Store { return s.store }
