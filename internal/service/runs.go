package service

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/store"
)

var (
	// ErrExecutionClosed impede alterar resultados de uma execução encerrada.
	ErrExecutionClosed = errors.New("execução encerrada não pode ser alterada")
	// ErrRunEmpty evita abrir execução sem nenhum caso.
	ErrRunEmpty = errors.New("a run precisa de ao menos um caso")
	// ErrNoFileStorage aparece se a instalação subir sem diretório de anexos.
	ErrNoFileStorage = errors.New("armazenamento de anexos não configurado")
)

// RunInput são os campos do formulário da run.
type RunInput struct {
	Name        string
	Description string
	Environment string
	Build       string
}

func (s *Services) ListRuns(ctx context.Context, actor domain.User, projectID int64, includeArchived bool) ([]domain.Run, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListRuns(ctx, projectID, includeArchived)
}

// GetRun devolve a run com seus casos e execuções.
func (s *Services) GetRun(ctx context.Context, actor domain.User, runID int64) (domain.Run, []domain.RunCase, []domain.Execution, domain.Access, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return domain.Run{}, nil, nil, domain.Access{}, err
	}

	access, err := s.AccessFor(ctx, actor, run.ProjectID)
	if err != nil {
		return domain.Run{}, nil, nil, domain.Access{}, err
	}
	if !access.CanView() {
		return domain.Run{}, nil, nil, domain.Access{}, domain.ErrForbidden
	}

	cases, err := s.store.ListRunCases(ctx, runID)
	if err != nil {
		return domain.Run{}, nil, nil, domain.Access{}, err
	}

	executions, err := s.store.ListExecutions(ctx, runID)
	if err != nil {
		return domain.Run{}, nil, nil, domain.Access{}, err
	}

	return run, cases, executions, access, nil
}

func (s *Services) CreateRun(ctx context.Context, actor domain.User, projectID int64, in RunInput) (domain.Run, error) {
	if err := s.requireEdit(ctx, actor, projectID); err != nil {
		return domain.Run{}, err
	}

	if err := validateRun(in); err != nil {
		return domain.Run{}, err
	}

	return s.store.CreateRun(ctx, projectID, store.NewRun{
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Environment: strings.TrimSpace(in.Environment),
		Build:       strings.TrimSpace(in.Build),
		CreatedBy:   &actor.ID,
	}, s.now())
}

func (s *Services) UpdateRun(ctx context.Context, actor domain.User, runID int64, in RunInput) (domain.Run, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return domain.Run{}, err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return domain.Run{}, err
	}

	if err := validateRun(in); err != nil {
		return domain.Run{}, err
	}

	return s.store.UpdateRun(ctx, runID, store.NewRun{
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Environment: strings.TrimSpace(in.Environment),
		Build:       strings.TrimSpace(in.Build),
	}, s.now())
}

func (s *Services) SetRunArchived(ctx context.Context, actor domain.User, runID int64, archived bool) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return err
	}

	now := s.now()
	if archived {
		return s.store.SetRunArchived(ctx, runID, &now, now)
	}
	return s.store.SetRunArchived(ctx, runID, nil, now)
}

// DeleteRun apaga a run e, com ela, as execuções: exige arquivar antes e é
// restrito ao Admin do projeto.
func (s *Services) DeleteRun(ctx context.Context, actor domain.User, runID int64) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}

	access, err := s.AccessFor(ctx, actor, run.ProjectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}

	if !run.Archived {
		v := &domain.ValidationError{}
		v.Add("run", "err.archive_first")
		return v
	}

	return s.store.DeleteRun(ctx, runID)
}

// AddCaseToRun inclui um caso fixando a versão pronta.
func (s *Services) AddCaseToRun(ctx context.Context, actor domain.User, runID, caseID, versionID int64) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return err
	}

	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return err
	}
	if testCase.ProjectID != run.ProjectID {
		return domain.ErrForbidden
	}

	version, err := s.planVersion(ctx, caseID, versionID)
	if err != nil {
		return err
	}
	if version.Status == domain.StatusDraft {
		return ErrCaseNotReady
	}

	return s.store.AddRunCase(ctx, runID, caseID, version.ID)
}

