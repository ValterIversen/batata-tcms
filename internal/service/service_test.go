package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// newServices cria uma instalação limpa em um banco temporário.
func newServices(t *testing.T) *service.Services {
	t.Helper()

	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return service.New(store.New(db))
}

func validSetup() service.SetupInput {
	return service.SetupInput{
		OrgName:        "Batata QA",
		ColorPrimary:   "#2563eb",
		ColorSecondary: "#0f172a",
		ColorAccent:    "#16a34a",
		Locale:         "pt-BR",
		RootName:       "Valter",
		RootEmail:      "root@batata.test",
		RootPassword:   "senha-super-secreta",
	}
}

// setupWithRoot devolve serviços já configurados e o usuário Root.
func setupWithRoot(t *testing.T) (*service.Services, domain.User) {
	t.Helper()

	svc := newServices(t)
	root, err := svc.Setup(context.Background(), validSetup())
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	return svc, root
}

func TestSetupCreatesOrganizationAndRoot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newServices(t)

	needs, err := svc.NeedsSetup(ctx)
	if err != nil {
		t.Fatalf("NeedsSetup: %v", err)
	}
	if !needs {
		t.Fatal("instalação nova deveria precisar de configuração")
	}

	root, err := svc.Setup(ctx, validSetup())
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !root.IsRoot {
		t.Fatal("o usuário criado no setup deve ser Root")
	}
	if root.MustChangePassword {
		t.Fatal("o Root escolhe a própria senha, então não deve ser forçado a trocá-la")
	}

	needs, err = svc.NeedsSetup(ctx)
	if err != nil {
		t.Fatalf("NeedsSetup: %v", err)
	}
	if needs {
		t.Fatal("depois do setup a instalação não deveria mais pedir configuração")
	}
}

func TestSetupRunsOnlyOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _ := setupWithRoot(t)

	in := validSetup()
	in.RootEmail = "outro@batata.test"

	if _, err := svc.Setup(ctx, in); !errors.Is(err, service.ErrAlreadySetup) {
		t.Fatalf("esperado ErrAlreadySetup, obtido %v", err)
	}
}

func TestSetupValidatesInput(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := newServices(t)

	in := validSetup()
	in.OrgName = "  "
	in.RootEmail = "não-é-email"
	in.RootPassword = "curta"
	in.ColorPrimary = "azul"

	_, err := svc.Setup(ctx, in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("esperado ValidationError, obtido %v", err)
	}
	for _, field := range []string{"org_name", "root_email", "root_password", "color_primary"} {
		if _, ok := verr.Fields[field]; !ok {
			t.Errorf("campo %q deveria estar marcado como inválido", field)
		}
	}
}

func TestAuthenticateSuccessAndFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	user, err := svc.Authenticate(ctx, "root@batata.test", "senha-super-secreta", "127.0.0.1")
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if user.ID != root.ID {
		t.Fatal("autenticou o usuário errado")
	}

	// O e-mail não diferencia maiúsculas de minúsculas.
	if _, err := svc.Authenticate(ctx, "ROOT@BATATA.TEST", "senha-super-secreta", "127.0.0.1"); err != nil {
		t.Fatalf("e-mail em maiúsculas deveria funcionar: %v", err)
	}

	if _, err := svc.Authenticate(ctx, "root@batata.test", "errada", "127.0.0.1"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("esperado ErrInvalidCredentials, obtido %v", err)
	}

	if _, err := svc.Authenticate(ctx, "ninguem@batata.test", "qualquer", "127.0.0.1"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("usuário inexistente deve devolver o mesmo erro genérico, obtido %v", err)
	}
}

func TestAuthenticateLocksAfterTooManyFailures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _ := setupWithRoot(t)

	for i := 0; i < 5; i++ {
		if _, err := svc.Authenticate(ctx, "root@batata.test", "errada", "127.0.0.1"); !errors.Is(err, service.ErrInvalidCredentials) {
			t.Fatalf("tentativa %d: esperado ErrInvalidCredentials, obtido %v", i+1, err)
		}
	}

	// A senha correta também é barrada enquanto o bloqueio durar.
	if _, err := svc.Authenticate(ctx, "root@batata.test", "senha-super-secreta", "127.0.0.1"); !errors.Is(err, service.ErrAccountLocked) {
		t.Fatalf("esperado ErrAccountLocked, obtido %v", err)
	}
}

