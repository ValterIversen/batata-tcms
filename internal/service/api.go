package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// ErrUnknownProject é devolvido quando o prefixo informado na API não existe ou
// o token não tem acesso a ele.
var ErrUnknownProject = errors.New("projeto não encontrado")

// SubmitResult é o resultado de um caso enviado pelo pipeline.
type SubmitResult struct {
	Case    string
	Status  domain.ResultStatus
	Comment string
	// Steps é o resultado de cada passo, na ordem. Opcional.
	Steps []domain.ResultStatus
}

// StepResults numera os resultados dos passos na ordem em que vieram.
func StepResults(statuses []domain.ResultStatus) []domain.StepResult {
	steps := make([]domain.StepResult, 0, len(statuses))
	for i, status := range statuses {
		steps = append(steps, domain.StepResult{Position: i, Status: status})
	}
	return steps
}

// SubmitResultsInput é o corpo aceito pelo endpoint de resultados.
type SubmitResultsInput struct {
	Run         string
	Plan        string
	Description string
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
// reaproveitada pelo nome. O plano, quando informado, define o conjunto de
// casos; sem ele, entram os próprios casos enviados — nos dois jeitos o pipeline
// manda sempre o mesmo corpo.
func (s *Services) SubmitResults(ctx context.Context, actor domain.User, projectKey string, in SubmitResultsInput) (SubmitResultsOutput, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	if err := s.require(ctx, actor, project.ID, domain.RunTests); err != nil {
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

	// Sem plano, o conjunto de casos é o que o pipeline enviar.
	var submitted []store.PinnedCase
	if strings.TrimSpace(in.Plan) == "" {
		keys := make([]string, 0, len(in.Results))
		for _, result := range in.Results {
			if domain.ValidResultStatus(string(result.Status)) {
				keys = append(keys, result.Case)
			}
		}
		if submitted, _, err = s.addCasesByKey(ctx, project, run.ID, keys); err != nil {
			return SubmitResultsOutput{}, err
		}
		if run, err = s.store.GetRun(ctx, run.ID); err != nil {
			return SubmitResultsOutput{}, err
		}
	} else {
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

	execution, err := s.findOrCreateExecution(ctx, actor, run, in.Build, in.NewExecution)
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	// A execução reaproveitada pode ter sido aberta antes de um caso novo chegar.
	if err := s.store.AddMissingResults(ctx, execution.ID, submitted, s.now()); err != nil {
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

// addCasesByKey inclui na run os casos informados que ainda não estão nela e
// devolve todos com a versão que vale. Ficam de fora os que não existem, os
// arquivados e os que não têm versão pronta: eles voltam como ignorados.
func (s *Services) addCasesByKey(ctx context.Context, project domain.Project, runID int64, keys []string) ([]store.PinnedCase, []string, error) {
	runCases, err := s.store.ListRunCases(ctx, runID)
	if err != nil {
		return nil, nil, err
	}
	inRun := make(map[int64]int64, len(runCases))
	for _, runCase := range runCases {
		inRun[runCase.CaseID] = runCase.VersionID
	}

	var found, missing []store.PinnedCase
	ignored := []string{}
	for _, key := range keys {
		testCase, err := s.caseByKey(ctx, project, key)
		if errIsNotFound(err) {
			ignored = append(ignored, key)
			continue
		}
		if err != nil {
			return nil, nil, err
		}

		if versionID, ok := inRun[testCase.ID]; ok {
			found = append(found, store.PinnedCase{CaseID: testCase.ID, VersionID: versionID})
			continue
		}
		if testCase.Archived {
			ignored = append(ignored, key)
			continue
		}
		version, err := s.store.LatestReadyCaseVersion(ctx, testCase.ID)
		if errIsNotFound(err) {
			ignored = append(ignored, key)
			continue
		}
		if err != nil {
			return nil, nil, err
		}

		pinned := store.PinnedCase{CaseID: testCase.ID, VersionID: version.ID}
		found, missing = append(found, pinned), append(missing, pinned)
		inRun[testCase.ID] = version.ID
	}

	_, err = s.store.AddRunCases(ctx, runID, missing)
	return found, ignored, err
}

// caseByKey encontra o caso pelo identificador visível, como APP-12.
func (s *Services) caseByKey(ctx context.Context, project domain.Project, key string) (domain.TestCase, error) {
	seq, ok := domain.ParseCaseKey(project.Key, key)
	if !ok {
		return domain.TestCase{}, domain.ErrNotFound
	}
	return s.store.CaseBySeq(ctx, project.ID, seq)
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
		Description: in.Description,
		Environment: in.Environment,
		Build:       in.Build,
	})
}

// findOrCreateExecution reaproveita a execução aberta, a não ser que o pipeline
// peça uma nova ou esteja testando outra versão.
func (s *Services) findOrCreateExecution(ctx context.Context, actor domain.User, run domain.Run, build string, forceNew bool) (domain.Execution, error) {
	build = strings.TrimSpace(build)
	if !forceNew {
		execution, err := s.store.OpenExecution(ctx, run.ID)
		if err == nil && (build == "" || build == execution.Build) {
			return execution, nil
		}
		if err != nil && !errIsNotFound(err) {
			return domain.Execution{}, err
		}
	}

	return s.StartExecution(ctx, actor, run.ID, build)
}

// applyResult grava um resultado. Devolve falso quando o caso não existe no
// projeto ou não faz parte da execução — o pipeline recebe essa lista de volta
// em vez de um erro, para não derrubar a rodada inteira por um caso.
func (s *Services) applyResult(ctx context.Context, actor domain.User, project domain.Project, executionID int64, result SubmitResult) (bool, error) {
	testCase, err := s.caseByKey(ctx, project, result.Case)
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
		Steps:   StepResults(result.Steps),
	}); err != nil {
		return false, err
	}

	return true, nil
}

// BugDraft é um bug vindo da API, com as ligações pelos nomes que quem está de
// fora conhece.
type BugDraft struct {
	BugInput
	// Case é o identificador visível, como APP-12.
	Case string
	// Assignee é o nome ou o e-mail de alguém do projeto.
	Assignee string
}

// CreateBugs registra vários bugs de uma vez. O que der para deduzir do caso e
// da execução, como tags, versão e ambiente, não precisa vir no corpo.
func (s *Services) CreateBugs(ctx context.Context, actor domain.User, projectKey string, drafts []BugDraft) ([]domain.Bug, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return nil, err
	}
	if err := s.require(ctx, actor, project.ID, domain.CreateBugs); err != nil {
		return nil, err
	}

	// Confere todos antes de gravar o primeiro: uma lista pela metade obrigaria
	// quem enviou a descobrir o que já entrou.
	inputs := make([]BugInput, 0, len(drafts))
	problems := &domain.ValidationError{}
	for i, draft := range drafts {
		in, err := s.resolveBugDraft(ctx, project, draft)
		if err == nil {
			err = in.validate()
		}
		if err == nil {
			_, err = s.bugFields(ctx, project.ID, in)
		}
		if err := collectErrors(problems, "bugs", i, len(drafts), err); err != nil {
			return nil, err
		}
		inputs = append(inputs, in)
	}
	if problems.Any() {
		return nil, problems
	}

	bugs := make([]domain.Bug, 0, len(inputs))
	for _, in := range inputs {
		bug, err := s.CreateBug(ctx, actor, project.ID, in)
		if err != nil {
			return nil, err
		}
		// Relê para devolver também os nomes do caso e do responsável.
		if bug, err = s.store.GetBug(ctx, bug.ID); err != nil {
			return nil, err
		}
		bugs = append(bugs, bug)
	}

	return bugs, nil
}

