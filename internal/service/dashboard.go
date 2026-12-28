package service

import (
	"context"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// dashboardItems limita cada lista do início: é um atalho, não um relatório.
const dashboardItems = 6

// Dashboard é o que a pessoa vê ao entrar: onde continuar e o que está aberto.
type Dashboard struct {
	Projects   []domain.ProjectMembership
	Executions []domain.OpenExecution
	Bugs       []domain.PendingBug
}

func (s *Services) Dashboard(ctx context.Context, actor domain.User) (Dashboard, error) {
	var (
		data Dashboard
		err  error
	)
	if data.Projects, err = s.ListProjects(ctx, actor, false); err != nil {
		return Dashboard{}, err
	}
	if data.Executions, err = s.store.OpenExecutionsFor(ctx, actor, dashboardItems); err != nil {
		return Dashboard{}, err
	}
	if data.Bugs, err = s.store.PendingBugsFor(ctx, actor, dashboardItems); err != nil {
		return Dashboard{}, err
	}
	return data, nil
}
