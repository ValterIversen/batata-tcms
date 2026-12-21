package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// SuiteTree devolve a árvore de suítes do projeto com a contagem de casos.
func (s *Services) SuiteTree(ctx context.Context, actor domain.User, projectID int64, includeArchived bool) ([]*domain.SuiteNode, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}

	suites, err := s.store.ListSuites(ctx, projectID)
	if err != nil {
		return nil, err
	}

	if !includeArchived {
		suites = slices.DeleteFunc(suites, func(suite domain.Suite) bool { return suite.Archived })
	}

	counts, err := s.store.CaseCountsBySuite(ctx, projectID, includeArchived)
	if err != nil {
		return nil, err
	}

	return domain.BuildSuiteTree(suites, counts), nil
}

// ListSuitesFlat devolve as suítes ativas em lista, na ordem da árvore, para preencher
// campos de seleção.
func (s *Services) ListSuitesFlat(ctx context.Context, actor domain.User, projectID int64) ([]*domain.SuiteNode, error) {
	tree, err := s.SuiteTree(ctx, actor, projectID, false)
	if err != nil {
		return nil, err
	}
	return flattenSuites(tree), nil
}

func flattenSuites(nodes []*domain.SuiteNode) []*domain.SuiteNode {
	flat := []*domain.SuiteNode{}
	for _, node := range nodes {
		flat = append(flat, node)
		flat = append(flat, flattenSuites(node.Children)...)
	}
	return flat
}

func (s *Services) CreateSuite(ctx context.Context, actor domain.User, projectID int64, parentID *int64, name string) (domain.Suite, error) {
	if err := s.requireEdit(ctx, actor, projectID); err != nil {
		return domain.Suite{}, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return domain.Suite{}, v
	}

	// A suíte pai precisa ser do mesmo projeto.
	if parentID != nil {
		parent, err := s.store.GetSuite(ctx, *parentID)
		if err != nil {
			return domain.Suite{}, err
		}
		if parent.ProjectID != projectID {
			return domain.Suite{}, domain.ErrForbidden
		}
		if parent.Archived {
			return domain.Suite{}, errSuiteArchived()
		}
	}

	return s.store.CreateSuite(ctx, projectID, parentID, name, s.now())
}

func (s *Services) RenameSuite(ctx context.Context, actor domain.User, suiteID int64, name string) error {
	suite, err := s.store.GetSuite(ctx, suiteID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, suite.ProjectID); err != nil {
		return err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return v
	}

	return s.store.RenameSuite(ctx, suiteID, name, s.now())
}

// MoveSuite muda a suíte de lugar na árvore, impedindo que ela vá parar dentro
// de si mesma.
func (s *Services) MoveSuite(ctx context.Context, actor domain.User, suiteID int64, parentID *int64) error {
	suite, err := s.store.GetSuite(ctx, suiteID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, suite.ProjectID); err != nil {
		return err
	}

	if parentID != nil {
		parent, err := s.store.GetSuite(ctx, *parentID)
		if err != nil {
			return err
		}
		if parent.ProjectID != suite.ProjectID {
			return domain.ErrForbidden
		}
		if parent.Archived {
			return errSuiteArchived()
		}

		suites, err := s.store.ListSuites(ctx, suite.ProjectID)
		if err != nil {
			return err
		}
		if domain.SuiteDescendants(suites, suiteID)[*parentID] {
			v := &domain.ValidationError{}
			v.Add("parent_id", "err.suite_cycle")
			return v
		}
	}

	position, err := s.store.NextSuitePosition(ctx, suite.ProjectID, parentID)
	if err != nil {
		return err
	}

	return s.store.MoveSuite(ctx, suiteID, parentID, position, s.now())
}

// SetSuiteArchived arquiva ou restaura a suíte com tudo que está dentro dela.
func (s *Services) SetSuiteArchived(ctx context.Context, actor domain.User, suiteID int64, archived bool) error {
	suite, err := s.store.GetSuite(ctx, suiteID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, suite.ProjectID); err != nil {
		return err
	}

	if archived {
		return s.store.ArchiveSuite(ctx, suiteID, s.now())
	}

	// Restaurar só a de dentro a deixaria escondida sob uma suíte arquivada.
	if suite.ParentID != nil {
		parent, err := s.store.GetSuite(ctx, *suite.ParentID)
		if err != nil {
			return err
		}
		if parent.Archived {
			return errSuiteArchived()
		}
	}
	return s.store.RestoreSuite(ctx, suiteID, s.now())
}

// errSuiteArchived avisa que a suíte de destino precisa ser restaurada antes.
func errSuiteArchived() error {
	v := &domain.ValidationError{}
	v.Add("suite_id", "err.suite_archived")
	return v
}

// activeSuite carrega a suíte que vai receber um caso, conferindo o projeto.
func (s *Services) activeSuite(ctx context.Context, projectID, suiteID int64) error {
	suite, err := s.store.GetSuite(ctx, suiteID)
	if err != nil {
		return err
	}
	if suite.ProjectID != projectID {
		return domain.ErrForbidden
	}
	if suite.Archived {
		return errSuiteArchived()
	}
	return nil
}

// DeleteSuite só apaga pastas vazias, para não levar casos junto sem querer.
// Casos arquivados também contam: eles guardam o histórico das execuções.
func (s *Services) DeleteSuite(ctx context.Context, actor domain.User, suiteID int64) error {
	suite, err := s.store.GetSuite(ctx, suiteID)
	if err != nil {
		return err
	}
	if err := s.requireEdit(ctx, actor, suite.ProjectID); err != nil {
		return err
	}

	empty, err := s.store.SuiteIsEmpty(ctx, suiteID)
	if err != nil {
		return err
	}
	if !empty {
		v := &domain.ValidationError{}
		v.Add("suite", "err.suite_not_empty")
		return v
	}

	return s.store.DeleteSuite(ctx, suiteID)
}

// requireView e requireEdit concentram a checagem de acesso ao projeto.
func (s *Services) requireView(ctx context.Context, actor domain.User, projectID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanView() {
		return domain.ErrForbidden
	}
	return nil
}

func (s *Services) requireEdit(ctx context.Context, actor domain.User, projectID int64) error {
	access, err := s.AccessFor(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !access.CanEdit() {
		return domain.ErrForbidden
	}
	return nil
}

// errIsNotFound facilita tratar a ausência de rascunho ou versão pronta.
func errIsNotFound(err error) bool { return errors.Is(err, domain.ErrNotFound) }