// resolveBugDraft troca os nomes por ids e completa o que o caso e a execução já
// dizem.
func (s *Services) resolveBugDraft(ctx context.Context, project domain.Project, draft BugDraft) (BugInput, error) {
	in := draft.BugInput
	v := &domain.ValidationError{}

	// Valores padrão deixam o corpo do pipeline mais curto.
	if in.Severity == "" {
		in.Severity = domain.SeverityMedium
	}
	if in.Status == "" {
		in.Status = domain.BugOpen
	}

	assigneeID, err := s.BugAssigneeByName(ctx, project.ID, draft.Assignee)
	if err := collectErrors(v, "", 0, 1, err); err != nil {
		return BugInput{}, err
	}
	in.AssigneeID = assigneeID

	if in.ExecutionID != 0 {
		execution, err := s.store.GetExecution(ctx, in.ExecutionID)
		if errIsNotFound(err) {
			v.Add("execution_id", "err.not_found")
		} else if err != nil {
			return BugInput{}, err
		} else if run, err := s.store.GetRun(ctx, execution.RunID); err != nil {
			return BugInput{}, err
		} else if run.ProjectID != project.ID {
			v.Add("execution_id", "err.not_found")
		} else {
			if in.FoundVersion == "" {
				in.FoundVersion = execution.Build
			}
			if in.Environment == "" {
				in.Environment = run.Environment
			}
		}
	}

	if draft.Case != "" {
		testCase, err := s.caseByKey(ctx, project, draft.Case)
		if errIsNotFound(err) {
			v.Add("case", "err.not_found")
		} else if err != nil {
			return BugInput{}, err
		} else {
			in.CaseID = testCase.ID
			if in.Tags == "" {
				version, err := s.store.LatestCaseVersion(ctx, testCase.ID)
				if err != nil {
					return BugInput{}, err
				}
				in.Tags = strings.Join(version.Tags, ", ")
			}
		}
	}

	return in, v.OrNil()
}

