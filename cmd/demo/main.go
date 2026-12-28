// Comando demo cria uma instalação de demonstração: uma loja fictícia com meses
// de casos, execuções, bugs e documentação. Serve para conhecer o sistema e para
// as imagens do README. Tudo aqui é inventado.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"time"

	"github.com/valteriversen/batata-tcms/internal/config"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// password vale para todas as contas da demonstração.
const password = "batata-demo"

//go:embed files/logo.svg
var logo []byte

//go:embed files/carrinho.png
var evidence []byte

func main() {
	cfg := config.Load()
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		fail(err)
	}
	if _, err := os.Stat(cfg.DatabasePath()); err == nil {
		fmt.Printf("Já existe um banco em %s. Para criar a demonstração de novo, apague a pasta.\n", cfg.DataDir)
	} else if err := create(cfg, time.Now()); err != nil {
		fail(err)
	}
	fmt.Printf("Entre com %s (Root) ou %s, senha %s.\n", people[0].email, people[1].email, password)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "erro:", err)
	os.Exit(1)
}

// demo guarda o que os passos da criação têm em comum. O relógio anda para trás e
// para a frente: cada coisa nasce no dia em que teria acontecido.
type demo struct {
	context.Context
	svc   *service.Services
	now   time.Time
	clock time.Time
	users map[string]domain.User
	// profiles guarda os perfis iniciais pelo nome.
	profiles map[string]int64
	project  domain.Project
	cases    map[string]domain.TestCase
	random   *rand.Rand
}

