package service_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// inbox guarda os e-mails em vez de enviar.
type inbox struct {
	t    *testing.T
	down bool
	sent []string
}

func (i *inbox) Send(to, subject, body string) error {
	if i.down {
		return errors.New("servidor fora do ar")
	}
	i.sent = append(i.sent, to+"\n"+subject+"\n"+body)
	return nil
}

var sixDigits = regexp.MustCompile(`(?m)^\d{6}$`)

// code tira o código do último e-mail, conferindo para quem ele foi.
func (i *inbox) code(to string) string {
	i.t.Helper()
	if len(i.sent) == 0 {
		i.t.Fatal("nenhum e-mail enviado")
	}
	last := i.sent[len(i.sent)-1]
	code := sixDigits.FindString(last)
	if !strings.HasPrefix(last, to+"\n"+code+" ") || code == "" {
		i.t.Fatalf("e-mail inesperado para %s: %q", to, last)
	}
	return code
}

// wrongCode devolve um código parecido com o certo, mas errado.
func wrongCode(code string) string {
	if code[0] == '1' {
		return "2" + code[1:]
	}
	return "1" + code[1:]
}

type codeSetup struct {
	svc  *service.Services
	root domain.User
	mail *inbox
	now  time.Time
}

// withCodes prepara uma instalação que envia e-mails, com a segunda etapa do Root
// já ligada, e um relógio que o teste adianta.
func withCodes(t *testing.T) *codeSetup {
	t.Helper()
	svc, root := setupWithRoot(t)
	bundle, err := i18n.Load()
	must(t, err)

	s := &codeSetup{svc: svc, mail: &inbox{t: t}, now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	svc.WithMessages(bundle, "").WithMailer(s.mail).WithClock(func() time.Time { return s.now })
	s.root = s.enable(t, root)
	return s
}

// enable liga a segunda etapa de uma conta e a devolve atualizada.
func (s *codeSetup) enable(t *testing.T, user domain.User) domain.User {
	t.Helper()
	ctx := context.Background()
	token, err := s.svc.SendTwoFactorCode(ctx, user)
	must(t, err)
	must(t, s.svc.EnableTwoFactor(ctx, user, token, s.mail.code(user.Email), ""))
	user, err = s.svc.Store().GetUser(ctx, user.ID)
	must(t, err)
	if !user.TwoFactor {
		t.Fatal("a segunda etapa deveria estar ligada")
	}
	return user
}

// password acerta a senha do Root e devolve o pedido de código.
func (s *codeSetup) password(t *testing.T) string {
	t.Helper()
	user, err := s.svc.Authenticate(context.Background(), s.root.Email, validSetup().RootPassword, "")
	if !errors.Is(err, service.ErrNeedsCode) {
		t.Fatalf("a senha sozinha não deveria bastar, obtido %v", err)
	}
	token, err := s.svc.SendLoginCode(context.Background(), user)
	must(t, err)
	return token
}

func TestTwoFactorLogin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)

	token := s.password(t)
	code := s.mail.code(s.root.Email)
	if user, err := s.svc.PendingLogin(ctx, token); err != nil || user.ID != s.root.ID {
		t.Errorf("a tela precisa saber para quem foi o código: %+v, %v", user, err)
	}
	if user, err := s.svc.ConfirmLogin(ctx, token, wrongCode(code), ""); !errors.Is(err, service.ErrWrongCode) || user.ID != 0 {
		t.Errorf("código errado não pode entrar: %+v, %v", user, err)
	}
	// Quem copia do e-mail pode trazer espaços.
	if user, err := s.svc.ConfirmLogin(ctx, token, " "+code[:3]+" "+code[3:]+"\n", ""); err != nil || user.ID != s.root.ID {
		t.Fatalf("o código certo deveria entrar: %+v, %v", user, err)
	}
	if _, err := s.svc.ConfirmLogin(ctx, token, code, ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("o código só vale uma vez, obtido %v", err)
	}
	if _, err := s.svc.ConfirmLogin(ctx, "", code, ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("sem pedido, não há o que confirmar, obtido %v", err)
	}
}

func TestLoginCodeExpiresAndResends(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)

	first := s.password(t)
	old := s.mail.code(s.root.Email)
	if _, err := s.svc.ResendCode(ctx, first); !errors.Is(err, service.ErrCodeTooSoon) {
		t.Errorf("reenvio imediato deveria esperar, obtido %v", err)
	}
	s.now = s.now.Add(31 * time.Second)
	second, err := s.svc.ResendCode(ctx, first)
	must(t, err)
	code := s.mail.code(s.root.Email)
	if old != code {
		if _, err := s.svc.ConfirmLogin(ctx, second, old, ""); !errors.Is(err, service.ErrWrongCode) {
			t.Errorf("depois do reenvio, só o código novo vale, obtido %v", err)
		}
	}

	s.now = s.now.Add(10 * time.Minute)
	if _, err := s.svc.ConfirmLogin(ctx, second, code, ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("código vencido deveria falhar, obtido %v", err)
	}
	if _, err := s.svc.ResendCode(ctx, second); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("pedido vencido não reenvia, obtido %v", err)
	}
}

func TestLoginCodeSendingLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)

	// O que não saiu não conta no limite.
	s.mail.down = true
	for range 6 {
		if _, err := s.svc.SendLoginCode(ctx, s.root); !errors.Is(err, service.ErrCodeNotSent) {
			t.Fatalf("a falha no envio precisa aparecer, obtido %v", err)
		}
	}
	s.mail.down = false

	for range 5 {
		s.password(t)
	}
	if _, err := s.svc.SendLoginCode(ctx, s.root); !errors.Is(err, service.ErrTooManyCodes) {
		t.Errorf("o sexto código em 15 minutos deveria ser recusado, obtido %v", err)
	}
	s.now = s.now.Add(16 * time.Minute)
	s.password(t)
}

// A senha certa não zera os erros: quem a descobriu teria tentativas sem fim
// para adivinhar o código.
func TestPasswordAndCodeShareAttempts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)

	for range 2 {
		if _, err := s.svc.Authenticate(ctx, s.root.Email, "errada", ""); !errors.Is(err, service.ErrInvalidCredentials) {
			t.Fatalf("esperado senha inválida, obtido %v", err)
		}
	}
	token := s.password(t)
	code := s.mail.code(s.root.Email)
	for range 3 {
		if _, err := s.svc.ConfirmLogin(ctx, token, wrongCode(code), ""); !errors.Is(err, service.ErrWrongCode) {
			t.Fatalf("esperado código errado, obtido %v", err)
		}
	}
	if _, err := s.svc.ConfirmLogin(ctx, token, code, ""); !errors.Is(err, service.ErrAccountLocked) {
		t.Errorf("depois de cinco erros, nem o código certo entra, obtido %v", err)
	}
	if _, err := s.svc.Authenticate(ctx, s.root.Email, validSetup().RootPassword, ""); !errors.Is(err, service.ErrAccountLocked) {
		t.Errorf("nem a senha certa, obtido %v", err)
	}

	s.now = s.now.Add(16 * time.Minute)
	token = s.password(t)
	if _, err := s.svc.ConfirmLogin(ctx, token, s.mail.code(s.root.Email), ""); err != nil {
		t.Errorf("passados 15 minutos, volta a entrar: %v", err)
	}
}

// Várias requisições ao mesmo tempo não podem passar juntas pelo limite.
func TestAttemptLimitHoldsInParallel(t *testing.T) {
	t.Parallel()
	svc, root := setupWithRoot(t)

	const requests = 30
	results := make(chan error, requests)
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() {
			_, err := svc.Authenticate(context.Background(), root.Email, "errada", "")
			results <- err
		})
	}
	wg.Wait()
	close(results)

	checked := 0
	for err := range results {
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			checked++
		case !errors.Is(err, service.ErrAccountLocked):
			t.Errorf("erro inesperado: %v", err)
		}
	}
	if checked != 5 {
		t.Errorf("só 5 senhas deveriam ter sido conferidas, foram %d", checked)
	}
}

func TestCodeOnlyServesItsPurpose(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)
	maria := newMember(t, s.svc, s.root, "Maria", "maria@batata.test")

	enabling, err := s.svc.SendTwoFactorCode(ctx, maria)
	must(t, err)
	code := s.mail.code(maria.Email)
	if _, err := s.svc.PendingLogin(ctx, enabling); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("um pedido para ligar não abre a tela de entrada, obtido %v", err)
	}
	if _, err := s.svc.ConfirmLogin(ctx, enabling, code, ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("o código para ligar não serve para entrar, obtido %v", err)
	}
	if err := s.svc.EnableTwoFactor(ctx, s.root, enabling, code, ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("o código de outra pessoa não serve, obtido %v", err)
	}
	if user, _ := s.svc.Store().GetUser(ctx, maria.ID); user.TwoFactor {
		t.Error("a conta de Maria não deveria ter mudado")
	}

	login, err := s.svc.SendLoginCode(ctx, maria)
	must(t, err)
	if err := s.svc.EnableTwoFactor(ctx, maria, login, s.mail.code(maria.Email), ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("o código para entrar não liga a segunda etapa, obtido %v", err)
	}
}

