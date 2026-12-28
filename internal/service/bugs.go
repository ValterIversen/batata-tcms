package service

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/i18n"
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
	FoundVersion string
	FixedVersion string
	Tags         string
	AssigneeID   int64

	// Note explica a mudança de situação, no histórico.
	Note string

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

// CountBugs conta os bugs do filtro, para a paginação.
func (s *Services) CountBugs(ctx context.Context, actor domain.User, projectID int64, filter domain.BugFilter) (int, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return 0, err
	}
	return s.store.CountBugs(ctx, projectID, filter)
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
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return domain.Bug{}, err
	}
	if !access.Can(domain.CreateBugs) {
		return domain.Bug{}, domain.ErrForbidden
	}

	if err := in.validate(); err != nil {
		return domain.Bug{}, err
	}
	// Quem só registra não decide a situação: o bug nasce aberto.
	if in.Status != domain.BugOpen && !access.Can(domain.ManageBugs) {
		return domain.Bug{}, domain.ErrForbidden
	}

	newBug, err := s.bugFields(ctx, projectID, in)
	if err != nil {
		return domain.Bug{}, err
	}
	newBug.ReporterID = &actor.ID

	bug, err := s.store.CreateBug(ctx, projectID, newBug, bugChange(actor, in.Note), s.now())
	if err != nil {
		return domain.Bug{}, err
	}

	text := func(p *i18n.Printer) string {
		key := ""
		if project, err := s.store.GetProject(ctx, projectID); err == nil {
			key = domain.BugKey(project.Key, bug.Seq)
		}
		return p.T("notify.bug_created", key, p.T("severity."+string(bug.Severity)), bug.Title, actor.Name)
	}
	path := fmt.Sprintf("/projects/%d/bugs/%d", projectID, bug.ID)
	s.notify(projectID, domain.EventBugCreated, text, path, map[string]any{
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
	if err := s.requireBugUpdate(ctx, actor, bug, in); err != nil {
		return domain.Bug{}, err
	}

	if err := in.validate(); err != nil {
		return domain.Bug{}, err
	}

	fields, err := s.bugFields(ctx, bug.ProjectID, in)
	if err != nil {
		return domain.Bug{}, err
	}

	return s.store.UpdateBug(ctx, bugID, fields, bugChange(actor, in.Note), s.now())
}

// requireBugUpdate deixa quem gerencia bugs mudar qualquer campo. Quem registrou o
// bug muda o que escreveu, e quem é responsável por ele muda a situação, com a
// versão da correção e a observação, só para onde BugMoves permite.
func (s *Services) requireBugUpdate(ctx context.Context, actor domain.User, bug domain.Bug, in BugInput) error {
	access, err := s.AccessFor(ctx, actor, bug.ProjectID)
	if err != nil {
		return err
	}
	if access.Can(domain.ManageBugs) {
		return nil
	}

	onlyStatus := InputFromBug(bug)
	onlyStatus.Status, onlyStatus.FixedVersion, onlyStatus.Note = in.Status, in.FixedVersion, in.Note
	moved := in.Status != bug.Status
	if moved && !slices.Contains(access.BugMoves(bug, actor.ID), in.Status) {
		return domain.ErrForbidden
	}
	if (in != onlyStatus || !moved) && !access.CanEditBug(bug, actor.ID) {
		return domain.ErrForbidden
	}
	return nil
}

// editableBug carrega o bug conferindo se a pessoa pode mudar os campos e as
// evidências dele.
func (s *Services) editableBug(ctx context.Context, actor domain.User, bugID int64) (domain.Bug, error) {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return domain.Bug{}, err
	}
	access, err := s.AccessFor(ctx, actor, bug.ProjectID)
	if err != nil {
		return domain.Bug{}, err
	}
	if !access.CanEditBug(bug, actor.ID) {
		return domain.Bug{}, domain.ErrForbidden
	}
	return bug, nil
}

// ChangeBugStatus muda só a situação do bug, que é o dia a dia da correção e do
// reteste. A versão da correção só vale para bugs resolvidos.
func (s *Services) ChangeBugStatus(ctx context.Context, actor domain.User, bugID int64, status domain.BugStatus, fixedVersion, note string) (domain.Bug, error) {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return domain.Bug{}, err
	}

	in := InputFromBug(bug)
	in.Status = status
	in.Note = note
	if strings.TrimSpace(fixedVersion) != "" {
		in.FixedVersion = fixedVersion
	}
	return s.UpdateBug(ctx, actor, bugID, in)
}