func create(cfg config.Config, now time.Time) error {
	db, err := store.Open(cfg.DatabasePath())
	if err != nil {
		return err
	}
	defer db.Close()
	storage, err := files.New(cfg.AttachmentsDir())
	if err != nil {
		return err
	}

	d := &demo{
		Context: context.Background(), now: now, users: map[string]domain.User{}, profiles: map[string]int64{}, cases: map[string]domain.TestCase{},
		random: rand.New(rand.NewPCG(7, 2026)),
	}
	d.svc = service.New(store.New(db)).WithFiles(storage).WithClock(func() time.Time { return d.clock })

	for _, step := range []func() error{d.team, d.library, d.docs, d.runs, d.bugs, d.app} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// at leva o relógio para as 10 h de um dia no passado, mais alguns minutos.
func (d *demo) at(daysAgo, minutes int) {
	day := d.now.AddDate(0, 0, -daysAgo)
	d.clock = time.Date(day.Year(), day.Month(), day.Day(), 10, minutes, 0, 0, day.Location())
	if d.clock.After(d.now) {
		d.clock = d.now.Add(-time.Duration(60-minutes%60) * time.Second)
	}
}

// team cria a organização, as pessoas e o projeto da loja.
func (d *demo) team() error {
	d.at(210, 0)
	root, err := d.svc.Setup(d, service.SetupInput{
		OrgName: "Loja Batata", ColorPrimary: "#2563eb", ColorSecondary: "#f59e0b", ColorAccent: "#16a34a", Locale: "pt-BR",
		Logo: logo, LogoMime: "image/svg+xml",
		RootName: people[0].name, RootEmail: people[0].email, RootPassword: password,
	})
	if err != nil {
		return err
	}
	d.users[people[0].name] = root
	profiles, err := d.svc.ListProfiles(d)
	if err != nil {
		return err
	}
	for _, profile := range profiles {
		d.profiles[profile.Name] = profile.ID
	}
	if d.project, err = d.svc.CreateProject(d, root, "LOJA", "Loja virtual", "Site da Loja Batata: catálogo, checkout e pedidos."); err != nil {
		return err
	}
	for _, person := range people[1:] {
		user, temporary, err := d.svc.CreateUser(d, root, service.CreateUserInput{
			Name: person.name, Email: person.email, Locale: "pt-BR", ProjectID: d.project.ID, ProfileID: d.profiles[person.profile],
		})
		if err != nil {
			return err
		}
		if err := d.svc.ChangePassword(d, user.ID, temporary, password); err != nil {
			return err
		}
		if user, err = d.svc.Authenticate(d, person.email, password, "127.0.0.1"); err != nil {
			return err
		}
		d.users[person.name] = user
	}
	for _, account := range accounts {
		if _, err := d.svc.CreateTestAccount(d, root, d.project.ID, account); err != nil {
			return err
		}
	}
	return nil
}

// library escreve os casos e os planos.
func (d *demo) library() error {
	d.at(165, 0)
	qa := d.users["Bia Martins"]
	agent := d.users["Bia Martins"]
	agent.Via = "Claude"
	for _, draft := range []bool{false, true} {
		author := qa
		if draft {
			d.at(4, 0)
			author = agent
		}
		drafts, titles := []service.CaseDraft{}, []string{}
		for _, item := range cases {
			if item.draft == draft {
				drafts = append(drafts, item.toDraft())
				titles = append(titles, item.title)
			}
		}
		results, err := d.svc.CreateCases(d, author, d.project.ID, drafts)
		if err != nil {
			return err
		}
		ids := []int64{}
		for i, result := range results {
			d.cases[titles[i]] = result.Case
			ids = append(ids, result.Case.ID)
		}
		if !draft {
			if _, err := d.svc.MarkCasesReady(d, qa, ids); err != nil {
				return err
			}
		}
	}

	d.at(163, 0)
	for _, plan := range []struct{ name, description, tag string }{
		{"Regressivo", "Tudo o que roda antes de cada versão.", ""},
		{"Fumaça", "O mínimo para saber se a loja está de pé.", "smoke"},
	} {
		created, err := d.svc.CreateTestPlan(d, qa, d.project.ID, plan.name, plan.description)
		if err != nil {
			return err
		}
		if _, err := d.svc.AddCasesToPlan(d, qa, created.ID, domain.CaseFilter{Tag: plan.tag}); err != nil {
			return err
		}
	}
	return nil
}

// docs publica a documentação, registra uma mudança no sistema e deixa uma
// proposta da IA esperando aprovação.
func (d *demo) docs() error {
	ids, inputs := map[string]int64{}, map[string]service.DocInput{}
	for _, page := range pages {
		d.at(page.daysAgo, 0)
		in := service.DocInput{Title: page.title, Tags: page.tags, Body: page.body}
		if parent, ok := ids[page.parent]; ok {
			in.ParentID = &parent
		}
		inputs[page.title] = in
		id, err := d.svc.CreateDoc(d, d.users[page.author], d.project.ID, in)
		if err != nil {
			return fmt.Errorf("%s: %w", page.title, err)
		}
		ids[page.title] = id
	}

	d.at(39, 0)
	for _, page := range pages {
		if page.change == "" {
			continue
		}
		in := inputs[page.title]
		in.Body, in.Note, in.Base = page.changed, page.change, 1
		in.Behavior, in.SystemVersion = true, "1.4.0"
		if err := d.svc.UpdateDoc(d, d.users[page.author], d.project.ID, ids[page.title], in); err != nil {
			return err
		}
	}

	d.at(1, 0)
	agent := d.users["Caio Nunes"]
	agent.Via = "Claude"
	_, err := d.svc.ProposeDocs(d, agent, d.project.ID, []service.DocDraft{proposal})
	return err
}

// runs executa o plano regressivo a cada versão. A última ainda está em andamento.
func (d *demo) runs() error {
	testers := []domain.User{d.users["Bia Martins"], d.users["Davi Rocha"]}
	for i, release := range releases {
		d.at(release.daysAgo, 0)
		run, err := d.svc.CreateRun(d, testers[0], d.project.ID, service.RunInput{
			Name: "Regressivo " + release.build, Environment: "Homologação", Build: release.build,
			AssigneeIDs: []int64{testers[0].ID, testers[1].ID},
		})
		if err != nil {
			return err
		}
		plans, err := d.svc.ListTestPlans(d, testers[0], d.project.ID, true)
		if err != nil {
			return err
		}
		plan := plans[slices.IndexFunc(plans, func(plan domain.TestPlan) bool { return plan.Name == "Regressivo" })]
		if _, err := d.svc.AddPlanToRun(d, testers[0], run.ID, plan.ID); err != nil {
			return err
		}
		execution, err := d.svc.StartExecution(d, testers[0], run.ID, release.build)
		if err != nil {
			return err
		}
		if err := d.execute(execution, release, testers); err != nil {
			return err
		}
		if i < len(releases)-1 {
			d.at(release.daysAgo-1, 0)
			if err := d.svc.CloseExecution(d, testers[0], execution.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *demo) execute(execution domain.Execution, release release, testers []domain.User) error {
	_, _, results, _, err := d.svc.GetExecution(d, testers[0], execution.ID)
	if err != nil {
		return err
	}
	last := release.build == releases[len(releases)-1].build
	for i, result := range results {
		status := domain.ResultPassed
		switch chance := d.random.IntN(100); {
		case slices.Contains(release.failing, result.Title):
			status = domain.ResultFailed
		case last && i >= len(results)*3/5:
			// O que falta executar na versão atual.
			continue
		case chance < release.failures:
			status = domain.ResultFailed
		case chance < release.failures+4:
			status = domain.ResultBlocked
		case chance < release.failures+6:
			status = domain.ResultSkipped
		}
		in := service.RecordInput{Status: status}
		switch status {
		case domain.ResultFailed:
			in.Comment = "Diferente do esperado. Veja o bug ligado a este caso."
		case domain.ResultBlocked:
			in.Comment = "O ambiente de homologação caiu durante o teste."
		}
		d.at(release.daysAgo, 5+i)
		if err := d.svc.RecordResult(d, testers[i%2], execution.ID, result.CaseID, in); err != nil {
			return err
		}
	}
	return nil
}

// bugs abre os bugs no dia em que teriam aparecido e conta a história de cada um.
func (d *demo) bugs() error {
	executions := map[string]int64{}
	runs, err := d.svc.ListRuns(d, d.users[people[0].name], d.project.ID, true)
	if err != nil {
		return err
	}
	for _, run := range runs {
		_, _, list, _, err := d.svc.GetRun(d, d.users[people[0].name], run.ID)
		if err != nil {
			return err
		}
		executions[list[0].Build] = list[0].ID
	}

	for _, item := range bugs {
		d.at(item.daysAgo, 30)
		in := item.toInput()
		in.AssigneeID = d.users[item.assignee].ID
		if testCase, ok := d.cases[item.testCase]; ok {
			in.CaseID, in.ExecutionID = testCase.ID, executions[item.found]
		}
		bug, err := d.svc.CreateBug(d, d.users[item.reporter], d.project.ID, in)
		if err != nil {
			return fmt.Errorf("%s: %w", item.title, err)
		}
		if item.evidence {
			if _, err := d.svc.AttachToBug(d, d.users[item.reporter], bug.ID, bytes.NewReader(evidence), "carrinho.png", "image/png"); err != nil {
				return err
			}
		}
		// PO registra bugs, mas quem confere a correção é QA.
		tester := d.users[item.reporter]
		if item.reporter == "Duda Lopes" {
			tester = d.users["Bia Martins"]
		}
		for i, move := range item.moves {
			d.at(move.daysAgo, 40+i)
			actor := tester
			if move.status == domain.BugInProgress || move.status == domain.BugResolved {
				actor = d.users[item.assignee]
			}
			if _, err := d.svc.ChangeBugStatus(d, actor, bug.ID, move.status, move.fixed, move.note); err != nil {
				return fmt.Errorf("%s: %w", item.title, err)
			}
		}
	}
	return nil
}

// app é um segundo projeto, menor, para a tela inicial ter o que comparar.
func (d *demo) app() error {
	root := d.users[people[0].name]
	d.at(60, 0)
	project, err := d.svc.CreateProject(d, root, "APP", "Aplicativo", "Aplicativo da Loja Batata para Android e iPhone.")
	if err != nil {
		return err
	}
	for _, person := range people[1:] {
		if err := d.svc.SetProjectMember(d, root, project.ID, d.users[person.name].ID, d.profiles[person.profile]); err != nil {
			return err
		}
	}
	drafts := []service.CaseDraft{}
	for _, item := range appCases {
		drafts = append(drafts, item.toDraft())
	}
	results, err := d.svc.CreateCases(d, root, project.ID, drafts)
	if err != nil {
		return err
	}
	ids, keys := []int64{}, []string{}
	for _, result := range results {
		ids = append(ids, result.Case.ID)
		keys = append(keys, domain.CaseKey(project.Key, result.Case.Seq))
	}
	if _, err := d.svc.MarkCasesReady(d, root, ids); err != nil {
		return err
	}
	d.at(5, 0)
	out, err := d.svc.OpenRun(d, d.users["Davi Rocha"], project.Key, service.OpenRunInput{
		Name: "Regressivo 2.1.0", Environment: "Homologação", Build: "2.1.0", Cases: keys,
	})
	if err != nil {
		return err
	}
	for i, id := range ids[:len(ids)-1] {
		d.at(5, 5+i)
		if err := d.svc.RecordResult(d, d.users["Davi Rocha"], out.Execution.ID, id, service.RecordInput{Status: domain.ResultPassed}); err != nil {
			return err
		}
	}
	return nil
}
