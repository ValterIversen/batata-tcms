package store

import (
	"context"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// ListTestAccounts devolve as contas do projeto com a contagem de casos que
// usam cada uma.
func (s *Store) ListTestAccounts(ctx context.Context, projectID int64) ([]domain.TestAccount, error) {
	rows, err := s.q.ListTestAccounts(ctx, projectID)
	if err != nil {
		return nil, translate(err)
	}
	accounts := make([]domain.TestAccount, 0, len(rows))
	for _, row := range rows {
		account := accountFromRow(sqlcgen.TestAccount{
			ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, Login: row.Login, Password: row.Password,
			Environment: row.Environment, Notes: row.Notes, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		account.CaseCount = int(row.CaseCount)
		accounts = append(accounts, account)
	}
	return accounts, nil
}

func (s *Store) GetTestAccount(ctx context.Context, id int64) (domain.TestAccount, error) {
	row, err := s.q.GetTestAccount(ctx, id)
	if err != nil {
		return domain.TestAccount{}, translate(err)
	}
	return accountFromRow(row), nil
}

func (s *Store) CreateTestAccount(ctx context.Context, account domain.TestAccount, now time.Time) (domain.TestAccount, error) {
	row, err := s.q.CreateTestAccount(ctx, sqlcgen.CreateTestAccountParams{
		ProjectID:   account.ProjectID,
		Name:        account.Name,
		Login:       account.Login,
		Password:    account.Password,
		Environment: account.Environment,
		Notes:       account.Notes,
		CreatedAt:   now.Unix(),
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.TestAccount{}, translate(err)
	}
	return accountFromRow(row), nil
}

func (s *Store) UpdateTestAccount(ctx context.Context, account domain.TestAccount, now time.Time) (domain.TestAccount, error) {
	row, err := s.q.UpdateTestAccount(ctx, sqlcgen.UpdateTestAccountParams{
		ID:          account.ID,
		Name:        account.Name,
		Login:       account.Login,
		Password:    account.Password,
		Environment: account.Environment,
		Notes:       account.Notes,
		UpdatedAt:   now.Unix(),
	})
	if err != nil {
		return domain.TestAccount{}, translate(err)
	}
	return accountFromRow(row), nil
}

func (s *Store) DeleteTestAccount(ctx context.Context, id int64) error {
	return translate(s.q.DeleteTestAccount(ctx, id))
}

func accountFromRow(row sqlcgen.TestAccount) domain.TestAccount {
	return domain.TestAccount{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		Name:        row.Name,
		Login:       row.Login,
		Password:    row.Password,
		Environment: row.Environment,
		Notes:       row.Notes,
		CreatedAt:   toTime(row.CreatedAt),
		UpdatedAt:   toTime(row.UpdatedAt),
	}
}
