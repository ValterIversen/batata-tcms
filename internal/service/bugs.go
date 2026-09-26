package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// BugInput são os campos do formulário de bug.
type BugInput struct {
	Title        string
	Description  string
	Steps        string
	Actual       string
	Expected     string
	Severity     domain.Severity
	Status       domain.BugStatus
	Environment  string
	ExternalLink string
	AssigneeID   int64

	// Ligações opcionais, informadas ao abrir o bug a partir de uma execução.
	CaseID      int64
	ExecutionID int64
}

func (in BugInput) validate() error {
	v := &domain.ValidationError{}

	if strings.TrimSpace(in.Title) == "" {
		v.Add("title", "err.required")
	}
	if !domain.ValidSeverity(string(in.Severity)) {
		v.Add("severity", "err.required")
	}
	if !domain.ValidBugStatus(string(in.Status)) {
		v.Add("status", "err.required")
	}
	if link := strings.TrimSpace(in.ExternalLink); link != "" && !validExternalLink(link) {
		v.Add("external_link", "err.link")
	}

	return v.OrNil()
}

// validExternalLink aceita apenas http e https, para o link não virar um vetor
// de javascript: na tela.
func validExternalLink(link string) bool {
	lower := strings.ToLower(link)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func (s *Services) ListBugs(ctx context.Context, actor domain.User, projectID int64, filter domain.BugFilter) ([]domain.Bug, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListBugs(ctx, projectID, filter)
}

// GetBug devolve o bug validando o acesso ao projeto dele.
func (s *Services) GetBug(ctx context.Context, actor domain.User, bugID int64) (domain.Bug, domain.Access, error) {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return domain.Bug{}, domain.Access{}, err
	}

	access, err := s.AccessFor(ctx, actor, bug.ProjectID)
	if err != nil {
		return domain.Bug{}, domain.Access{}, err
	}
	if !access.CanView() {
		return domain.Bug{}, domain.Access{}, domain.ErrForbidden
	}

	return bug, access, nil
}

// CreateBug abre um bug no projeto. Quando vem de uma execução, as ligações com
// o caso e a execução são validadas.
func (s *Services) CreateBug(ctx context.Context, actor domain.User, projectID int64, in BugInput) (domain.Bug, error) {
	if err := s.requireEdit(ctx, actor, projectID); err != nil {
		return domain.Bug{}, err
	}

	if err := in.validate(); err != nil {
		return domain.Bug{}, err
	}

	newBug, err := s.bugFields(ctx, projectID, in)
	if err != nil {
		return domain.Bug{}, err
	}
	newBug.ReporterID = &actor.ID

	bug, err := s.store.CreateBug(ctx, projectID, newBug, s.now())
	if err != nil {
		return domain.Bug{}, err
	}

	s.notify(projectID, domain.EventBugCreated, map[string]any{
		"bug_id":   bug.ID,
		"seq":      bug.Seq,
		"title":    bug.Title,
		"severity": string(bug.Severity),
		"status":   string(bug.Status),
		"reporter": actor.Name,
	})

	return bug, nil
}

// UpdateBug altera o bug. As ligações com caso e execução não mudam: elas
// registram onde o defeito apareceu.
func (s *Services) UpdateBug(ctx context.Context, actor domain.User, bugID int64, in BugInput) (domain.Bug, error) {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return domain.Bug{}, err
	}
	if err := s.requireEdit(ctx, actor, bug.ProjectID); err != nil {
		return domain.Bug{}, err
	}

	if err := in.validate(); err != nil {
		return domain.Bug{}, err
	}

	fields, err := s.bugFields(ctx, bug.ProjectID, in)
	if err != nil {
		return domain.Bug{}, err
	}

	return s.store.UpdateBug(ctx, bugID, fields, s.now())
}

func (s *Services) DeleteBug(ctx context.Context, actor domain.User, bugID int64) error {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return err
	}

	access, err := s.AccessFor(ctx, actor, bug.ProjectID)
	if err != nil {
		return err
	}
	if !access.CanAdmin() {
		return domain.ErrForbidden
	}

	// Apaga também os arquivos anexados, para não deixar lixo no disco.
	for _, attachment := range bug.Attachments {
		if s.files != nil {
			_ = s.files.Delete(attachment.StorageKey)
		}
	}

	return s.store.DeleteBug(ctx, bugID)
}

