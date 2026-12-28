package service

import (
	"context"
	"errors"
	"time"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ErrInvalidResetLink cobre o link vencido, já usado ou adulterado.
var ErrInvalidResetLink = errors.New("link de recuperação inválido ou vencido")

const (
	resetLinkTTL = time.Hour
	// Um limite baixo evita que alguém encha a caixa de entrada de outra pessoa.
	maxResetRequests = 3
)

// CanRecoverByEmail diz se a instalação envia links de recuperação. Além do
// SMTP, precisa da URL pública: montar o link pelo cabeçalho da requisição
// deixaria um atacante apontá-lo para outro endereço.
func (s *Services) CanRecoverByEmail() bool {
	return s.mailer != nil && s.bundle != nil && s.baseURL != ""
}

// RequestPasswordReset envia o link de recuperação. Não diz se a conta existe:
// quem chama responde sempre a mesma coisa.
func (s *Services) RequestPasswordReset(ctx context.Context, email string) error {
	if !s.CanRecoverByEmail() {
		return nil
	}

	user, _, err := s.store.GetUserWithHash(ctx, email)
	if errIsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !user.Active {
		return nil
	}

	now := s.now()
	recent, err := s.store.CountRecentPasswordResets(ctx, user.ID, now.Add(-loginWindow))
	if err != nil {
		return err
	}
	if recent >= maxResetRequests {
		return nil
	}

	token, err := auth.RandomToken(32)
	if err != nil {
		return err
	}
	if err := s.store.CreatePasswordReset(ctx, auth.HashToken(token), user.ID, now.Add(resetLinkTTL), now); err != nil {
		return err
	}

	// Em segundo plano: além de não fazer ninguém esperar pelo SMTP, a resposta
	// leva o mesmo tempo quando a conta não existe.
	printer := s.bundle.For(user.Locale)
	body := printer.T("recover.mail_body", user.Name, s.link("/reset-password?token="+token))
	go func() {
		if err := s.mailer.Send(user.Email, printer.T("recover.mail_subject"), body); err != nil {
			s.logWarn("falha ao enviar o e-mail de recuperação", "erro", err)
		}
	}()
	return nil
}

// ResetPasswordWithLink grava a senha nova, encerra as sessões abertas e
// invalida todos os links da conta.
func (s *Services) ResetPasswordWithLink(ctx context.Context, token, next string) error {
	now := s.now()
	user, err := s.store.PasswordResetUser(ctx, auth.HashToken(token), now)
	if errIsNotFound(err) || (err == nil && !user.Active) {
		return ErrInvalidResetLink
	}
	if err != nil {
		return err
	}

	if !domain.ValidPassword(next) {
		v := &domain.ValidationError{}
		v.Add("new_password", "err.password_min")
		return v
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}

	if err := s.store.UpdateUserPassword(ctx, user.ID, hash, false, now); err != nil {
		return err
	}
	if err := s.store.DeleteUserPasswordResets(ctx, user.ID); err != nil {
		return err
	}
	if err := s.store.DeleteUserSessions(ctx, user.ID); err != nil {
		return err
	}
	return s.store.ClearLoginAttempts(ctx, user.Email)
}
