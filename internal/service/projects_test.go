package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// newMember cria um usuário comum já cadastrado.
func newMember(t *testing.T, svc *service.Services, root domain.User, name, email string) domain.User {
	t.Helper()

	user, _, err := svc.CreateUser(context.Background(), root, service.CreateUserInput{
		Name: name, Email: email, Locale: "pt-BR",
	})
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", email, err)
	}
	return user
}

func TestCreateProject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	member := newMember(t, svc, root, "Maria", "maria@batata.test")

	project, err := svc.CreateProject(ctx, root, "app", "App Mobile", "Aplicativo iOS e Android")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if project.Key != "APP" {
		t.Fatalf("a chave deveria ser normalizada para maiúsculas, obtido %q", project.Key)
	}

	if _, err := svc.CreateProject(ctx, member, "WEB", "Portal", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden para quem não gerencia projeto, obtido %v", err)
	}
}

func TestCreateProjectValidatesKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	for _, key := range []string{"a", "1APP", "APP-MOBILE", "CHAVEMUITOLONGA"} {
		_, err := svc.CreateProject(ctx, root, key, "Projeto", "")
		var verr *domain.ValidationError
		if !errors.As(err, &verr) || verr.Fields["key"] != "err.project_key" {
			t.Errorf("chave %q deveria ser recusada, obtido %v", key, err)
		}
	}

	if _, err := svc.CreateProject(ctx, root, "APP", "App", ""); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// A chave é única ignorando a caixa.
	_, err := svc.CreateProject(ctx, root, "app", "Outro", "")
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["key"] != "err.project_key_taken" {
		t.Fatalf("esperado chave duplicada, obtido %v", err)
	}
}

func TestAccessIsPerProject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")

	app, err := svc.CreateProject(ctx, root, "APP", "App Mobile", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	portal, err := svc.CreateProject(ctx, root, "WEB", "Portal Web", "")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// Gestor no App, Leitor no Portal: os perfis não se misturam.
	if err := svc.SetProjectMember(ctx, root, app.ID, maria.ID, profileID(t, svc, "Gestor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	if err := svc.SetProjectMember(ctx, root, portal.ID, maria.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	appAccess, err := svc.AccessFor(ctx, maria, app.ID)
	if err != nil {
		t.Fatalf("AccessFor: %v", err)
	}
	if !appAccess.Can(domain.ManageProject) {
		t.Error("Maria deveria gerenciar o App")
	}

	portalAccess, err := svc.AccessFor(ctx, maria, portal.ID)
	if err != nil {
		t.Fatalf("AccessFor: %v", err)
	}
	if !portalAccess.CanView() {
		t.Error("Maria deveria ver o Portal")
	}
	if portalAccess.Can(domain.ManageCases) {
		t.Error("Leitor não pode editar casos")
	}
}

func TestNonMemberHasNoAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	joao := newMember(t, svc, root, "João", "joao@batata.test")

	app, _ := svc.CreateProject(ctx, root, "APP", "App Mobile", "")

	access, err := svc.AccessFor(ctx, joao, app.ID)
	if err != nil {
		t.Fatalf("AccessFor: %v", err)
	}
	if access.CanView() {
		t.Fatal("quem não é membro não deve enxergar o projeto")
	}

	if _, _, err := svc.GetProject(ctx, joao, app.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}

	projects, err := svc.ListProjects(ctx, joao, false)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 0 {
		t.Fatalf("a lista deveria vir vazia, obtidos %d projetos", len(projects))
	}
}

func TestRootSeesEveryProject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	if _, err := svc.CreateProject(ctx, root, "APP", "App Mobile", ""); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := svc.CreateProject(ctx, root, "WEB", "Portal Web", ""); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	projects, err := svc.ListProjects(ctx, root, false)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("o Root deveria ver os 2 projetos, obtidos %d", len(projects))
	}
}

