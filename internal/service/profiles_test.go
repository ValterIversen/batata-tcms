package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// profileID acha um perfil pelo nome. "Leitor" não vem na instalação: é o de quem
// só acompanha o projeto, escreve na documentação e vê os relatórios.
func profileID(t *testing.T, svc *service.Services, name string) int64 {
	t.Helper()
	ctx := context.Background()
	profiles, err := svc.ListProfiles(ctx)
	must(t, err)
	for _, profile := range profiles {
		if profile.Name == name {
			return profile.ID
		}
	}
	if name != "Leitor" {
		t.Fatalf("o perfil %q não existe", name)
	}
	profile, err := svc.Store().CreateProfile(ctx, name, []domain.Permission{domain.WriteDocs, domain.ViewReports}, time.Now())
	must(t, err)
	return profile.ID
}

// O que cada perfil inicial pode fazer, passando pelos serviços de verdade.
func TestInitialProfiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)

	rootPlan, err := svc.CreateTestPlan(ctx, root, project.ID, "Plano do Root", "")
	must(t, err)
	rootBug, err := svc.CreateBug(ctx, root, project.ID, bugInput("Bug do Root"))
	must(t, err)

	// Na ordem em que rodam: editar o próprio depende de ter criado.
	everything := []string{
		"casos", "criar plano", "editar o próprio plano", "editar plano alheio", "runs", "registrar bug",
		"editar o próprio bug", "editar bug alheio", "fechar bug", "documentação", "relatórios", "projeto", "criar projeto",
	}
	allowed := map[string][]string{
		"Dev":    {"casos", "criar plano", "editar o próprio plano", "runs", "registrar bug", "editar o próprio bug", "documentação"},
		"PO":     {"casos", "criar plano", "editar o próprio plano", "editar plano alheio", "registrar bug", "editar o próprio bug", "documentação"},
		"QA":     {"casos", "criar plano", "editar o próprio plano", "editar plano alheio", "runs", "registrar bug", "editar o próprio bug", "editar bug alheio", "fechar bug", "documentação"},
		"Gestor": everything,
	}

	for name, can := range allowed {
		person := newMember(t, svc, root, name, name+"@batata.test")
		must(t, svc.SetProjectMember(ctx, root, project.ID, person.ID, profileID(t, svc, name)))

		var plan domain.TestPlan
		var bug domain.Bug
		actions := map[string]func() error{
			"casos": func() error {
				_, _, err := svc.CreateCase(ctx, person, project.ID, suite.ID, caseInput("Caso de "+name))
				return err
			},
			"criar plano": func() (err error) {
				plan, err = svc.CreateTestPlan(ctx, person, project.ID, "Plano de "+name, "")
				return err
			},
			"editar o próprio plano": func() error {
				_, err := svc.UpdateTestPlan(ctx, person, plan.ID, "Plano novo de "+name, "", true)
				return err
			},
			"editar plano alheio": func() error {
				_, err := svc.UpdateTestPlan(ctx, person, rootPlan.ID, "Plano do Root", "Visto por "+name, true)
				return err
			},
			"runs": func() error {
				_, err := svc.CreateRun(ctx, person, project.ID, service.RunInput{Name: "Run de " + name})
				return err
			},
			"registrar bug": func() (err error) {
				bug, err = svc.CreateBug(ctx, person, project.ID, bugInput("Bug de "+name))
				return err
			},
			"editar o próprio bug": func() error {
				_, err := svc.UpdateBug(ctx, person, bug.ID, bugInput("Bug novo de "+name))
				return err
			},
			"editar bug alheio": func() error {
				_, err := svc.UpdateBug(ctx, person, rootBug.ID, bugInput("Visto por "+name))
				return err
			},
			"fechar bug": func() error {
				_, err := svc.ChangeBugStatus(ctx, person, bug.ID, domain.BugClosed, "", "")
				return err
			},
			"documentação": func() error {
				_, err := svc.CreateDoc(ctx, person, project.ID, service.DocInput{Title: "Página de " + name, Body: "Texto"})
				return err
			},
			"relatórios": func() error {
				_, err := svc.ProjectReport(ctx, person, project.ID, domain.ReportFilter{})
				return err
			},
			"projeto": func() error {
				_, err := svc.UpdateProject(ctx, person, project.ID, project.Key, project.Name, "Por "+name)
				return err
			},
			"criar projeto": func() error {
				_, err := svc.CreateProject(ctx, person, "NOVO", "Projeto de "+name, "")
				return err
			},
		}
		for _, action := range everything {
			err := actions[action]()
			switch {
			case slices.Contains(can, action) && err != nil:
				t.Errorf("%s deveria poder %q: %v", name, action, err)
			case !slices.Contains(can, action) && !errors.Is(err, domain.ErrForbidden):
				t.Errorf("%s não deveria poder %q, veio %v", name, action, err)
			}
		}

		// Ver não depende de permissão.
		if _, _, err := svc.GetBug(ctx, person, rootBug.ID); err != nil {
			t.Errorf("%s deveria ver os bugs: %v", name, err)
		}
	}
}

func TestSaveAndDeleteProfiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	manager := newMember(t, svc, root, "Edu", "edu@batata.test")
	must(t, svc.SetProjectMember(ctx, root, project.ID, manager.ID, profileID(t, svc, "Gestor")))

	// Os perfis valem em todos os projetos: só o Root mexe neles.
	if _, err := svc.SaveProfile(ctx, manager, 0, "Meu", nil); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("quem gerencia um projeto não cria perfil, veio %v", err)
	}
	_, err := svc.SaveProfile(ctx, root, 0, "  ", nil)
	wantField(t, err, "name", "err.required")
	_, err = svc.SaveProfile(ctx, root, 0, "qa", nil)
	wantField(t, err, "name", "err.profile_name_taken")

	support, err := svc.SaveProfile(ctx, root, 0, " Suporte ", []string{"bugs.create", "inventada"})
	must(t, err)
	if support.Name != "Suporte" || !slices.Equal(support.Permissions, []domain.Permission{domain.CreateBugs}) {
		t.Errorf("perfil criado: %+v", support)
	}

	ana := newMember(t, svc, root, "Ana", "ana@batata.test")
	must(t, svc.SetProjectMember(ctx, manager, project.ID, ana.ID, support.ID))
	if _, _, err := svc.CreateCase(ctx, ana, project.ID, suite.ID, caseInput("Caso da Ana")); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Suporte ainda não gerencia casos, veio %v", err)
	}

	// Mudar o perfil vale na hora para quem já o tem, e o nome pode continuar igual.
	_, err = svc.SaveProfile(ctx, root, support.ID, "Suporte", []string{"bugs.create", "cases.manage"})
	must(t, err)
	if _, _, err := svc.CreateCase(ctx, ana, project.ID, suite.ID, caseInput("Caso da Ana")); err != nil {
		t.Errorf("Suporte passou a gerenciar casos: %v", err)
	}
	if _, err := svc.SaveProfile(ctx, root, 999, "Fantasma", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("perfil que não existe, veio %v", err)
	}

	// Em uso, não sai; depois que ninguém mais tem, sai.
	wantField(t, svc.DeleteProfile(ctx, root, support.ID), "profile", "err.profile_in_use")
	must(t, svc.RemoveProjectMember(ctx, manager, project.ID, ana.ID))
	if err := svc.DeleteProfile(ctx, manager, support.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("só o Root apaga perfil, veio %v", err)
	}
	must(t, svc.DeleteProfile(ctx, root, support.ID))
}

// Quem gerencia um projeto pode criar outros e entra neles com o mesmo perfil, sem
// depender do Root. Excluir de vez continua só do Root.
func TestManagerCreatesProjects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	edu := newMember(t, svc, root, "Edu", "edu@batata.test")
	must(t, svc.SetProjectMember(ctx, root, project.ID, edu.ID, profileID(t, svc, "Gestor")))

	created, err := svc.CreateProject(ctx, edu, "WEB", "Portal", "")
	must(t, err)
	access, err := svc.AccessFor(ctx, edu, created.ID)
	must(t, err)
	if access.Profile.Name != "Gestor" {
		t.Errorf("entrou no projeto novo como %q", access.Profile.Name)
	}

	must(t, svc.SetProjectArchived(ctx, edu, created.ID, true))
	if err := svc.DeleteProject(ctx, edu, created.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("só o Root exclui um projeto de vez, veio %v", err)
	}
	must(t, svc.DeleteProject(ctx, root, created.ID))
}

// Quem só registra bugs não escolhe a situação: o bug nasce aberto, e a correção é
// conferida por quem gerencia.
func TestReporterDoesNotChooseTheStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	duda := newMember(t, svc, root, "Duda", "duda@batata.test")
	must(t, svc.SetProjectMember(ctx, root, project.ID, duda.ID, profileID(t, svc, "PO")))

	closed := bugInput("Já fechado")
	closed.Status = domain.BugClosed
	if _, err := svc.CreateBug(ctx, duda, project.ID, closed); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("abrir um bug já fechado, veio %v", err)
	}

	bug, err := svc.CreateBug(ctx, duda, project.ID, bugInput("Frete errado"))
	must(t, err)
	edited := service.InputFromBug(bug)
	edited.Title, edited.Status = "Frete errado no carrinho", domain.BugResolved
	if _, err := svc.UpdateBug(ctx, duda, bug.ID, edited); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("mudar a situação junto com o texto, veio %v", err)
	}
	edited.Status = bug.Status
	bug, err = svc.UpdateBug(ctx, duda, bug.ID, edited)
	must(t, err)
	if bug.Title != "Frete errado no carrinho" {
		t.Errorf("título depois de editar: %q", bug.Title)
	}

	// Com o bug na mão, a pessoa avisa que começou e que corrigiu. O reteste, não.
	assigned := service.InputFromBug(bug)
	assigned.AssigneeID = duda.ID
	_, err = svc.UpdateBug(ctx, root, bug.ID, assigned)
	must(t, err)
	_, err = svc.ChangeBugStatus(ctx, duda, bug.ID, domain.BugInProgress, "", "")
	must(t, err)
	_, err = svc.ChangeBugStatus(ctx, duda, bug.ID, domain.BugResolved, "3.2.1", "Corrigido")
	must(t, err)
	if _, err := svc.ChangeBugStatus(ctx, duda, bug.ID, domain.BugClosed, "", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("fechar é de quem gerencia bugs, veio %v", err)
	}
}