// AddPlanToRun copia todos os casos de um plano, com as versões que o plano
// fixou.
func (s *Services) AddPlanToRun(ctx context.Context, actor domain.User, runID, planID int64) (int, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return 0, err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return 0, err
	}

	plan, err := s.store.GetTestPlan(ctx, planID)
	if err != nil {
		return 0, err
	}
	if plan.ProjectID != run.ProjectID {
		return 0, domain.ErrForbidden
	}

	items, err := s.store.ListPlanItems(ctx, planID)
	if err != nil {
		return 0, err
	}

	added := 0
	for _, item := range items {
		// Casos arquivados ficam de fora do ciclo novo.
		if item.Archived {
			continue
		}
		if err := s.store.AddRunCase(ctx, runID, item.CaseID, item.VersionID); err != nil {
			return added, err
		}
		added++
	}

	return added, nil
}

// AddSuiteToRun inclui todos os casos prontos de uma suíte.
func (s *Services) AddSuiteToRun(ctx context.Context, actor domain.User, runID, suiteID int64) (int, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return 0, err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return 0, err
	}

	suite, err := s.store.GetSuite(ctx, suiteID)
	if err != nil {
		return 0, err
	}
	if suite.ProjectID != run.ProjectID {
		return 0, domain.ErrForbidden
	}

	cases, err := s.store.ListCases(ctx, run.ProjectID, domain.CaseFilter{
		SuiteID: suiteID,
		Status:  domain.StatusReady,
	})
	if err != nil {
		return 0, err
	}

	added := 0
	for _, summary := range cases {
		if err := s.store.AddRunCase(ctx, runID, summary.Case.ID, summary.Version.ID); err != nil {
			return added, err
		}
		added++
	}

	return added, nil
}

func (s *Services) RemoveCaseFromRun(ctx context.Context, actor domain.User, runID, caseID int64) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return err
	}
	return s.store.RemoveRunCase(ctx, runID, caseID)
}

// ReadyCasesForRun lista os casos prontos que ainda não estão na run.
func (s *Services) ReadyCasesForRun(ctx context.Context, actor domain.User, runID int64) ([]domain.CaseSummary, error) {
	run, runCases, _, _, err := s.GetRun(ctx, actor, runID)
	if err != nil {
		return nil, err
	}

	inRun := make(map[int64]bool, len(runCases))
	for _, runCase := range runCases {
		inRun[runCase.CaseID] = true
	}

	cases, err := s.store.ListCases(ctx, run.ProjectID, domain.CaseFilter{Status: domain.StatusReady})
	if err != nil {
		return nil, err
	}

	available := make([]domain.CaseSummary, 0, len(cases))
	for _, summary := range cases {
		if !inRun[summary.Case.ID] {
			available = append(available, summary)
		}
	}

	return available, nil
}

// StartExecution abre uma execução numerada com todos os casos da run.
func (s *Services) StartExecution(ctx context.Context, actor domain.User, runID int64) (domain.Execution, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return domain.Execution{}, err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return domain.Execution{}, err
	}

	if run.CaseCount == 0 {
		return domain.Execution{}, ErrRunEmpty
	}

	return s.store.CreateExecution(ctx, runID, &actor.ID, s.now())
}

// GetExecution devolve a execução com seus resultados, já validando o acesso.
func (s *Services) GetExecution(ctx context.Context, actor domain.User, executionID int64) (domain.Execution, domain.Run, []domain.Result, domain.Access, error) {
	execution, err := s.store.GetExecution(ctx, executionID)
	if err != nil {
		return domain.Execution{}, domain.Run{}, nil, domain.Access{}, err
	}

	run, err := s.store.GetRun(ctx, execution.RunID)
	if err != nil {
		return domain.Execution{}, domain.Run{}, nil, domain.Access{}, err
	}

	access, err := s.AccessFor(ctx, actor, run.ProjectID)
	if err != nil {
		return domain.Execution{}, domain.Run{}, nil, domain.Access{}, err
	}
	if !access.CanView() {
		return domain.Execution{}, domain.Run{}, nil, domain.Access{}, domain.ErrForbidden
	}

	results, err := s.store.ListResults(ctx, executionID)
	if err != nil {
		return domain.Execution{}, domain.Run{}, nil, domain.Access{}, err
	}

	return execution, run, results, access, nil
}

