package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ErrUnknownProject é devolvido quando o prefixo informado na API não existe ou
// o token não tem acesso a ele.
var ErrUnknownProject = errors.New("projeto não encontrado")

// SubmitResult é o resultado de um caso enviado pelo pipeline.
type SubmitResult struct {
	Case    string
	Status  domain.ResultStatus
	Comment string
}

// SubmitResultsInput é o corpo aceito pelo endpoint de resultados.
type SubmitResultsInput struct {
	Run         string
	Plan        string
	Environment string
	Build       string
	// NewExecution força uma execução nova mesmo havendo uma aberta.
	NewExecution bool
	// Close encerra a execução ao final do envio.
	Close   bool
	Results []SubmitResult
}

// SubmitResultsOutput conta o que foi aplicado, para o pipeline conseguir
// verificar o envio.
type SubmitResultsOutput struct {
	Project   domain.Project
	Run       domain.Run
	Execution domain.Execution
	Applied   int
	// Ignored lista os casos que não existem no projeto ou não estão na run.
	Ignored []string
}

// ProjectByKey resolve o projeto pelo prefixo, validando o acesso de quem está
// chamando a API.
func (s *Services) ProjectByKey(ctx context.Context, actor domain.User, key string) (domain.Project, error) {
	project, err := s.store.GetProjectByKey(ctx, strings.TrimSpace(key))
	if err != nil {
		if errIsNotFound(err) {
			return domain.Project{}, ErrUnknownProject
		}
		return domain.Project{}, err
	}

	access, err := s.AccessFor(ctx, actor, project.ID)
	if err != nil {
		return domain.Project{}, err
	}
	// Quem não participa do projeto não deve nem saber que ele existe.
	if !access.CanView() {
		return domain.Project{}, ErrUnknownProject
	}

	return project, nil
}

// SubmitResults registra os resultados de uma rodada automatizada. A run é
// reaproveitada pelo nome e o plano, quando informado, monta o conjunto de
// casos — assim o pipeline manda sempre o mesmo corpo.
func (s *Services) SubmitResults(ctx context.Context, actor domain.User, projectKey string, in SubmitResultsInput) (SubmitResultsOutput, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	if err := s.requireEdit(ctx, actor, project.ID); err != nil {
		return SubmitResultsOutput{}, err
	}

	if strings.TrimSpace(in.Run) == "" {
		v := &domain.ValidationError{}
		v.Add("run", "err.required")
		return SubmitResultsOutput{}, v
	}

	run, err := s.findOrCreateRun(ctx, actor, project.ID, in)
	if err != nil {
		return SubmitResultsOutput{}, err
	}

	if strings.TrimSpace(in.Plan) != "" {
		plan, err := s.store.PlanByName(ctx, project.ID, in.Plan)
		if err != nil {
			if errIsNotFound(err) {
				v := &domain.ValidationError{}
				v.Add("plan", "err.not_found")
				return SubmitResultsOutput{}, v
			}
			return SubmitResultsOutput{}, err
		}
		if _, err := s.AddPlanToRun(ctx, actor, run.ID, plan.ID); err != nil {
			return SubmitResultsOutput{}, err
		}
		// A contagem de casos mudou.
		if run, err = s.store.GetRun(ctx, run.ID); err != nil {
			return SubmitResultsOutput{}, err
		}
	}

	execution, err := s.findOrCreateExecution(ctx, actor, run, in.NewExecution)
	if err != nil {
		return SubmitResultsOutput{}, err
	}

	output := SubmitResultsOutput{
		Project:   project,
		Run:       run,
		Execution: execution,
		Ignored:   []string{},
	}

	for _, result := range in.Results {
		applied, err := s.applyResult(ctx, actor, project, execution.ID, result)
		if err != nil {
			return SubmitResultsOutput{}, err
		}
		if applied {
			output.Applied++
		} else {
			output.Ignored = append(output.Ignored, result.Case)
		}
	}

	if in.Close {
		if err := s.CloseExecution(ctx, actor, execution.ID); err != nil && !errors.Is(err, ErrExecutionClosed) {
			return SubmitResultsOutput{}, err
		}
	}

	// Recarrega para devolver o progresso já atualizado.
	if output.Execution, err = s.store.GetExecution(ctx, execution.ID); err != nil {
		return SubmitResultsOutput{}, err
	}

	return output, nil
}

func (s *Services) findOrCreateRun(ctx context.Context, actor domain.User, projectID int64, in SubmitResultsInput) (domain.Run, error) {
	run, err := s.store.RunByName(ctx, projectID, in.Run)
	if err == nil {
		return run, nil
	}
	if !errIsNotFound(err) {
		return domain.Run{}, err
	}

	return s.CreateRun(ctx, actor, projectID, RunInput{
		Name:        in.Run,
		Environment: in.Environment,
		Build:       in.Build,
	})
}

// findOrCreateExecution reaproveita a execução aberta, a não ser que o pipeline
// peça uma nova.
func (s *Services) findOrCreateExecution(ctx context.Context, actor domain.User, run domain.Run, forceNew bool) (domain.Execution, error) {
	if !forceNew {
		execution, err := s.store.OpenExecution(ctx, run.ID)
		if err == nil {
			return execution, nil
		}
		if !errIsNotFound(err) {
			return domain.Execution{}, err
		}
	}

	return s.StartExecution(ctx, actor, run.ID)
}

// applyResult grava um resultado. Devolve falso quando o caso não existe no
// projeto ou não faz parte da execução — o pipeline recebe essa lista de volta
// em vez de um erro, para não derrubar a rodada inteira por um caso.
func (s *Services) applyResult(ctx context.Context, actor domain.User, project domain.Project, executionID int64, result SubmitResult) (bool, error) {
	seq, ok := domain.ParseCaseKey(project.Key, result.Case)
	if !ok {
		return false, nil
	}

	testCase, err := s.store.CaseBySeq(ctx, project.ID, seq)
	if err != nil {
		if errIsNotFound(err) {
			return false, nil
		}
		return false, err
	}

	if _, err := s.store.GetResultByCase(ctx, executionID, testCase.ID); err != nil {
		if errIsNotFound(err) {
			return false, nil
		}
		return false, err
	}

	if !domain.ValidResultStatus(string(result.Status)) {
		return false, nil
	}

	if err := s.RecordResult(ctx, actor, executionID, testCase.ID, RecordInput{
		Status:  result.Status,
		Comment: result.Comment,
	}); err != nil {
		return false, err
	}

	return true, nil
}

// CreateBugs registra vários bugs de uma vez, que é como o pipeline reporta
// falhas encontradas fora de um caso de teste.
func (s *Services) CreateBugs(ctx context.Context, actor domain.User, projectKey string, inputs []BugInput) ([]domain.Bug, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return nil, err
	}

	bugs := make([]domain.Bug, 0, len(inputs))
	for _, in := range inputs {
		// Valores padrão deixam o corpo do pipeline mais curto.
		if in.Severity == "" {
			in.Severity = domain.SeverityMedium
		}
		if in.Status == "" {
			in.Status = domain.BugOpen
		}

		bug, err := s.CreateBug(ctx, actor, project.ID, in)
		if err != nil {
			return nil, err
		}
		bugs = append(bugs, bug)
	}

	return bugs, nil
}