// BugAssigneeByName resolve o responsável informado pela API. Nome vazio é bug
// sem responsável.
func (s *Services) BugAssigneeByName(ctx context.Context, projectID int64, name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, nil
	}
	id, err := s.assigneeByName(ctx, projectID, name)
	if errIsNotFound(err) {
		v := &domain.ValidationError{}
		v.Add("assignee", "err.not_found")
		return 0, v
	}
	return id, err
}

// assigneeByName encontra alguém do projeto pelo nome ou pelo e-mail. Dois com o
// mesmo nome contam como não encontrado: é melhor pedir o e-mail do que errar a
// pessoa.
func (s *Services) assigneeByName(ctx context.Context, projectID int64, name string) (int64, error) {
	people, err := s.store.ListAssignees(ctx, projectID, "")
	if err != nil {
		return 0, err
	}
	matches := []int64{}
	for _, person := range people {
		if strings.EqualFold(person.Name, name) {
			matches = append(matches, person.ID)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}

	user, _, err := s.store.GetUserWithHash(ctx, strings.ToLower(name))
	if err != nil {
		return 0, err
	}
	if !slices.ContainsFunc(people, func(p domain.Assignee) bool { return p.ID == user.ID }) {
		return 0, domain.ErrNotFound
	}
	return user.ID, nil
}

// collectErrors junta os erros de validação de uma lista, dizendo em qual item
// cada um está. Com um item só, o nome do campo vai sozinho. Erros que não são
// de validação interrompem.
func collectErrors(all *domain.ValidationError, list string, index, total int, err error) error {
	if err == nil {
		return nil
	}
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		return err
	}
	for field, message := range verr.Fields {
		if total > 1 {
			field = fmt.Sprintf("%s[%d].%s", list, index, field)
		}
		all.Add(field, message)
	}
	return nil
}

// BugByKey encontra o bug pelo identificador visível, como APP-B7.
func (s *Services) BugByKey(ctx context.Context, actor domain.User, projectKey, bugKey string) (domain.Project, domain.Bug, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return domain.Project{}, domain.Bug{}, err
	}
	seq, ok := domain.ParseBugKey(project.Key, bugKey)
	if !ok {
		return domain.Project{}, domain.Bug{}, domain.ErrNotFound
	}
	bug, err := s.store.BugBySeq(ctx, project.ID, seq)
	return project, bug, err
}

// CaseByKey encontra o caso pelo identificador visível, com a versão mais
// recente.
func (s *Services) CaseByKey(ctx context.Context, actor domain.User, projectKey, caseKey string) (domain.Project, domain.TestCase, domain.CaseVersion, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return domain.Project{}, domain.TestCase{}, domain.CaseVersion{}, err
	}
	testCase, err := s.caseByKey(ctx, project, caseKey)
	if err != nil {
		return domain.Project{}, domain.TestCase{}, domain.CaseVersion{}, err
	}
	version, err := s.store.LatestCaseVersion(ctx, testCase.ID)
	return project, testCase, version, err
}

