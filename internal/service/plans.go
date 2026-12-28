package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store"
)

// ErrCaseNotReady impede que rascunhos entrem em um plano de teste.
var ErrCaseNotReady = errors.New("apenas versões prontas entram em um plano")

func (s *Services) ListTestPlans(ctx context.Context, actor domain.User, projectID int64, onlyActive bool) ([]domain.TestPlan, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListTestPlans(ctx, projectID, onlyActive)
}

// GetTestPlan devolve o plano com seus itens, validando o acesso ao projeto.
func (s *Services) GetTestPlan(ctx context.Context, actor domain.User, planID int64) (domain.TestPlan, []domain.PlanItem, domain.Access, error) {
	plan, err := s.store.GetTestPlan(ctx, planID)
	if err != nil {
		return domain.TestPlan{}, nil, domain.Access{}, err
	}

	access, err := s.AccessFor(ctx, actor, plan.ProjectID)
	if err != nil {
		return domain.TestPlan{}, nil, domain.Access{}, err
	}
	if !access.CanView() {
		return domain.TestPlan{}, nil, domain.Access{}, domain.ErrForbidden
	}

	items, err := s.store.ListPlanItems(ctx, planID)
	if err != nil {
		return domain.TestPlan{}, nil, domain.Access{}, err
	}

	return plan, items, access, nil
}

// editablePlan carrega o plano conferindo se a pessoa pode mudá-lo: qualquer um,
// para quem gerencia planos, ou os próprios, para quem só os cria.
func (s *Services) editablePlan(ctx context.Context, actor domain.User, planID int64) (domain.TestPlan, error) {
	plan, err := s.store.GetTestPlan(ctx, planID)
	if err != nil {
		return domain.TestPlan{}, err
	}
	access, err := s.AccessFor(ctx, actor, plan.ProjectID)
	if err != nil {
		return domain.TestPlan{}, err
	}
	if !access.CanEditPlan(plan, actor.ID) {
		return domain.TestPlan{}, domain.ErrForbidden
	}
	return plan, nil
}

func (s *Services) CreateTestPlan(ctx context.Context, actor domain.User, projectID int64, name, description string) (domain.TestPlan, error) {
	if err := s.require(ctx, actor, projectID, domain.CreatePlans); err != nil {
		return domain.TestPlan{}, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return domain.TestPlan{}, v
	}

	plan, err := s.store.CreateTestPlan(ctx, projectID, name, strings.TrimSpace(description), actor.ID, s.now())
	if errors.Is(err, domain.ErrConflict) {
		v := &domain.ValidationError{}
		v.Add("name", "err.plan_name_taken")
		return domain.TestPlan{}, v
	}
	return plan, err
}

// UpdateTestPlan altera nome, descrição e o estado de ativo.
func (s *Services) UpdateTestPlan(ctx context.Context, actor domain.User, planID int64, name, description string, active bool) (domain.TestPlan, error) {
	if _, err := s.editablePlan(ctx, actor, planID); err != nil {
		return domain.TestPlan{}, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return domain.TestPlan{}, v
	}

	updated, err := s.store.UpdateTestPlan(ctx, planID, name, strings.TrimSpace(description), active, s.now())
	if errors.Is(err, domain.ErrConflict) {
		v := &domain.ValidationError{}
		v.Add("name", "err.plan_name_taken")
		return domain.TestPlan{}, v
	}
	return updated, err
}

// DeleteTestPlan apaga de vez. No dia a dia, basta inativar.
func (s *Services) DeleteTestPlan(ctx context.Context, actor domain.User, planID int64) error {
	plan, err := s.store.GetTestPlan(ctx, planID)
	if err != nil {
		return err
	}

	if err := s.require(ctx, actor, plan.ProjectID, domain.ManageProject); err != nil {
		return err
	}

	return s.store.DeleteTestPlan(ctx, planID)
}

// AddCaseToPlan inclui o caso fixando uma versão. Sem versão informada, usa a
// última pronta.
func (s *Services) AddCaseToPlan(ctx context.Context, actor domain.User, planID, caseID, versionID int64) error {
	plan, err := s.editablePlan(ctx, actor, planID)
	if err != nil {
		return err
	}

	testCase, err := s.store.GetTestCase(ctx, caseID)
	if err != nil {
		return err
	}
	if testCase.ProjectID != plan.ProjectID {
		return domain.ErrForbidden
	}

	version, err := s.planVersion(ctx, caseID, versionID)
	if err != nil {
		return err
	}

	// Rascunhos não entram: o plano precisa apontar para conteúdo congelado.
	if version.Status == domain.StatusDraft {
		return ErrCaseNotReady
	}

	return s.store.AddPlanItem(ctx, planID, caseID, version.ID)
}

