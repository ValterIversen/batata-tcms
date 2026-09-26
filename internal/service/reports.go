package service

import (
	"context"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// historyLimit é quantas execuções entram no gráfico de evolução. Mais que isso
// deixa o eixo ilegível.
const historyLimit = 20

// weeksInReport é o intervalo do gráfico de bugs por semana.
const weeksInReport = 8

// ProjectReport monta os números do projeto: casos, cobertura, evolução da taxa
// de aprovação e bugs.
func (s *Services) ProjectReport(ctx context.Context, actor domain.User, projectID int64) (domain.ProjectReport, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return domain.ProjectReport{}, err
	}

	project, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return domain.ProjectReport{}, err
	}

	report := domain.ProjectReport{Project: project}

	cases, err := s.store.CountCasesByStatus(ctx, projectID)
	if err != nil {
		return domain.ProjectReport{}, err
	}
	report.TotalCases = cases.Total
	report.ReadyCases = cases.Ready
	report.DraftCases = cases.Draft
	report.AutomatedCase = cases.Automated

	if report.CoveredCases, err = s.store.CountCoveredCases(ctx, projectID); err != nil {
		return domain.ProjectReport{}, err
	}

	runs, err := s.store.CountRunsAndExecutions(ctx, projectID)
	if err != nil {
		return domain.ProjectReport{}, err
	}
	report.TotalRuns = runs.Runs
	report.TotalExecutions = runs.Executions
	report.OpenExecutions = runs.OpenExecutions

	if report.History, err = s.store.ExecutionHistory(ctx, projectID, historyLimit); err != nil {
		return domain.ProjectReport{}, err
	}

	if report.Bugs, err = s.store.CountBugsBySeverityAndStatus(ctx, projectID); err != nil {
		return domain.ProjectReport{}, err
	}

	now := s.now()
	since := domain.WeekStart(now).AddDate(0, 0, -7*(weeksInReport-1))

	counts, err := s.store.BugsPerWeek(ctx, projectID, since)
	if err != nil {
		return domain.ProjectReport{}, err
	}
	report.BugsPerWeek = domain.FillWeeks(counts, weeksInReport, now)

	return report, nil
}

// ExecutionReport monta o relatório de uma execução: resultados, falhas e os
// bugs ligados a cada falha.
func (s *Services) ExecutionReport(ctx context.Context, actor domain.User, executionID int64) (domain.ExecutionReport, error) {
	execution, run, results, _, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return domain.ExecutionReport{}, err
	}

	project, err := s.store.GetProject(ctx, run.ProjectID)
	if err != nil {
		return domain.ExecutionReport{}, err
	}

	bugsByCase, err := s.store.BugsByCaseInExecution(ctx, executionID)
	if err != nil {
		return domain.ExecutionReport{}, err
	}

	bugs, err := s.store.ListBugsByExecution(ctx, executionID)
	if err != nil {
		return domain.ExecutionReport{}, err
	}

	failures := make([]domain.FailureWithBugs, 0)
	for _, result := range domain.Failures(results) {
		failures = append(failures, domain.FailureWithBugs{
			Result: result,
			Bugs:   bugsByCase[result.CaseID],
		})
	}

	return domain.ExecutionReport{
		Project:   project,
		Run:       run,
		Execution: execution,
		Results:   results,
		Failures:  failures,
		Bugs:      bugs,
	}, nil
}
