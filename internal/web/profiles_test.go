package web

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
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
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range profiles {
		if profile.Name == name {
			return profile.ID
		}
	}
	if name != "Leitor" {
		t.Fatalf("o perfil %q não existe", name)
	}
	profile, err := svc.Store().CreateProfile(ctx, name, []domain.Permission{domain.WriteDocs, domain.ViewReports}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return profile.ID
}

// O Root cria um perfil, corrige o nome repetido sem perder o que marcou, muda as
// permissões e apaga quando ninguém mais usa.
func TestProfileFormsKeepChoicesAndProtectUsedProfiles(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.login(root.Email, testPassword)

	_, page := b.get("/profiles")
	contains(t, "lista", page, "Dev", "PO", "QA", "Gestor", "Gerenciar casos de teste", "0 pessoas", `href="/profiles/new"`)

	_, page = b.submit("/profiles/new", "/profiles", url.Values{"name": {"QA"}, "permissions": {"bugs.manage", "reports.view"}})
	contains(t, "nome repetido", page, "Já existe um perfil com este nome.", `value="QA"`)
	for permission, want := range map[string]bool{"bugs.manage": true, "bugs.create": true, "reports.view": true, "cases.manage": false} {
		if got := isChecked(page, permission); got != want {
			t.Errorf("%s marcada = %v depois do erro", permission, got)
		}
	}

	_, page = b.submit("/profiles/new", "/profiles", url.Values{"name": {"Suporte"}, "permissions": {"bugs.create"}})
	contains(t, "criado", page, "Perfil criado.", "Suporte")
	support := profileID(t, svc, "Suporte")
	edit := fmt.Sprintf("/profiles/%d/edit", support)

	person, _, err := svc.CreateUser(context.Background(), root, service.CreateUserInput{Name: "Ana", Email: "ana@batata.test", ProjectID: project.ID, ProfileID: support})
	if err != nil {
		t.Fatal(err)
	}
	_, page = b.get(edit)
	contains(t, "em uso", page, "A mudança vale na hora para 1 pessoa")
	excludes(t, "em uso", page, "Excluir perfil")
	_, page = b.submit(edit, fmt.Sprintf("/profiles/%d/delete", support), url.Values{})
	contains(t, "exclusão recusada", page, "Este perfil está em uso.")

	_, page = b.submit(edit, fmt.Sprintf("/profiles/%d", support), url.Values{"name": {"Atendimento"}, "permissions": {"bugs.manage"}})
	contains(t, "renomeado", page, "Perfil atualizado.", "Atendimento")
	excludes(t, "renomeado", page, "Suporte")
	if access, _ := svc.AccessFor(context.Background(), person, project.ID); !access.Can(domain.ManageBugs) || !access.Can(domain.CreateBugs) {
		t.Errorf("a mudança deveria valer na hora: %v", access.Permissions())
	}

	if err := svc.RemoveProjectMember(context.Background(), root, project.ID, person.ID); err != nil {
		t.Fatal(err)
	}
	_, page = b.get(edit)
	contains(t, "sem uso", page, "Excluir perfil")
	_, page = b.submit(edit, fmt.Sprintf("/profiles/%d/delete", support), url.Values{})
	contains(t, "excluído", page, "Perfil excluído.")
	excludes(t, "excluído", page, "Atendimento")

	if status, _ := b.get("/profiles/999/edit"); status != 404 {
		t.Errorf("perfil que não existe: %d", status)
	}
}

func isChecked(page, permission string) bool {
	return regexp.MustCompile(`<input[^>]*value="` + regexp.QuoteMeta(permission) + `"[^>]*\schecked`).MatchString(page)
}

// Quem gerencia o projeto monta o time sozinho: cadastra gente nova, troca o perfil
// dos outros e cria projetos. O próprio perfil e os perfis em si, não.
func TestManagerBuildsTheTeam(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	manager := b.enter(svc, root, project.ID, "Gestor")
	home := fmt.Sprintf("/projects/%d", project.ID)

	if status, _ := b.get("/profiles"); status != 403 {
		t.Errorf("a tela de perfis é do Root, veio %d", status)
	}
	_, page := b.get(home)
	contains(t, "projeto", page, "Cadastrar uma pessoa nova", "O que cada perfil pode fazer", home+"/archive", `href="`+home+`/reports"`)
	excludes(t, "projeto", page, `href="/profiles`, home+"/delete", `id="profile-`+fmt.Sprint(manager.ID)+`"`)

	form := url.Values{"name": {"Ana"}, "email": {"sem arroba"}, "profile_id": {fmt.Sprint(profileID(t, svc, "Dev"))}}
	_, page = b.submit(home, home+"/members/new", form)
	contains(t, "e-mail inválido", page, "Informe um e-mail válido.", `value="sem arroba"`, "<details open")

	form.Set("email", "ana@batata.test")
	_, page = b.submit(home, home+"/members/new", form)
	contains(t, "pessoa cadastrada", page, "Senha temporária", "ana@batata.test")
	_, again := b.get(home)
	excludes(t, "a senha aparece uma vez só", again, "Senha temporária")

	ana := regexp.MustCompile(`id="profile-(\d+)"`).FindStringSubmatch(page)
	if ana == nil {
		t.Fatal("a pessoa nova não apareceu com o seletor de perfil")
	}
	_, page = b.submit(home, home+"/members", url.Values{"user_id": {ana[1]}, "profile_id": {fmt.Sprint(profileID(t, svc, "QA"))}})
	contains(t, "perfil trocado", page, "Pessoas do projeto atualizadas.")
	_, page = b.submit(home, home+"/members", url.Values{"user_id": {fmt.Sprint(manager.ID)}, "profile_id": {fmt.Sprint(profileID(t, svc, "Dev"))}})
	contains(t, "o próprio perfil", page, "Ninguém muda o próprio perfil.")

	_, page = b.submit("/projects/new", "/projects", url.Values{"key": {"WEB"}, "name": {"Portal"}})
	contains(t, "projeto novo", page, "Projeto criado.", "Portal", manager.Name)
}

