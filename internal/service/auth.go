package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
)

var (
	// ErrInvalidCredentials é devolvido tanto para e-mail inexistente quanto
	// para senha errada, para não revelar quais contas existem.
	ErrInvalidCredentials = errors.New("e-mail ou senha inválidos")
	ErrAccountLocked      = errors.New("muitas tentativas de login")
	ErrAccountInactive    = errors.New("conta desativada")
)

// Limite de força bruta: 5 falhas em 15 minutos bloqueiam novas tentativas.
const (
	maxLoginAttempts = 5
	loginWindow      = 15 * time.Minute
)

// Authenticate valida as credenciais aplicando o limite de tentativas.
func (s *Services) Authenticate(ctx context.Context, email, password, ip string) (domain.User, error) {
	email = strings.TrimSpace(email)
	now := s.now()

	attempts, err := s.store.CountRecentLoginAttempts(ctx, email, now.Add(-loginWindow))
	if err != nil {
		return domain.User{}, err
	}
	if attempts >= maxLoginAttempts {
		return domain.User{}, ErrAccountLocked
	}

	user, hash, err := s.store.GetUserWithHash(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Mesmo sem o usuário existir, registramos a tentativa para que o
			// limite valha também na varredura de e-mails.
			_ = s.store.RecordLoginAttempt(ctx, email, ip, now)
			return domain.User{}, ErrInvalidCredentials
		}
		return domain.User{}, err
	}

	ok, err := auth.VerifyPassword(password, hash)
	if err != nil || !ok {
		_ = s.store.RecordLoginAttempt(ctx, email, ip, now)
		return domain.User{}, ErrInvalidCredentials
	}

	if !user.Active {
		return domain.User{}, ErrAccountInactive
	}

	if err := s.store.ClearLoginAttempts(ctx, email); err != nil {
		return domain.User{}, err
	}

	return user, nil
}

// ChangePassword troca a senha do próprio usuário, exigindo a senha atual.
func (s *Services) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	hash, err := s.store.GetUserHashByID(ctx, userID)
	if err != nil {
		return err
	}

	ok, err := auth.VerifyPassword(current, hash)
	if err != nil || !ok {
		v := &domain.ValidationError{}
		v.Add("current_password", "err.wrong_password")
		return v
	}

	if !domain.ValidPassword(next) {
		v := &domain.ValidationError{}
		v.Add("new_password", "err.password_min")
		return v
	}
	if current == next {
		v := &domain.ValidationError{}
		v.Add("new_password", "err.password_same")
		return v
	}

	newHash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}

	return s.store.UpdateUserPassword(ctx, userID, newHash, false, s.now())
}

// ResetPassword gera uma nova senha temporária. Só o Root usa, quando alguém
// esquece a senha e não há SMTP configurado.
func (s *Services) ResetPassword(ctx context.Context, actor domain.User, userID int64) (string, error) {
	if !actor.IsRoot {
		return "", domain.ErrForbidden
	}
	return s.issueTemporaryPassword(ctx, userID)
}

// RecoverAccess redefine a senha a partir do e-mail, sem exigir um ator. Só a
// linha de comando usa: quem chega até ela já tem acesso ao arquivo do banco, e
// é a única saída quando o próprio Root esquece a senha.
func (s *Services) RecoverAccess(ctx context.Context, email string) (domain.User, string, error) {
	user, _, err := s.store.GetUserWithHash(ctx, strings.TrimSpace(email))
	if err != nil {
		return domain.User{}, "", err
	}

	temp, err := s.issueTemporaryPassword(ctx, user.ID)
	if err != nil {
		return domain.User{}, "", err
	}
	// Quem esqueceu a senha costuma ter errado várias vezes antes: sem isto, a
	// senha nova continuaria bloqueada pelo limite de tentativas.
	if err := s.store.ClearLoginAttempts(ctx, user.Email); err != nil {
		return domain.User{}, "", err
	}
	return user, temp, nil
}

// issueTemporaryPassword grava uma senha temporária, de troca obrigatória no
// próximo login, e derruba as sessões abertas da conta.
func (s *Services) issueTemporaryPassword(ctx context.Context, userID int64) (string, error) {
	temp, err := auth.GenerateTemporaryPassword()
	if err != nil {
		return "", err
	}
	hash, err := auth.HashPassword(temp)
	if err != nil {
		return "", err
	}

	if err := s.store.UpdateUserPassword(ctx, userID, hash, true, s.now()); err != nil {
		return "", err
	}
	if err := s.store.DeleteUserSessions(ctx, userID); err != nil {
		return "", err
	}

	return temp, nil
}