func TestAuthenticateClearsAttemptsOnSuccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, _ := setupWithRoot(t)

	for i := 0; i < 4; i++ {
		_, _ = svc.Authenticate(ctx, "root@batata.test", "errada", "127.0.0.1")
	}
	if _, err := svc.Authenticate(ctx, "root@batata.test", "senha-super-secreta", "127.0.0.1"); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	// Depois do acerto, o contador zera e novas falhas não bloqueiam de imediato.
	if _, err := svc.Authenticate(ctx, "root@batata.test", "errada", "127.0.0.1"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("esperado ErrInvalidCredentials, obtido %v", err)
	}
}

func TestCreateUserGeneratesTemporaryPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	user, temp, err := svc.CreateUser(ctx, root, service.CreateUserInput{
		Name:   "Maria QA",
		Email:  "maria@batata.test",
		Locale: "pt-BR",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if !user.MustChangePassword {
		t.Fatal("usuário novo deve ser obrigado a trocar a senha temporária")
	}
	if temp == "" {
		t.Fatal("a senha temporária deveria ser devolvida para o admin repassar")
	}

	if _, err := svc.Authenticate(ctx, "maria@batata.test", temp, "127.0.0.1"); err != nil {
		t.Fatalf("a senha temporária deveria autenticar: %v", err)
	}
}

func TestCreateUserRejectsDuplicateEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	in := service.CreateUserInput{Name: "Maria", Email: "maria@batata.test", Locale: "pt-BR"}
	if _, _, err := svc.CreateUser(ctx, root, in); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Mesmo e-mail com outra caixa também é duplicado.
	in.Email = "MARIA@batata.test"
	_, _, err := svc.CreateUser(ctx, root, in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["email"] != "err.email_taken" {
		t.Fatalf("esperado erro de e-mail duplicado, obtido %v", err)
	}
}

func TestOnlyRootCreatesUsersWithoutProject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	member, _, err := svc.CreateUser(ctx, root, service.CreateUserInput{
		Name: "Maria", Email: "maria@batata.test", Locale: "pt-BR",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	_, _, err = svc.CreateUser(ctx, member, service.CreateUserInput{
		Name: "João", Email: "joao@batata.test", Locale: "pt-BR",
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	if err := svc.ChangePassword(ctx, root.ID, "errada", "nova-senha-longa"); err == nil {
		t.Fatal("a senha atual errada deveria ser recusada")
	}

	if err := svc.ChangePassword(ctx, root.ID, "senha-super-secreta", "curta"); err == nil {
		t.Fatal("a senha nova curta deveria ser recusada")
	}

	if err := svc.ChangePassword(ctx, root.ID, "senha-super-secreta", "nova-senha-longa"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	if _, err := svc.Authenticate(ctx, "root@batata.test", "nova-senha-longa", "127.0.0.1"); err != nil {
		t.Fatalf("a senha nova deveria autenticar: %v", err)
	}
}

// O Root não tem quem redefina a senha dele pelas telas, então a linha de
// comando precisa devolver o acesso mesmo com a conta bloqueada por tentativas.
func TestRecoverAccessUnlocksRoot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	for range 5 {
		_, _ = svc.Authenticate(ctx, root.Email, "senha-errada", "127.0.0.1")
	}
	if _, err := svc.Authenticate(ctx, root.Email, validSetup().RootPassword, "127.0.0.1"); !errors.Is(err, service.ErrAccountLocked) {
		t.Fatalf("a conta deveria estar bloqueada, veio %v", err)
	}

	_, temp, err := svc.RecoverAccess(ctx, "  ROOT@batata.test ")
	if err != nil {
		t.Fatalf("RecoverAccess: %v", err)
	}

	user, err := svc.Authenticate(ctx, root.Email, temp, "127.0.0.1")
	if err != nil {
		t.Fatalf("a senha temporária deveria funcionar: %v", err)
	}
	if !user.MustChangePassword {
		t.Fatal("a senha temporária deve exigir troca no primeiro login")
	}
	if _, err := svc.Authenticate(ctx, root.Email, validSetup().RootPassword, "127.0.0.1"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("a senha antiga deveria deixar de valer, veio %v", err)
	}
}

func TestRecoverAccessUnknownEmail(t *testing.T) {
	t.Parallel()
	svc, _ := setupWithRoot(t)
	if _, _, err := svc.RecoverAccess(context.Background(), "ninguem@batata.test"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("esperava ErrNotFound, veio %v", err)
	}
}