// GetResultForCase devolve o resultado de um caso dentro da execução, com os
// passos da versão executada e os anexos.
func (s *Services) GetResultForCase(ctx context.Context, actor domain.User, executionID, caseID int64) (domain.Result, domain.CaseVersion, error) {
	execution, _, _, _, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return domain.Result{}, domain.CaseVersion{}, err
	}

	result, err := s.store.GetResultByCase(ctx, execution.ID, caseID)
	if err != nil {
		return domain.Result{}, domain.CaseVersion{}, err
	}

	// A versão executada é a que ficou registrada no resultado.
	version, err := s.store.GetCaseVersion(ctx, result.VersionID)
	if err != nil {
		return domain.Result{}, domain.CaseVersion{}, err
	}

	return result, version, nil
}

// RecordInput é a marcação de um caso na tela de execução.
type RecordInput struct {
	Status  domain.ResultStatus
	Comment string
	Steps   []domain.StepResult
}

// RecordResult grava o resultado de um caso. Execução encerrada não aceita
// alterações.
func (s *Services) RecordResult(ctx context.Context, actor domain.User, executionID, caseID int64, in RecordInput) error {
	_, result, err := s.editableResult(ctx, actor, executionID, caseID)
	if err != nil {
		return err
	}

	if !domain.ValidResultStatus(string(in.Status)) {
		v := &domain.ValidationError{}
		v.Add("status", "err.required")
		return v
	}

	return s.store.RecordResult(ctx, result.ID, in.Status, strings.TrimSpace(in.Comment), in.Steps, &actor.ID, s.now())
}

// AssignResult define quem deve executar o caso. Passar 0 remove a atribuição.
func (s *Services) AssignResult(ctx context.Context, actor domain.User, executionID, caseID, assigneeID int64) error {
	execution, result, err := s.editableResult(ctx, actor, executionID, caseID)
	if err != nil {
		return err
	}

	var assignee *int64
	if assigneeID != 0 {
		run, err := s.store.GetRun(ctx, execution.RunID)
		if err != nil {
			return err
		}

		// Só quem pode executar no projeto recebe casos atribuídos.
		candidate, err := s.store.GetUser(ctx, assigneeID)
		if err != nil {
			return err
		}
		access, err := s.AccessFor(ctx, candidate, run.ProjectID)
		if err != nil {
			return err
		}
		if !access.CanEdit() {
			v := &domain.ValidationError{}
			v.Add("assignee_id", "err.not_project_member")
			return v
		}

		assignee = &assigneeID
	}

	return s.store.AssignResult(ctx, result.ID, assignee, s.now())
}

// CloseExecution encerra a execução, deixando os resultados somente leitura.
func (s *Services) CloseExecution(ctx context.Context, actor domain.User, executionID int64) error {
	execution, run, _, _, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return err
	}
	if !execution.Open() {
		return ErrExecutionClosed
	}

	if err := s.store.CloseExecution(ctx, executionID, s.now()); err != nil {
		return err
	}

	// Avisa os sistemas externos com o resultado consolidado.
	progress, err := s.store.ExecutionProgress(ctx, executionID)
	if err != nil {
		return err
	}
	s.notify(run.ProjectID, domain.EventExecutionClosed, map[string]any{
		"execution_id": executionID,
		"run":          run.Name,
		"number":       execution.Number,
		"environment":  run.Environment,
		"build":        run.Build,
		"total":        progress.Total,
		"passed":       progress.Passed,
		"failed":       progress.Failed,
		"blocked":      progress.Blocked,
		"skipped":      progress.Skipped,
		"pass_rate":    progress.PassRate(),
	})

	return nil
}

// AttachToResult guarda um anexo do resultado (print, vídeo, log).
func (s *Services) AttachToResult(ctx context.Context, actor domain.User, executionID, caseID int64, r io.Reader, filename, mime string) (domain.Attachment, error) {
	_, result, err := s.editableResult(ctx, actor, executionID, caseID)
	if err != nil {
		return domain.Attachment{}, err
	}

	if s.files == nil {
		return domain.Attachment{}, ErrNoFileStorage
	}

	key, size, err := s.files.Save(r, filename)
	if err != nil {
		if errors.Is(err, files.ErrTooLarge) {
			v := &domain.ValidationError{}
			v.Add("attachment", "err.attachment_too_large")
			return domain.Attachment{}, v
		}
		return domain.Attachment{}, err
	}

	attachment, err := s.store.CreateAttachment(ctx, domain.Attachment{
		OwnerType:  "result",
		OwnerID:    result.ID,
		Filename:   sanitizeFilename(filename),
		Mime:       mime,
		Size:       size,
		StorageKey: key,
		UploadedBy: &actor.ID,
	}, s.now())
	if err != nil {
		// Não deixa arquivo órfão no disco se o banco falhar.
		_ = s.files.Delete(key)
		return domain.Attachment{}, err
	}

	return attachment, nil
}

