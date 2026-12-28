package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/auth"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

var (
	// ErrNeedsCode acompanha a senha certa de quem ainda precisa do código. É um
	// erro para ninguém abrir a sessão esquecendo a segunda etapa.
	ErrNeedsCode = errors.New("falta o código enviado por e-mail")
	ErrWrongCode = errors.New("código errado")
	// ErrCodeExpired cobre o código vencido, já usado ou que nunca existiu.
	ErrCodeExpired  = errors.New("código vencido")
	ErrCodeTooSoon  = errors.New("o último código acabou de sair")
	ErrTooManyCodes = errors.New("muitos códigos em pouco tempo")
	ErrCodeNotSent  = errors.New("o e-mail com o código não saiu")
)

const (
	codeTTL      = 10 * time.Minute
	codeInterval = 30 * time.Second
	// Um limite baixo, na mesma janela das tentativas, evita que alguém com a
	// senha encha a caixa de entrada de outra pessoa.
	maxCodes = 5
)

// Finalidades do código, como ficam no banco.
const (
	codeToLogin  = "login"
	codeToEnable = "enable"
)

// CanSendCodes diz se a instalação envia códigos. Sem SMTP, a segunda etapa não
// é pedida nem de quem a ligou: uma configuração que saiu do ar não pode trancar
// todo mundo do lado de fora.
func (s *Services) CanSendCodes() bool { return s.mailer != nil && s.bundle != nil }

func (s *Services) needsCode(ctx context.Context, user domain.User) (bool, error) {
	if !s.CanSendCodes() {
		return false, nil
	}
	if user.TwoFactor {
		return true, nil
	}
	org, err := s.store.GetOrganization(ctx)
	return org.RequireTwoFactor, err
}

// SendLoginCode manda o código a quem acertou a senha. O token devolvido
// identifica o pedido e fica só no navegador dessa pessoa.
func (s *Services) SendLoginCode(ctx context.Context, user domain.User) (string, error) {
	return s.sendCode(ctx, user, codeToLogin)
}

// SendTwoFactorCode começa a ligar a segunda etapa na própria conta. O código
// prova que os e-mails chegam antes de passarem a ser exigidos.
func (s *Services) SendTwoFactorCode(ctx context.Context, actor domain.User) (string, error) {
	return s.sendCode(ctx, actor, codeToEnable)
}

// ResendCode manda outro código para um pedido que ainda vale. O token muda, e o
// código anterior deixa de servir.
func (s *Services) ResendCode(ctx context.Context, token string) (string, error) {
	pending, user, err := s.pendingCode(ctx, token)
	if err != nil {
		return "", err
	}
	if s.now().Sub(pending.CreatedAt) < codeInterval {
		return "", ErrCodeTooSoon
	}
	return s.sendCode(ctx, user, pending.Purpose)
}

func (s *Services) sendCode(ctx context.Context, user domain.User, purpose string) (string, error) {
	if !s.CanSendCodes() {
		return "", ErrCodeNotSent
	}

	now := s.now()
	recent, err := s.store.CountRecentLoginCodes(ctx, user.ID, now.Add(-loginWindow))
	if err != nil {
		return "", err
	}
	if recent >= maxCodes {
		return "", ErrTooManyCodes
	}

	token, err := auth.RandomToken(32)
	if err != nil {
		return "", err
	}
	code, err := auth.RandomCode()
	if err != nil {
		return "", err
	}
	if err := s.store.CreateLoginCode(ctx, auth.HashToken(token), store.LoginCode{
		UserID:    user.ID,
		Purpose:   purpose,
		CodeHash:  codeHash(token, code),
		CreatedAt: now,
	}, now.Add(codeTTL)); err != nil {
		return "", err
	}

	// Ao contrário da recuperação de senha, a pessoa espera o envio: aqui não há
	// conta a esconder, e ela precisa saber quando o e-mail não sai.
	printer := s.bundle.For(user.Locale)
	if err := s.mailer.Send(user.Email, printer.T("twofactor.mail_subject", code), printer.T("twofactor.mail_body", user.Name, code)); err != nil {
		s.logWarn("falha ao enviar o código de confirmação", "erro", err)
		// O que não saiu não conta no limite de envios.
		if err := s.store.DeleteLoginCode(ctx, auth.HashToken(token)); err != nil {
			return "", err
		}
		return "", ErrCodeNotSent
	}
	return token, nil
}

