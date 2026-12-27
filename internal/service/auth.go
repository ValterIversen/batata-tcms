package service

import (
	"context"
	"errors"
	"strings"
	"sync"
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

// Limite de força bruta: 5 falhas em 15 minutos bloqueiam novas tentativas. Vale
// para a senha e o código juntos.
const (
	maxLoginAttempts = 5
	loginWindow      = 15 * time.Minute
)

// decoyHash é conferido quando o e-mail não tem conta: sem isso, a resposta mais
// rápida revelaria quais contas existem.
var decoyHash = sync.OnceValue(func() string {
	hash, _ := auth.HashPassword("conta que não existe")
	return hash
})

// Authenticate confere a senha, com o limite de tentativas. Quando a conta usa a
// confirmação em duas etapas, devolve o usuário com ErrNeedsCode: ele só entra
// depois de ConfirmLogin.
func (s *Services) Authenticate(ctx context.Context, email, password, ip string) (domain.User, error) {
	email = strings.TrimSpace(email)

	// A tentativa conta também quando a conta não existe, para o limite valer na
	// varredura de e-mails.
	attempt, err := s.takeAttempt(ctx, email, ip)
	if err != nil {
		return domain.User{}, err
	}

	user, hash, err := s.store.GetUserWithHash(ctx, email)
	missing := errIsNotFound(err)
	if missing {
		hash, err = decoyHash(), nil
	}
	if err != nil {
		return domain.User{}, err
	}
	if ok, err := auth.VerifyPassword(password, hash); err != nil || !ok || missing {
		return domain.User{}, ErrInvalidCredentials
	}

	// Senha certa não gasta tentativa.
	if err := s.store.DeleteLoginAttempt(ctx, attempt); err != nil {
		return domain.User{}, err
	}
	if !user.Active {
		return domain.User{}, ErrAccountInactive
	}

	needsCode, err := s.needsCode(ctx, user)
	if err != nil {
		return domain.User{}, err
	}
	if needsCode {
		// Os erros anteriores continuam contando até o código: zerar aqui daria a
		// quem tem a senha tentativas sem fim.
		return user, ErrNeedsCode
	}
	return user, s.store.ClearLoginAttempts(ctx, email)
}

// takeAttempt conta mais uma tentativa de entrar, ou recusa quem já passou do
// limite.
func (s *Services) takeAttempt(ctx context.Context, email, ip string) (int64, error) {
	now := s.now()
	id, ok, err := s.store.TakeLoginAttempt(ctx, email, ip, now, now.Add(-loginWindow), maxLoginAttempts)
	if err == nil && !ok {
		err = ErrAccountLocked
	}
	return id, err
}

// checkOwnPassword confere a senha atual de quem já entrou, antes de uma mudança
// que abriria a conta para outra pessoa.
func (s *Services) checkOwnPassword(ctx context.Context, userID int64, password string) error {
	hash, err := s.store.GetUserHashByID(ctx, userID)
	if err != nil {
		return err
	}
	if ok, err := auth.VerifyPassword(password, hash); err != nil || !ok {
		v := &domain.ValidationError{}
		v.Add("current_password", "err.wrong_password")
		return v
	}
	return nil
}

// ChangePassword troca a senha do próprio usuário, exigindo a senha atual, e encerra
// as sessões da conta: quem troca por desconfiar de alguém espera que ela saia.
func (s *Services) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	if err := s.checkOwnPassword(ctx, userID, current); err != nil {
		return err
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

	if err := s.store.UpdateUserPassword(ctx, userID, newHash, false, s.now()); err != nil {
		return err
	}
	return s.store.DeleteUserSessions(ctx, userID)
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