// OpenAttachment devolve o conteúdo do anexo, validando o acesso ao projeto.
func (s *Services) OpenAttachment(ctx context.Context, actor domain.User, attachmentID int64) (domain.Attachment, io.ReadCloser, error) {
	attachment, err := s.store.GetAttachment(ctx, attachmentID)
	if err != nil {
		return domain.Attachment{}, nil, err
	}

	if err := s.canReachAttachment(ctx, actor, attachment); err != nil {
		return domain.Attachment{}, nil, err
	}

	file, err := s.files.Open(attachment.StorageKey)
	if err != nil {
		return domain.Attachment{}, nil, domain.ErrNotFound
	}

	return attachment, file, nil
}

// DeleteAttachment remove o anexo e o arquivo.
func (s *Services) DeleteAttachment(ctx context.Context, actor domain.User, attachmentID int64) error {
	attachment, err := s.store.GetAttachment(ctx, attachmentID)
	if err != nil {
		return err
	}

	if err := s.canReachAttachment(ctx, actor, attachment); err != nil {
		return err
	}

	if attachment.OwnerType == "result" {
		result, err := s.store.GetResult(ctx, attachment.OwnerID)
		if err != nil {
			return err
		}
		execution, err := s.store.GetExecution(ctx, result.ExecutionID)
		if err != nil {
			return err
		}
		if !execution.Open() {
			return ErrExecutionClosed
		}
	}

	if err := s.store.DeleteAttachment(ctx, attachmentID); err != nil {
		return err
	}
	return s.files.Delete(attachment.StorageKey)
}

// canReachAttachment confirma que o usuário tem acesso ao projeto dono do
// anexo.
func (s *Services) canReachAttachment(ctx context.Context, actor domain.User, attachment domain.Attachment) error {
	projectID, err := s.attachmentProject(ctx, attachment)
	if err != nil {
		return err
	}
	return s.requireView(ctx, actor, projectID)
}

func (s *Services) attachmentProject(ctx context.Context, attachment domain.Attachment) (int64, error) {
	switch attachment.OwnerType {
	case "result":
		result, err := s.store.GetResult(ctx, attachment.OwnerID)
		if err != nil {
			return 0, err
		}
		execution, err := s.store.GetExecution(ctx, result.ExecutionID)
		if err != nil {
			return 0, err
		}
		run, err := s.store.GetRun(ctx, execution.RunID)
		if err != nil {
			return 0, err
		}
		return run.ProjectID, nil
	case "bug":
		bug, err := s.store.GetBug(ctx, attachment.OwnerID)
		if err != nil {
			return 0, err
		}
		return bug.ProjectID, nil
	default:
		return 0, domain.ErrNotFound
	}
}

// editableResult carrega o resultado garantindo permissão de edição e execução
// ainda aberta.
func (s *Services) editableResult(ctx context.Context, actor domain.User, executionID, caseID int64) (domain.Execution, domain.Result, error) {
	execution, run, _, _, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return domain.Execution{}, domain.Result{}, err
	}
	if err := s.requireEdit(ctx, actor, run.ProjectID); err != nil {
		return domain.Execution{}, domain.Result{}, err
	}
	if !execution.Open() {
		return domain.Execution{}, domain.Result{}, ErrExecutionClosed
	}

	result, err := s.store.GetResultByCase(ctx, executionID, caseID)
	if err != nil {
		return domain.Execution{}, domain.Result{}, err
	}

	return execution, result, nil
}

func validateRun(in RunInput) error {
	v := &domain.ValidationError{}
	if strings.TrimSpace(in.Name) == "" {
		v.Add("name", "err.required")
	}
	return v.OrNil()
}

// sanitizeFilename guarda um nome legível, sem caminho.
func sanitizeFilename(filename string) string {
	name := filename
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "anexo"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	return name
}
