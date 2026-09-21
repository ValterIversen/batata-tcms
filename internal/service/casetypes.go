package service

import (
	"context"
	"errors"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ListCaseTypes devolve os tipos cadastrados. Qualquer usuário autenticado
// precisa da lista para preencher os casos; só o Root altera o cadastro.
func (s *Services) ListCaseTypes(ctx context.Context, onlyActive bool) ([]domain.CaseType, error) {
	return s.store.ListCaseTypes(ctx, onlyActive)
}

func (s *Services) GetCaseType(ctx context.Context, id int64) (domain.CaseType, error) {
	return s.store.GetCaseType(ctx, id)
}

func (s *Services) CreateCaseType(ctx context.Context, actor domain.User, name string) (domain.CaseType, error) {
	if !actor.IsRoot {
		return domain.CaseType{}, domain.ErrForbidden
	}

	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return domain.CaseType{}, v
	}

	caseType, err := s.store.CreateCaseType(ctx, name, s.now())
	if errors.Is(err, domain.ErrConflict) {
		v := &domain.ValidationError{}
		v.Add("name", "err.case_type_taken")
		return domain.CaseType{}, v
	}
	return caseType, err
}

// UpdateCaseType renomeia ou (in)ativa o tipo. Tipos inativos somem dos casos
// novos, mas continuam valendo nos existentes.
func (s *Services) UpdateCaseType(ctx context.Context, actor domain.User, id int64, name string, active bool) (domain.CaseType, error) {
	if !actor.IsRoot {
		return domain.CaseType{}, domain.ErrForbidden
	}

	name = strings.TrimSpace(name)
	if name == "" {
		v := &domain.ValidationError{}
		v.Add("name", "err.required")
		return domain.CaseType{}, v
	}

	caseType, err := s.store.UpdateCaseType(ctx, id, name, active, s.now())
	if errors.Is(err, domain.ErrConflict) {
		v := &domain.ValidationError{}
		v.Add("name", "err.case_type_taken")
		return domain.CaseType{}, v
	}
	return caseType, err
}