func TestRequireTwoFactor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)
	maria, temp, err := s.svc.CreateUser(ctx, s.root, service.CreateUserInput{Name: "Maria", Email: "maria@batata.test", Locale: "en"})
	must(t, err)

	if _, err := s.svc.Authenticate(ctx, maria.Email, temp, ""); err != nil {
		t.Errorf("enquanto é opcional, a senha basta: %v", err)
	}
	if err := s.svc.RequireTwoFactor(ctx, s.enable(t, maria), true); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("só o Root exige, obtido %v", err)
	}
	must(t, s.svc.DisableTwoFactor(ctx, maria, temp))

	withoutOwn := s.root
	withoutOwn.TwoFactor = false
	if err := s.svc.RequireTwoFactor(ctx, withoutOwn, true); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("quem exige precisa usar a própria, obtido %v", err)
	}
	must(t, s.svc.RequireTwoFactor(ctx, s.root, true))

	user, err := s.svc.Authenticate(ctx, maria.Email, temp, "")
	if !errors.Is(err, service.ErrNeedsCode) {
		t.Fatalf("exigida de todos, a senha não basta, obtido %v", err)
	}
	token, err := s.svc.SendLoginCode(ctx, user)
	must(t, err)
	code := s.mail.code(maria.Email)
	if !strings.Contains(s.mail.sent[len(s.mail.sent)-1], "is your Batata TCMS code") {
		t.Error("o e-mail deveria ir no idioma de quem recebe")
	}
	if _, err := s.svc.ConfirmLogin(ctx, token, code, ""); err != nil {
		t.Errorf("o código deveria entrar: %v", err)
	}

	// Sem envio de e-mails, ninguém fica trancado do lado de fora.
	s.svc.WithMailer(nil)
	if _, err := s.svc.Authenticate(ctx, s.root.Email, validSetup().RootPassword, ""); err != nil {
		t.Errorf("sem SMTP, só a senha é pedida: %v", err)
	}
	if err := s.svc.RequireTwoFactor(ctx, s.root, true); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("sem SMTP, não dá para exigir, obtido %v", err)
	}
	must(t, s.svc.RequireTwoFactor(ctx, s.root, false))
	s.svc.WithMailer(s.mail)
	if _, err := s.svc.Authenticate(ctx, maria.Email, temp, ""); err != nil {
		t.Errorf("opcional de novo, a senha basta: %v", err)
	}
}

func TestDisableTwoFactorAsksForPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)

	wantField(t, s.svc.DisableTwoFactor(ctx, s.root, "errada"), "current_password", "err.wrong_password")
	must(t, s.svc.DisableTwoFactor(ctx, s.root, validSetup().RootPassword))
	if _, err := s.svc.Authenticate(ctx, s.root.Email, validSetup().RootPassword, ""); err != nil {
		t.Errorf("desligada, a senha basta: %v", err)
	}
}

// Trocar a senha ou desativar a conta encerra também quem parou no código.
func TestPendingLoginEndsWithTheSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)
	maria := s.enable(t, newMember(t, s.svc, s.root, "Maria", "maria@batata.test"))

	token, err := s.svc.SendLoginCode(ctx, maria)
	must(t, err)
	code := s.mail.code(maria.Email)
	if _, err := s.svc.ResetPassword(ctx, s.root, maria.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.ConfirmLogin(ctx, token, code, ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("a senha mudou: a entrada pela antiga não vale mais, obtido %v", err)
	}

	token, err = s.svc.SendLoginCode(ctx, maria)
	must(t, err)
	must(t, s.svc.SetUserActive(ctx, s.root, maria.ID, false))
	if _, err := s.svc.ConfirmLogin(ctx, token, s.mail.code(maria.Email), ""); !errors.Is(err, service.ErrCodeExpired) {
		t.Errorf("conta desativada não entra, obtido %v", err)
	}
}

// O e-mail recebe o link da senha e o código: trocá-lo é trocar a chave da conta.
func TestChangingOwnEmailAsksForPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := withCodes(t)
	input := service.UserInput{Name: "Valter", Email: "novo@batata.test", Locale: "pt-BR", Theme: "dark"}

	_, err := s.svc.UpdateUser(ctx, s.root, s.root.ID, input)
	wantField(t, err, "current_password", "err.wrong_password")

	same := input
	same.Email = strings.ToUpper(s.root.Email)
	if user, err := s.svc.UpdateUser(ctx, s.root, s.root.ID, same); err != nil || !user.TwoFactor {
		t.Errorf("mudar só o resto não pede senha: %+v, %v", user, err)
	}

	input.Password = validSetup().RootPassword
	user, err := s.svc.UpdateUser(ctx, s.root, s.root.ID, input)
	must(t, err)
	if stored, _ := s.svc.Store().GetUser(ctx, user.ID); user.TwoFactor || stored.TwoFactor || stored.Email != "novo@batata.test" {
		t.Errorf("o endereço novo precisa ser confirmado antes: %+v", stored)
	}

	// Quem cuida das contas corrige o e-mail dos outros sem a senha deles, e a
	// proteção continua.
	maria := s.enable(t, newMember(t, s.svc, s.root, "Maria", "maria@batata.test"))
	user, err = s.svc.UpdateUser(ctx, s.root, maria.ID, service.UserInput{Name: "Maria", Email: "maria.nova@batata.test"})
	if err != nil || !user.TwoFactor || user.Email != "maria.nova@batata.test" {
		t.Errorf("o Root deveria corrigir o e-mail: %+v, %v", user, err)
	}
}
