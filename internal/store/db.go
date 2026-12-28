package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open abre o banco SQLite, cria o diretório se necessário e aplica as
// migrations embutidas no binário.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("criar diretório de dados: %w", err)
		}
	}

	// WAL permite leituras concorrentes durante uma escrita; busy_timeout evita
	// erros de "database is locked" sob concorrência. O cache padrão do SQLite
	// (2 MB) obriga a reler o disco a cada tela num projeto grande; com 64 MB e
	// o arquivo mapeado em memória, as leituras ficam na RAM. É um teto: um
	// banco pequeno usa só o que tem.
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)" +
		"&_pragma=cache_size(-65536)&_pragma=mmap_size(268435456)&_pragma=temp_store(MEMORY)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}

	// O SQLite aceita apenas um escritor por vez; limitar as conexões evita
	// contenção desnecessária no driver.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("conectar ao banco: %w", err)
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

func migrate(db *sql.DB) error {
	provider, err := newMigrator(db)
	if err != nil {
		return fmt.Errorf("configurar migrations: %w", err)
	}
	if _, err := provider.Up(context.Background()); err != nil {
		return fmt.Errorf("aplicar migrations: %w", err)
	}
	return nil
}

// newMigrator junta as migrations em SQL com as poucas que só dá para fazer em Go.
func newMigrator(db *sql.DB) (*goose.Provider, error) {
	files, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, db, files, goose.WithGoMigrations(
		goose.NewGoMigration(15, &goose.GoFunc{RunTx: hashSessionIDs}, &goose.GoFunc{RunTx: dropSessions}),
	))
}

// hashSessionIDs troca o identificador de cada sessão aberta pelo resumo dele, que é
// o que o banco passou a guardar. Quem já tinha entrado continua dentro. É em Go
// porque o SQLite não calcula SHA-256.
func hashSessionIDs(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM sessions")
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		sum := sha256.Sum256([]byte(id))
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET id = ? WHERE id = ?", hex.EncodeToString(sum[:]), id); err != nil {
			return err
		}
	}
	return nil
}

// dropSessions desfaz a anterior: do resumo não se volta ao identificador.
func dropSessions(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM sessions")
	return err
}
