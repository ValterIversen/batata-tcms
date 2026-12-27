package web

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/i18n"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// inbox guarda os e-mails em vez de enviar.
type inbox []string

func (i *inbox) Send(to, _, body string) error {
	*i = append(*i, to+"\n"+body)
	return nil
}

var sixDigits = regexp.MustCompile(`(?m)^\d{6}$`)

func (i *inbox) code(t *testing.T, to string) string {
	t.Helper()
	if len(*i) == 0 || !strings.HasPrefix((*i)[len(*i)-1], to+"\n") {
		t.Fatalf("nenhum código enviado para %s: %q", to, *i)
	}
	return sixDigits.FindString((*i)[len(*i)-1])
}

// newSiteWithMail é o newSite de uma instalação que envia e-mails.
func newSiteWithMail(t *testing.T) (*service.Services, domain.User, *browser, *inbox) {
	t.Helper()
	svc, root, b := newSite(t)
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	mail := &inbox{}
	svc.WithMessages(bundle, "").WithMailer(mail)
	return svc, root, b, mail
}

func TestTwoFactorFromAccountToLogin(t *testing.T) {
	t.Parallel()
	_, root, b, mail := newSiteWithMail(t)
	b.login(root.Email, testPassword)

	// Ligar: um clique, o código e pronto.
	_, body := b.submit("/account", "/account/two-factor", url.Values{})
	contains(t, "pedido de código", body, "Enviamos um código de 6 números para "+root.Email, `autocomplete="one-time-code"`)
	_, body = b.submit("/account/two-factor", "/account/two-factor/enable", url.Values{"code": {"abc"}})
	contains(t, "código errado", body, "Código errado")
	_, body = b.submit("/account/two-factor", "/account/two-factor/enable", url.Values{"code": {mail.code(t, root.Email)}})
	contains(t, "conta", body, "Confirmação em duas etapas ligada", "Desligar")
	b.submit("/account", "/logout", url.Values{})

	// Entrar: a senha certa para no código, sem abrir sessão nenhuma.
	_, body = b.submit("/login", "/login", url.Values{"email": {root.Email}, "password": {testPassword}})
	contains(t, "segunda etapa", body, "Enviamos um código de 6 números para "+root.Email, `action="/login/code"`)
	for _, path := range []string{"/", "/projects", "/account", "/users"} {
		if _, body := b.get(path); !strings.Contains(body, `action="/login"`) {
			t.Errorf("%s abriu sem o código", path)
		}
	}
	_, body = b.submit("/login/code", "/login/code/resend", url.Values{})
	contains(t, "reenvio", body, "Espere 30 segundos")
	_, body = b.submit("/login/code", "/login/code", url.Values{"code": {"abc"}})
	contains(t, "código errado", body, "Código errado", `action="/login/code"`)
	_, body = b.submit("/login/code", "/login/code", url.Values{"code": {mail.code(t, root.Email)}})
	excludes(t, "depois do código", body, `action="/login`)
	contains(t, "depois do código", body, "/logout")

	// Com a sessão aberta, a tela do código leva para o início; sem pedido, para o
	// login.
	_, body = b.get("/login/code")
	contains(t, "código com sessão", body, "/logout")
	b.submit("/account", "/logout", url.Values{})
	_, body = b.get("/login/code")
	contains(t, "código sem pedido", body, `action="/login"`, "O código venceu")

	// Desligar pede a senha.
	_, body = b.submit("/login", "/login", url.Values{"email": {root.Email}, "password": {testPassword}})
	contains(t, "segunda etapa", body, `action="/login/code"`)
	b.submit("/login/code", "/login/code", url.Values{"code": {mail.code(t, root.Email)}})
	_, body = b.submit("/account/two-factor", "/account/two-factor/disable", url.Values{"current_password": {"errada"}})
	contains(t, "senha errada", body, "Senha atual incorreta")
	_, body = b.submit("/account/two-factor", "/account/two-factor/disable", url.Values{"current_password": {testPassword}})
	contains(t, "desligada", body, "Confirmação em duas etapas desligada", "Ligar")
}

