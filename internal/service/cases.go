package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ErrVersionLocked é devolvido ao tentar editar uma versão que já está pronta
// ou obsoleta.
var ErrVersionLocked = errors.New("apenas versões em rascunho podem ser editadas")

// CaseInput é o conteúdo de uma versão vindo do formulário.
type CaseInput struct {
	Title         string
	Description   string
	Preconditions string
	TestData      string
	Priority      domain.Priority
	TypeID        int64
	Automated     bool
	Tags          string
	Steps         []domain.Step
	// AccountIDs são as contas de teste usadas no caso.
	AccountIDs []int64
}

func (in CaseInput) validate() error {
	v := &domain.ValidationError{}

	if strings.TrimSpace(in.Title) == "" {
		v.Add("title", "err.required")
	}
	if !domain.ValidPriority(string(in.Priority)) {
		v.Add("priority", "err.required")
	}
	if len(domain.CleanSteps(in.Steps)) == 0 {
		v.Add("steps", "err.steps_required")
	}

	return v.OrNil()
}

// caseVersion converte a entrada do formulário no conteúdo da versão.
func (s *Services) caseVersion(ctx context.Context, actor domain.User, projectID int64, in CaseInput, status domain.CaseStatus) (domain.CaseVersion, error) {
	accounts, err := s.projectAccounts(ctx, projectID, in.AccountIDs)
	if err != nil {
		return domain.CaseVersion{}, err
	}

	version := domain.CaseVersion{
		Status:        status,
		Title:         strings.TrimSpace(in.Title),
		Description:   strings.TrimSpace(in.Description),
		Preconditions: strings.TrimSpace(in.Preconditions),
		TestData:      strings.TrimSpace(in.TestData),
		Priority:      in.Priority,
		Automated:     in.Automated,
		Steps:         domain.CleanSteps(in.Steps),
		Tags:          domain.NormalizeTags(in.Tags),
		CreatedBy:     &actor.ID,
		Via:           actor.Via,
		Accounts:      accounts,
	}
	if in.TypeID != 0 {
		typeID := in.TypeID
		version.TypeID = &typeID
	}
	return version, nil
}

// CreateCase cria o caso com a primeira versão em rascunho.
func (s *Services) CreateCase(ctx context.Context, actor domain.User, projectID, suiteID int64, in CaseInput) (domain.TestCase, domain.CaseVersion, error) {
	if err := s.require(ctx, actor, projectID, domain.ManageCases); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	if err := s.activeSuite(ctx, projectID, suiteID); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	if err := in.validate(); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	version, err := s.caseVersion(ctx, actor, projectID, in, domain.StatusDraft)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	return s.store.CreateTestCase(ctx, projectID, suiteID, version, s.now())
}

// UpdateCaseVersion altera uma versão em rascunho. Versões prontas são
// imutáveis: é preciso criar uma nova.
func (s *Services) UpdateCaseVersion(ctx context.Context, actor domain.User, caseID, versionID int64, in CaseInput) (domain.CaseVersion, error) {
	version, testCase, err := s.versionWithCase(ctx, caseID, versionID)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return domain.CaseVersion{}, err
	}

	if !version.Status.Editable() {
		return domain.CaseVersion{}, ErrVersionLocked
	}

	if err := in.validate(); err != nil {
		return domain.CaseVersion{}, err
	}

	content, err := s.caseVersion(ctx, actor, testCase.ProjectID, in, version.Status)
	if err != nil {
		return domain.CaseVersion{}, err
	}

	return s.store.UpdateCaseVersion(ctx, versionID, content, s.now())
}

// MarkVersionReady congela a versão e aposenta a anterior que estava pronta,
// de modo que exista no máximo uma versão pronta corrente.
func (s *Services) MarkVersionReady(ctx context.Context, actor domain.User, caseID, versionID int64) error {
	version, testCase, err := s.versionWithCase(ctx, caseID, versionID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return err
	}
	if version.Status != domain.StatusDraft {
		return ErrVersionLocked
	}

	now := s.now()

	// A versão pronta anterior vira obsoleta, mas continua valendo nos planos
	// e execuções que já a usavam.
	if previous, err := s.store.LatestReadyCaseVersion(ctx, version.CaseID); err == nil {
		if err := s.store.SetCaseVersionStatus(ctx, previous.ID, domain.StatusObsolete, now); err != nil {
			return err
		}
	} else if !errIsNotFound(err) {
		return err
	}

	return s.store.SetCaseVersionStatus(ctx, versionID, domain.StatusReady, now)
}