// Cada tela mostra só o que o perfil deixa fazer, e o servidor recusa o resto.
func TestScreensFollowTheProfile(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	ctx := context.Background()
	home := fmt.Sprintf("/projects/%d", project.ID)
	plans, err := svc.ListTestPlans(ctx, root, project.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	rootPlan := fmt.Sprintf("%s/plans/%d", home, plans[0].ID)
	const rootBug = "/bugs/1"

	dev := b.enter(svc, root, project.ID, "Dev")
	_, page := b.get(home + "/cases")
	contains(t, "menu do dev", page, home+"/cases/new", ">Dev<")
	excludes(t, "menu do dev", page, `href="`+home+`/reports"`, `href="`+home+`"`, `href="/profiles"`, `href="/projects/new"`)
	for _, path := range []string{home + "/reports", "/projects/new", home + "/webhooks", rootPlan + "/edit", home + rootBug + "/edit"} {
		if status, _ := b.get(path); status != 403 {
			t.Errorf("%s para o dev: %d, esperado 403", path, status)
		}
	}
	// Sem relatórios, o projeto abre nos casos.
	_, page = b.get("/")
	contains(t, "início do dev", page, `href="`+home+`/cases" class="card`)

	// O plano de outra pessoa é só leitura; o próprio, não.
	_, page = b.get(rootPlan)
	excludes(t, "plano alheio", page, rootPlan+"/edit", rootPlan+"/cases")
	_, page = b.submit(home+"/plans/new", home+"/plans", url.Values{"name": {"Fumaça do dev"}})
	own := regexp.MustCompile(home + `/plans/\d+/edit`).FindString(page)
	if own == "" || own == rootPlan+"/edit" {
		t.Errorf("o dev deveria poder editar o plano que criou")
	}

	// Ao registrar um bug, a situação não aparece; no detalhe, só o que é dele.
	_, page = b.get(home + "/bugs/new")
	contains(t, "bug novo", page, `<input type="hidden" name="status" value="open"`)
	excludes(t, "bug novo", page, `<select id="status"`)
	_, page = b.submit(home+"/bugs/new", home+"/bugs", url.Values{
		"title": {"Botão some"}, "severity": {"high"}, "status": {"open"}, "assignee_id": {fmt.Sprint(dev.ID)},
	})
	contains(t, "bug do dev", page, "Botão some", "/edit", `value="in_progress"`, `value="resolved"`)
	excludes(t, "bug do dev", page, `value="not_a_bug"`, "/delete")
	_, page = b.get(home + rootBug)
	excludes(t, "bug alheio", page, rootBug+"/edit", `name="status"`)

	// PO não executa testes: sem o botão de abrir run, e o servidor confirma.
	b.enter(svc, root, project.ID, "PO")
	_, page = b.get(home + "/runs")
	excludes(t, "runs para PO", page, home+"/runs/new")
	if status, _ := b.get(home + "/runs/new"); status != 403 {
		t.Errorf("run nova para PO: %d", status)
	}
	if status, _ := b.submit(home+"/runs", home+"/runs", url.Values{"name": {"Run"}}); status != 403 {
		t.Errorf("criar run como PO: %d", status)
	}
	_, page = b.get(rootPlan)
	contains(t, "PO gerencia qualquer plano", page, rootPlan+"/edit")
}

// Trocar de projeto mantém a seção, menos quando o perfil no outro não a abre.
func TestSwitchingProjectRespectsTheOtherProfile(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	other, err := svc.CreateProject(context.Background(), root, "WEB", "Portal", "")
	if err != nil {
		t.Fatal(err)
	}
	person := b.enter(svc, root, project.ID, "Gestor")
	if err := svc.SetProjectMember(context.Background(), root, other.ID, person.ID, profileID(t, svc, "Dev")); err != nil {
		t.Fatal(err)
	}

	picker := func(from string) string {
		_, page := b.get(from)
		start := strings.Index(page, `<details class="relative" name="topbar"`)
		return page[start : start+strings.Index(page[start:], "</details>")]
	}
	from, to := fmt.Sprintf("/projects/%d", project.ID), fmt.Sprintf("/projects/%d", other.ID)
	contains(t, "de casos", picker(from+"/cases"), to+"/cases")
	contains(t, "de relatórios", picker(from+"/reports"), to+"/cases", from+"/reports")
	contains(t, "de webhooks", picker(from+"/webhooks"), to+"/cases")
}