func TestTwoFactorRequiredByOrganization(t *testing.T) {
	t.Parallel()
	svc, root, b, mail := newSiteWithMail(t)
	b.login(root.Email, testPassword)

	_, body := b.get("/organization")
	contains(t, "antes de ligar a própria", body, "ligue primeiro na sua conta")
	if status, _ := b.submit("/organization", "/organization/two-factor", url.Values{"require": {"1"}}); status != 403 {
		t.Errorf("exigir sem usar a própria deveria ser recusado, obtido %d", status)
	}
	b.submit("/account", "/account/two-factor", url.Values{})
	b.submit("/account/two-factor", "/account/two-factor/enable", url.Values{"code": {mail.code(t, root.Email)}})
	_, body = b.submit("/organization", "/organization/two-factor", url.Values{"require": {"1"}})
	contains(t, "exigida", body, "agora é exigida de todos", "Deixar de exigir")
	_, body = b.get("/account")
	contains(t, "minha conta", body, "A organização exige de todos")
	excludes(t, "minha conta", body, `action="/account/two-factor"`, `href="/account/two-factor"`)
	b.submit("/account", "/logout", url.Values{})

	// Quem recebeu senha temporária passa pelo código e só então troca a senha.
	maria, temp, err := svc.CreateUser(context.Background(), root, service.CreateUserInput{Name: "Maria", Email: "maria@batata.test"})
	if err != nil {
		t.Fatal(err)
	}
	b.submit("/login", "/login", url.Values{"email": {maria.Email}, "password": {temp}})
	_, body = b.submit("/login/code", "/login/code", url.Values{"code": {mail.code(t, maria.Email)}})
	contains(t, "senha temporária", body, "Sua senha é temporária")
	b.submit("/account/password", "/account/password", url.Values{"current_password": {temp}, "new_password": {testPassword}, "confirm_password": {testPassword}})
	if status, _ := b.submit("/account", "/organization/two-factor", url.Values{"require": {"0"}}); status != 403 {
		t.Errorf("só o Root decide, obtido %d", status)
	}
}

// Sem envio de e-mails, as telas não oferecem o que não vai funcionar.
func TestTwoFactorWithoutMail(t *testing.T) {
	t.Parallel()
	_, root, b := newSite(t)
	b.login(root.Email, testPassword)

	_, body := b.get("/account")
	excludes(t, "minha conta", body, "Confirmação em duas etapas")
	_, body = b.get("/organization")
	contains(t, "organização", body, "BATATA_SMTP_HOST")
	excludes(t, "organização", body, `name="require"`)
	_, body = b.submit("/account", "/account/two-factor", url.Values{})
	contains(t, "envio desligado", body, "Não conseguimos enviar")
}

func TestChangingEmailConfirmsTheNewAddress(t *testing.T) {
	t.Parallel()
	_, root, b, mail := newSiteWithMail(t)
	b.login(root.Email, testPassword)

	form := func(email, password string) url.Values {
		return url.Values{"name": {"Root"}, "email": {email}, "locale": {"pt-BR"}, "theme": {"system"}, "current_password": {password}}
	}
	_, body := b.submit("/account", "/account", form("novo@batata.test", ""))
	contains(t, "sem a senha", body, "Senha atual incorreta", `value="novo@batata.test"`)
	_, body = b.submit("/account", "/account", form(root.Email, ""))
	contains(t, "sem mudar o e-mail", body, "Dados atualizados")
	_, body = b.submit("/account", "/account", form("novo@batata.test", testPassword))
	contains(t, "com a senha", body, "Dados atualizados", `value="novo@batata.test"`)

	b.submit("/account", "/account/two-factor", url.Values{})
	b.submit("/account/two-factor", "/account/two-factor/enable", url.Values{"code": {mail.code(t, "novo@batata.test")}})
	_, body = b.submit("/account", "/account", form("outro@batata.test", testPassword))
	contains(t, "endereço novo", body, "Digite o código enviado ao endereço novo", "outro@batata.test")
	_, body = b.submit("/account/two-factor", "/account/two-factor/enable", url.Values{"code": {mail.code(t, "outro@batata.test")}})
	contains(t, "confirmado", body, "Confirmação em duas etapas ligada")

	// Pela tela de Usuários não há como pular a senha.
	_, body = b.get(userPath(root.ID) + "/edit")
	contains(t, "os próprios dados", body, "Minha conta", `id="current_password"`)
}