func TestManagerOnlyManagesOwnProjects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")
	joao := newMember(t, svc, root, "João", "joao@batata.test")

	app, _ := svc.CreateProject(ctx, root, "APP", "App Mobile", "")
	portal, _ := svc.CreateProject(ctx, root, "WEB", "Portal Web", "")

	if err := svc.SetProjectMember(ctx, root, app.ID, maria.ID, profileID(t, svc, "Gestor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	// Quem gerencia o App não mexe nas pessoas do Portal.
	if err := svc.SetProjectMember(ctx, maria, portal.ID, joao.ID, profileID(t, svc, "QA")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}

	// Mas mexe nas do próprio projeto.
	if err := svc.SetProjectMember(ctx, maria, app.ID, joao.ID, profileID(t, svc, "QA")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
}

func TestManagerCanCreateUserInOwnProject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")

	app, _ := svc.CreateProject(ctx, root, "APP", "App Mobile", "")
	if err := svc.SetProjectMember(ctx, root, app.ID, maria.ID, profileID(t, svc, "Gestor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	novo, temp, err := svc.CreateUser(ctx, maria, service.CreateUserInput{
		Name: "Pedro", Email: "pedro@batata.test", Locale: "pt-BR",
		ProjectID: app.ID, ProfileID: profileID(t, svc, "QA"),
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if temp == "" {
		t.Fatal("deveria devolver a senha temporária")
	}

	// O usuário já nasce dentro do projeto, com o perfil informado.
	access, err := svc.AccessFor(ctx, novo, app.ID)
	if err != nil {
		t.Fatalf("AccessFor: %v", err)
	}
	if access.Profile.Name != "QA" {
		t.Fatalf("Pedro deveria entrar como QA, entrou como %q", access.Profile.Name)
	}
}

func TestListAssignableUsersRequiresManager(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")
	joao := newMember(t, svc, root, "João", "joao@batata.test")

	app, _ := svc.CreateProject(ctx, root, "APP", "App Mobile", "")
	if err := svc.SetProjectMember(ctx, root, app.ID, maria.ID, profileID(t, svc, "Gestor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}
	if err := svc.SetProjectMember(ctx, root, app.ID, joao.ID, profileID(t, svc, "Leitor")); err != nil {
		t.Fatalf("SetProjectMember: %v", err)
	}

	// O Admin do projeto precisa da lista para montar o time.
	users, err := svc.ListAssignableUsers(ctx, maria, app.ID)
	if err != nil {
		t.Fatalf("ListAssignableUsers: %v", err)
	}
	if len(users) != 3 {
		t.Fatalf("esperados 3 usuários ativos, obtidos %d", len(users))
	}

	// Um Leitor, não.
	if _, err := svc.ListAssignableUsers(ctx, joao, app.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}

	// Contas desativadas saem da lista.
	if err := svc.SetUserActive(ctx, root, joao.ID, false); err != nil {
		t.Fatalf("SetUserActive: %v", err)
	}
	users, err = svc.ListAssignableUsers(ctx, maria, app.ID)
	if err != nil {
		t.Fatalf("ListAssignableUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("esperados 2 usuários ativos, obtidos %d", len(users))
	}
}

// Cada um cuida do perfil dos outros. Assim ninguém se dá mais permissões nem
// perde o próprio acesso por engano.
func TestNobodyChangesOwnProfile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")
	joao := newMember(t, svc, root, "João", "joao@batata.test")

	app, _ := svc.CreateProject(ctx, root, "APP", "App Mobile", "")
	manager, qa := profileID(t, svc, "Gestor"), profileID(t, svc, "QA")
	must(t, svc.SetProjectMember(ctx, root, app.ID, maria.ID, manager))
	must(t, svc.SetProjectMember(ctx, maria, app.ID, joao.ID, manager))

	wantField(t, svc.SetProjectMember(ctx, maria, app.ID, maria.ID, qa), "profile_id", "err.own_profile")
	wantField(t, svc.RemoveProjectMember(ctx, maria, app.ID, maria.ID), "profile_id", "err.own_profile")

	// Outra pessoa que gerencia pode, e o Root também.
	must(t, svc.SetProjectMember(ctx, joao, app.ID, maria.ID, qa))
	if err := svc.SetProjectMember(ctx, maria, app.ID, joao.ID, qa); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Maria não gerencia mais o projeto, veio %v", err)
	}
	must(t, svc.RemoveProjectMember(ctx, root, app.ID, joao.ID))

	// Um perfil que não existe não é atribuído.
	wantField(t, svc.SetProjectMember(ctx, root, app.ID, joao.ID, 999), "profile_id", "err.required")
}

func TestDeleteProjectRequiresArchiveFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)

	app, _ := svc.CreateProject(ctx, root, "APP", "App Mobile", "")

	err := svc.DeleteProject(ctx, root, app.ID)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["project"] != "err.archive_first" {
		t.Fatalf("esperado err.archive_first, obtido %v", err)
	}

	if err := svc.SetProjectArchived(ctx, root, app.ID, true); err != nil {
		t.Fatalf("SetProjectArchived: %v", err)
	}

	// Arquivado sai da listagem padrão, mas continua visível com o filtro.
	active, _ := svc.ListProjects(ctx, root, false)
	if len(active) != 0 {
		t.Fatalf("projeto arquivado não deveria aparecer, obtidos %d", len(active))
	}
	all, _ := svc.ListProjects(ctx, root, true)
	if len(all) != 1 {
		t.Fatalf("o filtro deveria trazer o arquivado, obtidos %d", len(all))
	}

	if err := svc.DeleteProject(ctx, root, app.ID); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
}

func TestDeactivatedUserLosesAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	maria := newMember(t, svc, root, "Maria", "maria@batata.test")

	if err := svc.SetUserActive(ctx, root, maria.ID, false); err != nil {
		t.Fatalf("SetUserActive: %v", err)
	}

	_, temp, _ := svc.CreateUser(ctx, root, service.CreateUserInput{
		Name: "Pedro", Email: "pedro@batata.test", Locale: "pt-BR",
	})
	_ = temp

	if _, err := svc.Authenticate(ctx, "maria@batata.test", "qualquer", "127.0.0.1"); err == nil {
		t.Fatal("conta desativada não deveria autenticar")
	}

	// O Root não pode desativar a si mesmo e ficar sem acesso.
	if err := svc.SetUserActive(ctx, root, root.ID, false); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperado ErrForbidden, obtido %v", err)
	}
}