// OpenRunInput diz quais casos entram na run: um plano, uma lista, uma suíte ou
// uma tag, juntos ou separados.
type OpenRunInput struct {
	Name         string
	Description  string
	Environment  string
	Build        string
	Plan         string
	Cases        []string
	Suite        string
	Tag          string
	NewExecution bool
}

// OpenRun monta a run e abre a execução antes de haver qualquer resultado, que é
// como trabalha quem executa caso a caso e anexa evidências no caminho. Como no
// envio de resultados, a run é reaproveitada pelo nome.
func (s *Services) OpenRun(ctx context.Context, actor domain.User, projectKey string, in OpenRunInput) (SubmitResultsOutput, error) {
	project, err := s.ProjectByKey(ctx, actor, projectKey)
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	if err := s.require(ctx, actor, project.ID, domain.RunTests); err != nil {
		return SubmitResultsOutput{}, err
	}

	// Plano e suíte são conferidos antes de criar a run, para um nome errado não
	// deixar uma run vazia para trás.
	v := &domain.ValidationError{}
	if strings.TrimSpace(in.Name) == "" {
		v.Add("name", "err.required")
	}
	var plan domain.TestPlan
	if strings.TrimSpace(in.Plan) != "" {
		if plan, err = s.store.PlanByName(ctx, project.ID, strings.TrimSpace(in.Plan)); errIsNotFound(err) {
			v.Add("plan", "err.not_found")
		} else if err != nil {
			return SubmitResultsOutput{}, err
		}
	}
	filter := domain.CaseFilter{Tag: strings.ToLower(strings.TrimSpace(in.Tag))}
	if strings.TrimSpace(in.Suite) != "" {
		if filter.SuiteID, err = s.suiteByPath(ctx, project.ID, in.Suite); errIsNotFound(err) {
			v.Add("suite", "err.not_found")
		} else if err != nil {
			return SubmitResultsOutput{}, err
		}
	}
	if v.Any() {
		return SubmitResultsOutput{}, v
	}

	run, err := s.findOrCreateRun(ctx, actor, project.ID, SubmitResultsInput{
		Run: in.Name, Description: in.Description, Environment: in.Environment, Build: in.Build,
	})
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	if plan.ID != 0 {
		if _, err := s.AddPlanToRun(ctx, actor, run.ID, plan.ID); err != nil {
			return SubmitResultsOutput{}, err
		}
	}
	if filter.SuiteID != 0 || filter.Tag != "" {
		if _, err := s.AddCasesToRun(ctx, actor, run.ID, filter); err != nil {
			return SubmitResultsOutput{}, err
		}
	}
	_, ignored, err := s.addCasesByKey(ctx, project, run.ID, in.Cases)
	if err != nil {
		return SubmitResultsOutput{}, err
	}

	execution, err := s.findOrCreateExecution(ctx, actor, run, in.Build, in.NewExecution)
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	// Uma execução reaproveitada pode não ter os casos que entraram agora.
	runCases, err := s.store.ListRunCases(ctx, run.ID)
	if err != nil {
		return SubmitResultsOutput{}, err
	}
	pinned := make([]store.PinnedCase, 0, len(runCases))
	for _, runCase := range runCases {
		pinned = append(pinned, store.PinnedCase{CaseID: runCase.CaseID, VersionID: runCase.VersionID})
	}
	if err := s.store.AddMissingResults(ctx, execution.ID, pinned, s.now()); err != nil {
		return SubmitResultsOutput{}, err
	}
	if execution, err = s.store.GetExecution(ctx, execution.ID); err != nil {
		return SubmitResultsOutput{}, err
	}

	return SubmitResultsOutput{Project: project, Run: run, Execution: execution, Ignored: ignored}, nil
}

// suiteByPath encontra uma suíte ativa pelo caminho escrito, como
// "Produto / Cupom".
func (s *Services) suiteByPath(ctx context.Context, projectID int64, path string) (int64, error) {
	suites, err := s.store.ListSuites(ctx, projectID)
	if err != nil {
		return 0, err
	}
	want := strings.Join(domain.SuitePath(path), " / ")
	paths := domain.SuitePaths(suites)
	for _, suite := range suites {
		if !suite.Archived && strings.EqualFold(paths[suite.ID], want) {
			return suite.ID, nil
		}
	}
	return 0, domain.ErrNotFound
}