// ConfirmCaseDocs registra que a versão do caso continua certa depois das
// mudanças no sistema registradas na documentação, e o aviso some.
func (s *Services) ConfirmCaseDocs(ctx context.Context, actor domain.User, caseID, versionID int64) error {
	_, testCase, err := s.versionWithCase(ctx, caseID, versionID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return err
	}
	return s.store.CheckCaseVersionDocs(ctx, versionID, s.now())
}

// NewDraftFrom copia uma versão pronta para um novo rascunho editável. Se já
// existir um rascunho aberto, ele é devolvido em vez de criar outro.
func (s *Services) NewDraftFrom(ctx context.Context, actor domain.User, caseID, versionID int64) (domain.CaseVersion, error) {
	source, testCase, err := s.versionWithCase(ctx, caseID, versionID)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return domain.CaseVersion{}, err
	}

	if draft, err := s.store.DraftCaseVersion(ctx, source.CaseID); err == nil {
		return draft, nil
	} else if !errIsNotFound(err) {
		return domain.CaseVersion{}, err
	}

	copied := source
	copied.Status = domain.StatusDraft
	copied.CreatedBy = &actor.ID
	copied.Via = actor.Via

	return s.store.CreateCaseVersion(ctx, source.CaseID, copied, s.now())
}

// ListCases aplica os filtros da tela de casos de teste.
func (s *Services) ListCases(ctx context.Context, actor domain.User, projectID int64, filter domain.CaseFilter) ([]domain.CaseSummary, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListCases(ctx, projectID, filter)
}

// GetCase devolve o caso, a versão pedida (ou a mais recente) e o histórico.
func (s *Services) GetCase(ctx context.Context, actor domain.User, caseID, versionID int64) (domain.TestCase, domain.CaseVersion, []domain.CaseVersion, error) {
	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, nil, err
	}
	if err := s.requireView(ctx, actor, testCase.ProjectID); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, nil, err
	}

	var version domain.CaseVersion
	if versionID != 0 {
		version, err = s.store.GetCaseVersion(ctx, versionID)
		if err != nil {
			return domain.TestCase{}, domain.CaseVersion{}, nil, err
		}
		// Impede ler a versão de outro caso trocando o id na URL.
		if version.CaseID != caseID {
			return domain.TestCase{}, domain.CaseVersion{}, nil, domain.ErrNotFound
		}
	} else {
		version, err = s.store.LatestCaseVersion(ctx, caseID)
		if err != nil {
			return domain.TestCase{}, domain.CaseVersion{}, nil, err
		}
	}

	history, err := s.store.ListCaseVersions(ctx, caseID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, nil, err
	}

	return testCase, version, history, nil
}

// MoveCase muda o caso de suíte.
func (s *Services) MoveCase(ctx context.Context, actor domain.User, caseID, suiteID int64) error {
	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return err
	}

	if err := s.activeSuite(ctx, testCase.ProjectID, suiteID); err != nil {
		return err
	}

	position, err := s.store.NextCasePosition(ctx, suiteID)
	if err != nil {
		return err
	}

	return s.store.MoveTestCase(ctx, caseID, suiteID, position, s.now())
}

// DuplicateCase cria um caso novo, em rascunho, com o conteúdo de outro.
func (s *Services) DuplicateCase(ctx context.Context, actor domain.User, caseID int64) (domain.TestCase, error) {
	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return domain.TestCase{}, err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return domain.TestCase{}, err
	}

	if err := s.activeSuite(ctx, testCase.ProjectID, testCase.SuiteID); err != nil {
		return domain.TestCase{}, err
	}

	source, err := s.store.LatestCaseVersion(ctx, caseID)
	if err != nil {
		return domain.TestCase{}, err
	}

	copied := source
	copied.Status = domain.StatusDraft
	copied.CreatedBy = &actor.ID
	copied.Via = actor.Via
	copied.Title = source.Title + " (cópia)"

	created, _, err := s.store.CreateTestCase(ctx, testCase.ProjectID, testCase.SuiteID, copied, s.now())
	return created, err
}