// codeHash amarra o código ao pedido: sem o token, que não fica no banco, o
// resumo não serve para descobrir os 6 números.
func codeHash(token, code string) string { return auth.HashToken(token + ":" + code) }

// pendingCode devolve o pedido e a conta que espera por ele.
func (s *Services) pendingCode(ctx context.Context, token string) (store.LoginCode, domain.User, error) {
	pending, err := s.store.GetLoginCode(ctx, auth.HashToken(token), s.now())
	if errIsNotFound(err) {
		return store.LoginCode{}, domain.User{}, ErrCodeExpired
	}
	if err != nil {
		return store.LoginCode{}, domain.User{}, err
	}
	user, err := s.store.GetUser(ctx, pending.UserID)
	if err == nil && !user.Active {
		err = ErrAccountInactive
	}
	return pending, user, err
}

// PendingLogin devolve a conta que acertou a senha e ainda precisa do código.
func (s *Services) PendingLogin(ctx context.Context, token string) (domain.User, error) {
	pending, user, err := s.pendingCode(ctx, token)
	if err == nil && pending.Purpose != codeToLogin {
		err = ErrCodeExpired
	}
	return user, err
}

// ConfirmLogin confere o código e devolve a conta, que já pode entrar.
func (s *Services) ConfirmLogin(ctx context.Context, token, code, ip string) (domain.User, error) {
	return s.confirmCode(ctx, token, codeToLogin, code, ip)
}

// EnableTwoFactor liga a segunda etapa na própria conta.
func (s *Services) EnableTwoFactor(ctx context.Context, actor domain.User, token, code, ip string) error {
	user, err := s.confirmCode(ctx, token, codeToEnable, code, ip)
	if err != nil {
		return err
	}
	if user.ID != actor.ID {
		// O pedido era de quem usou este navegador antes.
		return ErrCodeExpired
	}
	return s.store.SetUserTwoFactor(ctx, actor.ID, true, s.now())
}

// confirmCode confere o código de um pedido. Acertar encerra os pedidos da conta
// e zera as tentativas.
func (s *Services) confirmCode(ctx context.Context, token, purpose, code, ip string) (domain.User, error) {
	pending, user, err := s.pendingCode(ctx, token)
	if err != nil {
		return domain.User{}, err
	}
	if pending.Purpose != purpose {
		return domain.User{}, ErrCodeExpired
	}
	if _, err := s.takeAttempt(ctx, user.Email, ip); err != nil {
		return domain.User{}, err
	}

	// Quem copia do e-mail pode trazer espaços junto.
	code = strings.Join(strings.Fields(code), "")
	if subtle.ConstantTimeCompare([]byte(codeHash(token, code)), []byte(pending.CodeHash)) != 1 {
		return domain.User{}, ErrWrongCode
	}

	if err := s.store.DeleteUserLoginCodes(ctx, user.ID); err != nil {
		return domain.User{}, err
	}
	if err := s.store.ClearLoginAttempts(ctx, user.Email); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

// DisableTwoFactor desliga a segunda etapa da própria conta. Pede a senha, para
// ninguém tirar a proteção em um computador que ficou aberto.
func (s *Services) DisableTwoFactor(ctx context.Context, actor domain.User, password string) error {
	if err := s.checkOwnPassword(ctx, actor.ID, password); err != nil {
		return err
	}
	return s.store.SetUserTwoFactor(ctx, actor.ID, false, s.now())
}

// RequireTwoFactor passa a exigir, ou deixa de exigir, a segunda etapa de todas
// as contas. Quem exige precisa já usar a própria: é a prova de que os e-mails
// chegam.
func (s *Services) RequireTwoFactor(ctx context.Context, actor domain.User, on bool) error {
	if !actor.IsRoot || (on && !(s.CanSendCodes() && actor.TwoFactor)) {
		return domain.ErrForbidden
	}
	return s.store.SetRequireTwoFactor(ctx, on, s.now())
}
