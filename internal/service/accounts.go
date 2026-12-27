package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// AccountInput são os campos de uma conta de teste.
type AccountInput struct {
	Name        string
	Login       string
	Password    string
	Environment string
	Notes       string
}

func (in AccountInput) toAccount() (domain.TestAccount, error) {
	account := domain.TestAccount{
		Name:  strings.TrimSpace(in.Name),
		Login: strings.TrimSpace(in.Login),
		// A senha vai como foi digitada: espaço também pode fazer parte dela.
		Password:    in.Password,
		Environment: strings.TrimSpace(in.Environment),
		Notes:       strings.TrimSpace(in.Notes),
	}

	v := &domain.ValidationError{}
	if account.Name == "" {
		v.Add("name", "err.required")
	}
	if account.Login == "" {
		v.Add("login", "err.required")
	}
	return account, v.OrNil()
}

// ListTestAccounts devolve as contas de teste com as senhas. Todos do projeto
// veem: quem confere um cenário precisa conseguir entrar.
func (s *Services) ListTestAccounts(ctx context.Context, actor domain.User, projectID int64) ([]domain.TestAccount, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListTestAccounts(ctx, projectID)
}

func (s *Services) CreateTestAccount(ctx context.Context, actor domain.User, projectID int64, in AccountInput) (domain.TestAccount, error) {
	if err := s.require(ctx, actor, projectID, domain.ManageCases); err != nil {
		return domain.TestAccount{}, err
	}

	account, err := in.toAccount()
	if err != nil {
		return domain.TestAccount{}, err
	}
	account.ProjectID = projectID

	created, err := s.store.CreateTestAccount(ctx, account, s.now())
	return created, accountNameTaken(err)
}

// UpdateTestAccount troca os dados da conta em todos os casos que a usam.
func (s *Services) UpdateTestAccount(ctx context.Context, actor domain.User, projectID, accountID int64, in AccountInput) (domain.TestAccount, error) {
	if err := s.editableAccount(ctx, actor, projectID, accountID); err != nil {
		return domain.TestAccount{}, err
	}

	account, err := in.toAccount()
	if err != nil {
		return domain.TestAccount{}, err
	}
	account.ID = accountID

	updated, err := s.store.UpdateTestAccount(ctx, account, s.now())
	return updated, accountNameTaken(err)
}

// DeleteTestAccount apaga a conta, que some também dos casos que a usam.
func (s *Services) DeleteTestAccount(ctx context.Context, actor domain.User, projectID, accountID int64) error {
	if err := s.editableAccount(ctx, actor, projectID, accountID); err != nil {
		return err
	}
	return s.store.DeleteTestAccount(ctx, accountID)
}

func (s *Services) editableAccount(ctx context.Context, actor domain.User, projectID, accountID int64) error {
	if err := s.require(ctx, actor, projectID, domain.ManageCases); err != nil {
		return err
	}
	account, err := s.store.GetTestAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if account.ProjectID != projectID {
		return domain.ErrNotFound
	}
	return nil
}

// projectAccounts resolve as contas escolhidas em um caso, recusando as de
// outro projeto.
func (s *Services) projectAccounts(ctx context.Context, projectID int64, ids []int64) ([]domain.TestAccount, error) {
	accounts := make([]domain.TestAccount, 0, len(ids))
	if len(ids) == 0 {
		return accounts, nil
	}

	all, err := s.store.ListTestAccounts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, account := range all {
		if slices.Contains(ids, account.ID) {
			accounts = append(accounts, account)
		}
	}
	if len(accounts) < len(slices.Compact(slices.Sorted(slices.Values(ids)))) {
		v := &domain.ValidationError{}
		v.Add("accounts", "err.not_found")
		return nil, v
	}
	return accounts, nil
}

func accountNameTaken(err error) error {
	if errors.Is(err, domain.ErrConflict) {
		v := &domain.ValidationError{}
		v.Add("name", "err.account_name_taken")
		return v
	}
	return err
}