// SetCaseArchived arquiva ou restaura o caso.
func (s *Services) SetCaseArchived(ctx context.Context, actor domain.User, caseID int64, archived bool) error {
	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return err
	}
	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageCases); err != nil {
		return err
	}

	now := s.now()
	if archived {
		return s.store.SetTestCaseArchived(ctx, caseID, &now, now)
	}
	if err := s.activeSuite(ctx, testCase.ProjectID, testCase.SuiteID); err != nil {
		return err
	}
	return s.store.SetTestCaseArchived(ctx, caseID, nil, now)
}

// DeleteCase exige que o caso esteja arquivado e é de quem gerencia o projeto.
// Casos já executados não saem: apagá-los mudaria o resultado de
// execuções encerradas.
func (s *Services) DeleteCase(ctx context.Context, actor domain.User, caseID int64) error {
	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return err
	}

	if err := s.require(ctx, actor, testCase.ProjectID, domain.ManageProject); err != nil {
		return err
	}

	if !testCase.Archived {
		v := &domain.ValidationError{}
		v.Add("case", "err.archive_first")
		return v
	}

	executed, err := s.store.CaseHasResults(ctx, caseID)
	if err != nil {
		return err
	}
	if executed {
		v := &domain.ValidationError{}
		v.Add("case", "err.case_has_results")
		return v
	}

	return s.store.DeleteTestCase(ctx, caseID)
}

// CountCases conta os casos do filtro, para a paginação.
func (s *Services) CountCases(ctx context.Context, actor domain.User, projectID int64, filter domain.CaseFilter) (int, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return 0, err
	}
	return s.store.CountCases(ctx, projectID, filter)
}

// MoveCases, ArchiveCases e MarkCasesReady aplicam a mesma ação a vários casos e
// devolvem quantos mudaram.

func (s *Services) MoveCases(ctx context.Context, actor domain.User, caseIDs []int64, suiteID int64) (int, error) {
	return countDone(caseIDs, func(id int64) (bool, error) {
		return true, s.MoveCase(ctx, actor, id, suiteID)
	})
}

func (s *Services) ArchiveCases(ctx context.Context, actor domain.User, caseIDs []int64) (int, error) {
	return countDone(caseIDs, func(id int64) (bool, error) {
		return true, s.SetCaseArchived(ctx, actor, id, true)
	})
}

// MarkCasesReady pula quem não tem rascunho: já está pronto.
func (s *Services) MarkCasesReady(ctx context.Context, actor domain.User, caseIDs []int64) (int, error) {
	return countDone(caseIDs, func(id int64) (bool, error) {
		draft, err := s.store.DraftCaseVersion(ctx, id)
		if errIsNotFound(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, s.MarkVersionReady(ctx, actor, id, draft.ID)
	})
}

func countDone(ids []int64, action func(id int64) (bool, error)) (int, error) {
	done := 0
	for _, id := range ids {
		changed, err := action(id)
		if err != nil {
			return done, err
		}
		if changed {
			done++
		}
	}
	return done, nil
}

func (s *Services) ListProjectTags(ctx context.Context, actor domain.User, projectID int64) ([]string, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListProjectTags(ctx, projectID)
}

// versionWithCase carrega a versão junto do caso a que ela pertence e recusa
// ids que não combinam, evitando alterar a versão de outro caso pela URL.
func (s *Services) versionWithCase(ctx context.Context, caseID, versionID int64) (domain.CaseVersion, domain.TestCase, error) {
	version, err := s.store.GetCaseVersion(ctx, versionID)
	if err != nil {
		return domain.CaseVersion{}, domain.TestCase{}, err
	}
	if version.CaseID != caseID {
		return domain.CaseVersion{}, domain.TestCase{}, domain.ErrNotFound
	}

	testCase, err := s.store.GetTestCase(ctx, version.CaseID)
	if err != nil {
		return domain.CaseVersion{}, domain.TestCase{}, err
	}

	return version, testCase, nil
}
