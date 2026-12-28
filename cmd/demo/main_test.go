package main

import (
	"context"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/config"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// A demonstração usa quase todos os serviços: se um deles muda, ela quebra aqui, e
// não na mão de quem rodou o "make demo".
func TestDemoIsComplete(t *testing.T) {
	cfg := config.Config{DataDir: t.TempDir()}
	if err := create(cfg, time.Now()); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(cfg.DatabasePath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, svc := context.Background(), service.New(store.New(db))

	for _, person := range people {
		user, err := svc.Authenticate(ctx, person.email, password, "127.0.0.1")
		if err != nil {
			t.Fatalf("%s não entrou: %v", person.name, err)
		}
		projects, err := svc.ListProjects(ctx, user, false)
		if err != nil || len(projects) != 2 {
			t.Fatalf("%s vê %d projetos (%v), queria 2", person.name, len(projects), err)
		}
	}

	root, err := svc.Authenticate(ctx, people[0].email, password, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	projects, _ := svc.ListProjects(ctx, root, false)
	for _, project := range projects {
		if project.Project.Key != "LOJA" {
			continue
		}
		rules, unknown, err := svc.RuleCoverage(ctx, root, project.Project.ID)
		if err != nil {
			t.Fatal(err)
		}
		if covered := domain.CountCovered(rules); covered == 0 || covered == len(rules) || len(unknown) > 0 {
			t.Errorf("%d de %d regras cobertas e %d tags sem regra: a demonstração devia ter regras com e sem caso", covered, len(rules), len(unknown))
		}
	}
}