// InputFromBug copia o bug para os campos do formulário, para alterar só parte
// deles.
func InputFromBug(bug domain.Bug) BugInput {
	in := BugInput{
		Title:        bug.Title,
		Description:  bug.Description,
		Steps:        bug.Steps,
		Actual:       bug.Actual,
		Expected:     bug.Expected,
		Severity:     bug.Severity,
		Status:       bug.Status,
		Environment:  bug.Environment,
		ExternalLink: bug.ExternalLink,
		FoundVersion: bug.FoundVersion,
		FixedVersion: bug.FixedVersion,
		Tags:         strings.Join(bug.Tags, ", "),
	}
	if bug.AssigneeID != nil {
		in.AssigneeID = *bug.AssigneeID
	}
	return in
}

// BugHistory devolve as mudanças de situação do bug.
func (s *Services) BugHistory(ctx context.Context, actor domain.User, bugID int64) ([]domain.BugEvent, error) {
	if _, _, err := s.GetBug(ctx, actor, bugID); err != nil {
		return nil, err
	}
	return s.store.ListBugEvents(ctx, bugID)
}

// BugFilterOptions são as tags e versões já usadas no projeto, e quantos bugs
// esperam reteste.
type BugFilterOptions struct {
	Tags     []string
	Versions []string
	Retest   int
}

func (s *Services) BugFilterOptions(ctx context.Context, actor domain.User, projectID int64) (BugFilterOptions, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return BugFilterOptions{}, err
	}
	var options BugFilterOptions
	var err error
	if options.Tags, err = s.store.ListProjectBugTags(ctx, projectID); err != nil {
		return BugFilterOptions{}, err
	}
	if options.Versions, err = s.store.ListVersions(ctx, projectID); err != nil {
		return BugFilterOptions{}, err
	}
	options.Retest, err = s.store.CountBugsByStatus(ctx, projectID, domain.BugResolved)
	return options, err
}

// ListVersions lista as versões já usadas no projeto, para sugerir nos
// formulários: "3.2" e "v3.2" viram duas versões nos relatórios.
func (s *Services) ListVersions(ctx context.Context, actor domain.User, projectID int64) ([]string, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListVersions(ctx, projectID)
}

func bugChange(actor domain.User, note string) store.BugChange {
	return store.BugChange{UserID: &actor.ID, Note: strings.TrimSpace(note), Via: actor.Via}
}

func (s *Services) DeleteBug(ctx context.Context, actor domain.User, bugID int64) error {
	bug, err := s.store.GetBug(ctx, bugID)
	if err != nil {
		return err
	}

	if err := s.require(ctx, actor, bug.ProjectID, domain.ManageProject); err != nil {
		return err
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
		FoundVersion: strings.TrimSpace(in.FoundVersion),
		Tags:         domain.NormalizeTags(in.Tags),
	}
	// Um bug ainda aberto não tem versão de correção, mesmo que já tenha tido.
	if in.Status.Fixed() {
		fields.FixedVersion = strings.TrimSpace(in.FixedVersion)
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

// BugAssignees lista quem pode ser responsável por um bug: todos que participam
// do projeto, seja qual for o perfil.
func (s *Services) BugAssignees(ctx context.Context, actor domain.User, projectID int64) ([]domain.Assignee, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListAssignees(ctx, projectID, "")
}

// BugDraftFromResult monta um bug pré-preenchido a partir de um caso que
// falhou, que é como o QA abre bugs na tela de execução.
func (s *Services) BugDraftFromResult(ctx context.Context, actor domain.User, executionID, caseID int64) (BugInput, domain.Project, error) {
	execution, run, _, access, err := s.GetExecution(ctx, actor, executionID)
	if err != nil {
		return BugInput{}, domain.Project{}, err
	}
	if !access.Can(domain.CreateBugs) {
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
		Title:        version.Title,
		Severity:     domain.SeverityMedium,
		Status:       domain.BugOpen,
		Environment:  run.Environment,
		FoundVersion: execution.Build,
		Tags:         strings.Join(version.Tags, ", "),
		Expected:     expectedFromSteps(version.Steps),
		Steps:        stepsToText(version.Steps),
		Actual:       result.Comment,
		CaseID:       caseID,
		ExecutionID:  execution.ID,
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

// AttachToBugByKey guarda um anexo a partir do identificador visível do bug
// (APP-B7), que é o que a API devolve ao criá-lo.
func (s *Services) AttachToBugByKey(ctx context.Context, actor domain.User, projectKey, bugKey string, r io.Reader, filename, mime string) (domain.Attachment, error) {
	_, bug, err := s.BugByKey(ctx, actor, projectKey, bugKey)
	if err != nil {
		return domain.Attachment{}, err
	}
	return s.AttachToBug(ctx, actor, bug.ID, r, filename, mime)
}

// AttachToBug guarda um anexo do bug (print, vídeo, log).
func (s *Services) AttachToBug(ctx context.Context, actor domain.User, bugID int64, r io.Reader, filename, mime string) (domain.Attachment, error) {
	if _, err := s.editableBug(ctx, actor, bugID); err != nil {
		return domain.Attachment{}, err
	}
	return s.saveAttachment(ctx, actor, "bug", bugID, r, filename, mime)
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
