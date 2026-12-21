package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ErrInvalidToken é devolvido quando o token não existe ou foi revogado.
var ErrInvalidToken = errors.New("token de API inválido")

// tokenPrefix identifica os tokens do Batata em ferramentas de varredura de
// segredos.
const tokenPrefix = "batata_"

// hashToken guarda apenas o resumo do token. Como o valor é aleatório e longo,
// SHA-256 sem salt basta: não há o que adivinhar por força bruta.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateAPIToken gera um token pessoal e devolve o valor em texto, que só
// aparece uma vez.
func (s *Services) CreateAPIToken(ctx context.Context, actor domain.User, name string) (domain.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return domain.APIToken{}, "", v
	}

	random, err := auth.RandomToken(32)
	if err != nil {
		return domain.APIToken{}, "", err
	}
	value := tokenPrefix + random

	token, err := s.store.CreateAPIToken(ctx, actor.ID, name, hashToken(value), value[:14], s.now())
	if err != nil {
		return domain.APIToken{}, "", err
	}

	return token, value, nil
}

func (s *Services) ListAPITokens(ctx context.Context, actor domain.User) ([]domain.APIToken, error) {
	return s.store.ListAPITokens(ctx, actor.ID)
}

// RevokeAPIToken desativa o token. Cada um só mexe nos próprios.
func (s *Services) RevokeAPIToken(ctx context.Context, actor domain.User, tokenID int64) error {
	token, err := s.store.GetAPIToken(ctx, tokenID)
	if err != nil {
		return err
	}
	if token.UserID != actor.ID {
		return domain.ErrForbidden
	}

	return s.store.RevokeAPIToken(ctx, tokenID, s.now())
}

// AuthenticateToken identifica o usuário dono de um token válido e registra o
// uso.
func (s *Services) AuthenticateToken(ctx context.Context, value string) (domain.User, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return domain.User{}, ErrInvalidToken
	}

	token, err := s.store.APITokenByHash(ctx, hashToken(value))
	if err != nil {
		if errIsNotFound(err) {
			return domain.User{}, ErrInvalidToken
		}
		return domain.User{}, err
	}

	user, err := s.store.GetUser(ctx, token.UserID)
	if err != nil {
		return domain.User{}, err
	}
	// Conta desativada invalida os tokens dela.
	if !user.Active {
		return domain.User{}, ErrInvalidToken
	}

	if err := s.store.TouchAPIToken(ctx, token.ID, s.now()); err != nil {
		return domain.User{}, err
	}

	user.Via = token.Name
	return user, nil
}
