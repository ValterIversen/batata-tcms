package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// Store é a porta de acesso ao banco. Ele traduz as structs geradas pelo sqlc
// para os tipos do domínio, de modo que nenhuma camada acima conheça o SQLite.
type Store struct {
	db *sql.DB
	q  *sqlcgen.Queries
}

func New(db *sql.DB) *Store {
	return &Store{db: db, q: sqlcgen.New(db)}
}

func (s *Store) DB() *sql.DB { return s.db }

// inTx roda fn em uma transação, desfeita se ela devolver erro.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := fn(tx); err != nil {
		return translate(err)
	}
	return tx.Commit()
}

// translate converte erros do driver nos erros de domínio equivalentes.
func translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE") {
		return domain.ErrConflict
	}
	return err
}

func toTime(unix int64) time.Time { return time.Unix(unix, 0).UTC() }

func nullTime(v sql.NullInt64) time.Time {
	if !v.Valid {
		return time.Time{}
	}
	return toTime(v.Int64)
}

func boolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func intToBool(v int64) bool { return v != 0 }
