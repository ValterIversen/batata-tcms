package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/i18n"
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
	// AssigneeIDs são os responsáveis, entre quem pode executar no projeto.
	AssigneeIDs []int64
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
	if err := s.require(ctx, actor, projectID, domain.RunTests); err != nil {
		return domain.Run{}, err
	}

	if err := validateRun(in); err != nil {
		return domain.Run{}, err
	}
	if err := s.canAssign(ctx, projectID, in.AssigneeIDs...); err != nil {
		return domain.Run{}, err
	}

	run, err := s.store.CreateRun(ctx, projectID, store.NewRun{
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Environment: strings.TrimSpace(in.Environment),
		Build:       strings.TrimSpace(in.Build),
		CreatedBy:   &actor.ID,
	}, s.now())
	if err != nil {
		return domain.Run{}, err
	}
	return run, s.store.SetRunAssignees(ctx, run.ID, in.AssigneeIDs)
}

func (s *Services) UpdateRun(ctx context.Context, actor domain.User, runID int64, in RunInput) (domain.Run, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return domain.Run{}, err
	}
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
		return domain.Run{}, err
	}

	if err := validateRun(in); err != nil {
		return domain.Run{}, err
	}
	if err := s.canAssign(ctx, run.ProjectID, in.AssigneeIDs...); err != nil {
		return domain.Run{}, err
	}

	updated, err := s.store.UpdateRun(ctx, runID, store.NewRun{
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Environment: strings.TrimSpace(in.Environment),
		Build:       strings.TrimSpace(in.Build),
	}, s.now())
	if err != nil {
		return domain.Run{}, err
	}
	return updated, s.store.SetRunAssignees(ctx, runID, in.AssigneeIDs)
}

// CaseAssignees lista quem pode executar casos no projeto.
func (s *Services) CaseAssignees(ctx context.Context, actor domain.User, projectID int64) ([]domain.Assignee, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListAssignees(ctx, projectID, domain.RunTests)
}

// canAssign confere se todos podem executar casos no projeto.
func (s *Services) canAssign(ctx context.Context, projectID int64, userIDs ...int64) error {
	for _, userID := range userIDs {
		candidate, err := s.store.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		access, err := s.AccessFor(ctx, candidate, projectID)
		if err != nil {
			return err
		}
		if !access.Can(domain.RunTests) {
			v := &domain.ValidationError{}
			v.Add("assignee_id", "err.assignee_cannot_run")
			return v
		}
	}
	return nil
}

func (s *Services) SetRunArchived(ctx context.Context, actor domain.User, runID int64, archived bool) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
		return err
	}

	now := s.now()
	if archived {
		return s.store.SetRunArchived(ctx, runID, &now, now)
	}
	return s.store.SetRunArchived(ctx, runID, nil, now)
}

// DeleteRun apaga a run e, com ela, as execuções: exige arquivar antes e é de
// quem gerencia o projeto.
func (s *Services) DeleteRun(ctx context.Context, actor domain.User, runID int64) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}

	if err := s.require(ctx, actor, run.ProjectID, domain.ManageProject); err != nil {
		return err
	}

	if !run.Archived {
		v := &domain.ValidationError{}
		v.Add("run", "err.archive_first")
		return v
	}

	return s.deleteWithFiles(ctx, store.RunAttachments, runID, s.store.DeleteRun)
}

// deleteWithFiles apaga um registro e, depois dele, os anexos que ficariam sem
// dono. A lista é lida antes, porque a exclusão leva os resultados junto.
func (s *Services) deleteWithFiles(ctx context.Context, scope store.AttachmentScope, id int64, remove func(context.Context, int64) error) error {
	attachments, err := s.store.AttachmentsIn(ctx, scope, id)
	if err != nil {
		return err
	}
	if err := remove(ctx, id); err != nil {
		return err
	}
	for _, attachment := range attachments {
		if err := s.store.DeleteAttachment(ctx, attachment.ID); err != nil {
			return err
		}
		if s.files != nil {
			_ = s.files.Delete(attachment.StorageKey)
		}
	}
	return nil
}

// AddCaseToRun inclui um caso fixando a versão pronta.
func (s *Services) AddCaseToRun(ctx context.Context, actor domain.User, runID, caseID, versionID int64) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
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
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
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

	pinned := make([]store.PinnedCase, 0, len(items))
	for _, item := range items {
		// Casos arquivados ficam de fora do ciclo novo.
		if !item.Archived {
			pinned = append(pinned, store.PinnedCase{CaseID: item.CaseID, VersionID: item.VersionID})
		}
	}
	return s.store.AddRunCases(ctx, runID, pinned)
}

// AddCasesToRun inclui todos os casos prontos que combinam com o filtro (suíte e
// subsuítes, tag, prioridade, tipo ou texto) e devolve quantos entraram. Quem já
// está na run mantém a versão que tinha.
func (s *Services) AddCasesToRun(ctx context.Context, actor domain.User, runID int64, filter domain.CaseFilter) (int, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return 0, err
	}
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
		return 0, err
	}

	filter.ExcludeRunID = runID
	pinned, err := s.pinnedCases(ctx, run.ProjectID, filter)
	if err != nil {
		return 0, err
	}
	return s.store.AddRunCases(ctx, runID, pinned)
}

