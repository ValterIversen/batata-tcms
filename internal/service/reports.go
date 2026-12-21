package service

import (
	"context"
	"slices"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ProjectReport monta os números do projeto no recorte pedido: cobertura,
// aprovação, bugs e as tabelas por módulo, versão e responsável. Versão ou tag
// que não existe no projeto é ignorada, e o relatório devolve o filtro que
// valeu.
func (s *Services) ProjectReport(ctx context.Context, actor domain.User, projectID int64, filter domain.ReportFilter) (domain.ProjectReport, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return domain.ProjectReport{}, err
	}

	project, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return domain.ProjectReport{}, err
	}

	var data domain.ReportData
	if data.Versions, err = s.store.ListVersions(ctx, projectID); err != nil {
		return domain.ProjectReport{}, err
	}
	tags, err := s.moduleTags(ctx, projectID)
	if err != nil {
		return domain.ProjectReport{}, err
	}

	if !slices.Contains(data.Versions, filter.Version) {
		filter.Version = ""
	}
	if !slices.Contains(tags, filter.Tag) {
		filter.Tag = ""
	}

	// Os meses do relatório são os do fuso do servidor, como as datas na tela.
	now := s.now().Local()
	since := filter.Period.Since(now)

	if data.Cases, err = s.store.ReportCases(ctx, projectID, filter.Version, since); err != nil {
		return domain.ProjectReport{}, err
	}
	if data.Executions, err = s.store.ReportExecutions(ctx, projectID, filter, since); err != nil {
		return domain.ProjectReport{}, err
	}
	if data.Bugs, err = s.store.ReportBugs(ctx, projectID); err != nil {
		return domain.ProjectReport{}, err
	}

	report := domain.BuildReport(data, filter, now)
	report.Project = project
	report.Tags = tags
	return report, nil
}

// ModuleTags lista as tags já usadas em casos e bugs, para sugerir as mesmas na
// documentação.
func (s *Services) ModuleTags(ctx context.Context, actor domain.User, projectID int64) ([]string, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.moduleTags(ctx, projectID)
}

// moduleTags junta as tags dos casos e dos bugs do projeto.
func (s *Services) moduleTags(ctx context.Context, projectID int64) ([]string, error) {
	caseTags, err := s.store.ListProjectTags(ctx, projectID)
	if err != nil {
		return nil, err
	}
	bugTags, err := s.store.ListProjectBugTags(ctx, projectID)
	if err != nil {
		return nil, err
	}

	tags := slices.Concat(caseTags, bugTags)
	slices.Sort(tags)
	return slices.Compact(tags), nil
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