// planVersion resolve qual versão usar: a informada ou a última pronta.
func (s *Services) planVersion(ctx context.Context, caseID, versionID int64) (domain.CaseVersion, error) {
	if versionID == 0 {
		version, err := s.store.LatestReadyCaseVersion(ctx, caseID)
		if errIsNotFound(err) {
			return domain.CaseVersion{}, ErrCaseNotReady
		}
		return version, err
	}

	version, err := s.store.GetCaseVersion(ctx, versionID)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	// Impede fixar a versão de outro caso passando o id na mão.
	if version.CaseID != caseID {
		return domain.CaseVersion{}, domain.ErrNotFound
	}
	return version, nil
}

func (s *Services) RemoveCaseFromPlan(ctx context.Context, actor domain.User, planID, caseID int64) error {
	if _, err := s.editablePlan(ctx, actor, planID); err != nil {
		return err
	}
	return s.store.RemovePlanItem(ctx, planID, caseID)
}

// SyncPlanItem atualiza o item para a última versão pronta do caso, usado
// quando o plano ficou preso a uma versão antiga.
func (s *Services) SyncPlanItem(ctx context.Context, actor domain.User, planID, caseID int64) error {
	return s.AddCaseToPlan(ctx, actor, planID, caseID, 0)
}

// maxCaseOptions limita o campo de escolha de um caso. Acima disso a lista deixa
// de ajudar, e a tela orienta a usar o filtro.
const maxCaseOptions = 200

// CaseOptions são os casos oferecidos para entrar em um plano ou em uma run.
type CaseOptions struct {
	Cases []domain.CaseSummary
	// Total conta todos os disponíveis, inclusive os que passaram do limite.
	Total int
}

func (s *Services) caseOptions(ctx context.Context, projectID int64, filter domain.CaseFilter) (CaseOptions, error) {
	filter.OnlyReady = true
	filter.Limit = maxCaseOptions

	cases, err := s.store.ListCases(ctx, projectID, filter)
	if err != nil {
		return CaseOptions{}, err
	}
	// Só conta quando a lista encheu: do contrário, o total é ela mesma.
	total := len(cases)
	if total == maxCaseOptions {
		if total, err = s.store.CountCases(ctx, projectID, filter); err != nil {
			return CaseOptions{}, err
		}
	}
	return CaseOptions{Cases: cases, Total: total}, nil
}

// pinnedCases resolve um filtro nos casos prontos que ele alcança, entrando nas
// subsuítes.
func (s *Services) pinnedCases(ctx context.Context, projectID int64, filter domain.CaseFilter) ([]store.PinnedCase, error) {
	filter.OnlyReady = true
	filter.IncludeSubSuites = true
	filter.IncludeArchived = false

	cases, err := s.store.ListCases(ctx, projectID, filter)
	if err != nil {
		return nil, err
	}
	pinned := make([]store.PinnedCase, 0, len(cases))
	for _, summary := range cases {
		pinned = append(pinned, store.PinnedCase{CaseID: summary.Case.ID, VersionID: summary.Version.ID})
	}
	return pinned, nil
}

// AddCasesToPlan inclui todos os casos prontos que combinam com o filtro e
// devolve quantos entraram.
func (s *Services) AddCasesToPlan(ctx context.Context, actor domain.User, planID int64, filter domain.CaseFilter) (int, error) {
	plan, err := s.editablePlan(ctx, actor, planID)
	if err != nil {
		return 0, err
	}

	filter.ExcludePlanID = planID
	pinned, err := s.pinnedCases(ctx, plan.ProjectID, filter)
	if err != nil {
		return 0, err
	}
	return len(pinned), s.store.AddPlanItems(ctx, planID, pinned)
}

// ReadyCasesForPlan lista os casos do projeto que já têm versão pronta e ainda
// não estão no plano.
func (s *Services) ReadyCasesForPlan(ctx context.Context, actor domain.User, planID int64) (CaseOptions, error) {
	plan, err := s.store.GetTestPlan(ctx, planID)
	if err != nil {
		return CaseOptions{}, err
	}
	if err := s.requireView(ctx, actor, plan.ProjectID); err != nil {
		return CaseOptions{}, err
	}
	return s.caseOptions(ctx, plan.ProjectID, domain.CaseFilter{ExcludePlanID: planID})
}