// bugFields normaliza a entrada e valida as ligações opcionais.
func (s *Services) bugFields(ctx context.Context, projectID int64, in BugInput) (store.NewBug, error) {
	fields := store.NewBug{
		Title:        strings.TrimSpace(in.Title),
		Description:  strings.TrimSpace(in.Description),
		Steps:        strings.TrimSpace(in.Steps),
		Actual:       strings.TrimSpace(in.Actual),
		Expected:     strings.TrimSpace(in.Expected),
		Severity:     in.Severity,
		Status:       in.Status,
		Environment:  strings.TrimSpace(in.Environment),
		ExternalLink: strings.TrimSpace(in.ExternalLink),
	}

	if in.CaseID != 0 {
		testCase, err := s.store.GetTestCase(ctx, in.CaseID)
		if err != nil {
			return store.NewBug{}, err
		}
		if testCase.ProjectID != projectID {
			return store.NewBug{}, domain.ErrForbidden
		}
		fields.CaseID = &in.CaseID
	}

	if in.ExecutionID != 0 {
		execution, err := s.store.GetExecution(ctx, in.ExecutionID)
		if err != nil {
			return store.NewBug{}, err
		}
		run, err := s.store.GetRun(ctx, execution.RunID)
		if err != nil {
			return store.NewBug{}, err
		}
		if run.ProjectID != projectID {
			return store.NewBug{}, domain.ErrForbidden
		}
		fields.ExecutionID = &in.ExecutionID
	}

	if in.AssigneeID != 0 {
		candidate, err := s.store.GetUser(ctx, in.AssigneeID)
		if err != nil {
			return store.NewBug{}, err
		}
		access, err := s.AccessFor(ctx, candidate, projectID)
		if err != nil {
			return store.NewBug{}, err
		}
		if !access.CanView() {
			v := &domain.ValidationError{}
			v.Add("assignee_id", "err.not_project_member")
			return store.NewBug{}, v
		}
		fields.AssigneeID = &in.AssigneeID
	}

	return fields, nil
}

// BugDraftFromResult monta um bug pré-preenchido a partir de um caso que
// falhou, que é como o QA abre bugs na tela de execução.
func (s *Services) BugDraftFromResult(ctx context.Context, actor domain.User, executionID, caseID int64) (BugInput, domain.Project, error) {
	execution, run, _, access, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return BugInput{}, domain.Project{}, err
	}
	if !access.CanEdit() {
		return BugInput{}, domain.Project{}, domain.ErrForbidden
	}

	project, err := s.store.GetProject(ctx, run.ProjectID)
	if err != nil {
		return BugInput{}, domain.Project{}, err
	}

	result, version, err := s.GetResultForCase(ctx, actor, executionID, caseID)
	if err != nil {
		return BugInput{}, domain.Project{}, err
	}

	in := BugInput{
		Title:       version.Title,
		Severity:    domain.SeverityMedium,
		Status:      domain.BugOpen,
		Environment: run.Environment,
		Expected:    expectedFromSteps(version.Steps),
		Steps:       stepsToText(version.Steps),
		Actual:      result.Comment,
		CaseID:      caseID,
		ExecutionID: execution.ID,
	}

	return in, project, nil
}

// stepsToText transforma os passos do caso em um roteiro numerado, pronto para
// o desenvolvedor reproduzir.
func stepsToText(steps []domain.Step) string {
	var sb strings.Builder
	for i, step := range steps {
		fmt.Fprintf(&sb, "%d. %s\n", i+1, step.Action)
	}
	return strings.TrimRight(sb.String(), "\n")
}

// expectedFromSteps usa o resultado esperado do último passo como esperado do
// bug, que é o desfecho que falhou na maioria dos casos.
func expectedFromSteps(steps []domain.Step) string {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Expected != "" {
			return steps[i].Expected
		}
	}
	return ""
}

// AttachToBug guarda um anexo do bug (print, vídeo, log).
func (s *Services) AttachToBug(ctx context.Context, actor domain.User, bugID int64, r io.Reader, filename, mime string) (domain.Attachment, error) {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return domain.Attachment{}, err
	}
	if err := s.requireEdit(ctx, actor, bug.ProjectID); err != nil {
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
		OwnerType:  "bug",
		OwnerID:    bugID,
		Filename:   sanitizeFilename(filename),
		Mime:       mime,
		Size:       size,
		StorageKey: key,
		UploadedBy: &actor.ID,
	}, s.now())
	if err != nil {
		_ = s.files.Delete(key)
		return domain.Attachment{}, err
	}

	return attachment, nil
}

// BugReport reúne o que o relatório de bugs de uma execução mostra.
type BugReport struct {
	Project   domain.Project
	Run       domain.Run
	Execution domain.Execution
	Bugs      []domain.Bug
	Summary   domain.BugSummary
}

// BugReportFor monta o relatório de bugs de uma execução, que é o documento
// enviado ao time de desenvolvimento.
func (s *Services) BugReportFor(ctx context.Context, actor domain.User, executionID int64) (BugReport, error) {
	execution, run, _, _, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return BugReport{}, err
	}

	project, err := s.store.GetProject(ctx, run.ProjectID)
	if err != nil {
		return BugReport{}, err
	}

	bugs, err := s.store.ListBugsByExecution(ctx, executionID)
	if err != nil {
		return BugReport{}, err
	}

	return BugReport{
		Project:   project,
		Run:       run,
		Execution: execution,
		Bugs:      bugs,
		Summary:   domain.SummarizeBugs(bugs),
	}, nil
}