func (s *Services) RemoveCaseFromRun(ctx context.Context, actor domain.User, runID, caseID int64) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
		return err
	}
	return s.store.RemoveRunCase(ctx, runID, caseID)
}

// ReadyCasesForRun lista os casos prontos que ainda não estão na run.
func (s *Services) ReadyCasesForRun(ctx context.Context, actor domain.User, runID int64) (CaseOptions, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return CaseOptions{}, err
	}
	if err := s.requireView(ctx, actor, run.ProjectID); err != nil {
		return CaseOptions{}, err
	}
	return s.caseOptions(ctx, run.ProjectID, domain.CaseFilter{ExcludeRunID: runID})
}

// StartExecution abre uma execução numerada com todos os casos da run. Sem
// versão informada, vale a da run.
func (s *Services) StartExecution(ctx context.Context, actor domain.User, runID int64, build string) (domain.Execution, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return domain.Execution{}, err
	}
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
		return domain.Execution{}, err
	}

	if run.CaseCount == 0 {
		return domain.Execution{}, ErrRunEmpty
	}

	if build = strings.TrimSpace(build); build == "" {
		build = run.Build
	}

	return s.store.CreateExecution(ctx, runID, build, &actor.ID, s.now())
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
	for _, step := range in.Steps {
		if !domain.ValidResultStatus(string(step.Status)) {
			v := &domain.ValidationError{}
			v.Add("steps", "err.required")
			return v
		}
	}

	return s.store.RecordResult(ctx, result.ID, in.Status, strings.TrimSpace(in.Comment), in.Steps, &actor.ID, actor.Via, s.now())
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
		if err := s.canAssign(ctx, run.ProjectID, assigneeID); err != nil {
			return err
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
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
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
	text := func(p *i18n.Printer) string {
		return p.T("notify.execution_closed", run.Name, execution.Number, progress.PassRate(),
			progress.Passed, progress.Failed, progress.Blocked, progress.Skipped)
	}
	path := fmt.Sprintf("/projects/%d/runs/%d/executions/%d/summary", run.ProjectID, run.ID, executionID)
	s.notify(run.ProjectID, domain.EventExecutionClosed, text, path, map[string]any{
		"execution_id": executionID,
		"run":          run.Name,
		"number":       execution.Number,
		"environment":  run.Environment,
		"build":        execution.Build,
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

	return s.saveAttachment(ctx, actor, "result", result.ID, r, filename, mime)
}

// saveAttachment grava o arquivo e o registro dele. Quem chama já conferiu a
// permissão.
func (s *Services) saveAttachment(ctx context.Context, actor domain.User, ownerType string, ownerID int64, r io.Reader, filename, mime string) (domain.Attachment, error) {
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
		OwnerType:  ownerType,
		OwnerID:    ownerID,
		Filename:   sanitizeFilename(filename),
		Mime:       domain.AttachmentMime(filename, mime),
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
func (s *Services) OpenAttachment(ctx context.Context, actor domain.User, attachmentID int64) (domain.Attachment, io.ReadSeekCloser, error) {
	attachment, err := s.store.GetAttachment(ctx, attachmentID)
	if err != nil {
		return domain.Attachment{}, nil, err
	}

	projectID, err := s.attachmentProject(ctx, attachment)
	if err != nil {
		return domain.Attachment{}, nil, err
	}
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return domain.Attachment{}, nil, err
	}

	file, err := s.files.Open(attachment.StorageKey)
	if err != nil {
		return domain.Attachment{}, nil, domain.ErrNotFound
	}

	return attachment, file, nil
}

// DeleteAttachment remove o anexo e o arquivo. Apaga quem poderia ter anexado.
func (s *Services) DeleteAttachment(ctx context.Context, actor domain.User, attachmentID int64) error {
	attachment, err := s.store.GetAttachment(ctx, attachmentID)
	if err != nil {
		return err
	}

	switch attachment.OwnerType {
	case "result":
		result, err := s.store.GetResult(ctx, attachment.OwnerID)
		if err != nil {
			return err
		}
		if _, _, err := s.editableResult(ctx, actor, result.ExecutionID, result.CaseID); err != nil {
			return err
		}
	case "bug":
		if _, err := s.editableBug(ctx, actor, attachment.OwnerID); err != nil {
			return err
		}
	default:
		projectID, err := s.attachmentProject(ctx, attachment)
		if err != nil {
			return err
		}
		if err := s.require(ctx, actor, projectID, domain.WriteDocs); err != nil {
			return err
		}
	}

	if err := s.store.DeleteAttachment(ctx, attachmentID); err != nil {
		return err
	}
	return s.files.Delete(attachment.StorageKey)
}

// attachmentProject diz de que projeto é o anexo, que é quem define o acesso.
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
	case "doc":
		return attachment.OwnerID, nil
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
	if err := s.require(ctx, actor, run.ProjectID, domain.RunTests); err != nil {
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
