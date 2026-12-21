package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

// Quem já usa o Batata atualiza com bugs e execuções no banco: a migração
// precisa completar o que eles não tinham.
func TestBugTrackingMigrationFillsExistingData(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	migrations, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 7); err != nil {
		t.Fatalf("voltar para a versão 7: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES (1, 'Ana', 'ana@batata.test', 'x', 1, 1);
		INSERT INTO projects (id, key, name, created_at, updated_at) VALUES (1, 'APP', 'Aplicativo', 1, 1);
		INSERT INTO suites (id, project_id, name, position, created_at, updated_at) VALUES (1, 1, 'Login', 0, 1, 1);
		INSERT INTO test_cases (id, project_id, suite_id, seq, created_at, updated_at) VALUES (1, 1, 1, 1, 1, 1);
		INSERT INTO case_versions (id, case_id, version, status, title, priority, created_at, updated_at) VALUES
			(1, 1, 1, 'ready', 'Entrar', 'high', 1, 1), (2, 1, 2, 'ready', 'Entrar', 'high', 1, 1);
		INSERT INTO case_tags (version_id, tag) VALUES (1, 'antiga'), (2, 'login');
		INSERT INTO runs (id, project_id, name, build, created_at, updated_at) VALUES (1, 1, 'Sprint 1', '3.2.0', 1, 1);
		INSERT INTO executions (id, run_id, number, status, created_at, updated_at) VALUES (1, 1, 1, 'open', 1, 1);
		INSERT INTO bugs (id, project_id, seq, title, severity, status, case_id, execution_id, reporter_id, created_at, updated_at) VALUES
			(1, 1, 1, 'Erro 500', 'high', 'closed', 1, 1, 1, 10, 90),
			(2, 1, 2, 'Solto', 'low', 'open', NULL, NULL, 1, 20, 20);
	`); err != nil {
		t.Fatalf("dados da versão 7: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("atualizar: %v", err)
	}

	for query, want := range map[string]string{
		`SELECT build FROM executions WHERE id = 1`:                                                                  "3.2.0",
		`SELECT found_version FROM bugs WHERE id = 1`:                                                                "3.2.0",
		`SELECT found_version FROM bugs WHERE id = 2`:                                                                "",
		`SELECT group_concat(tag) FROM bug_tags WHERE bug_id = 1`:                                                    "login",
		`SELECT count(*) FROM bug_tags WHERE bug_id = 2`:                                                             "0",
		`SELECT group_concat(from_status || '>' || to_status || '@' || created_at) FROM bug_events WHERE bug_id = 1`: ">open@10,open>closed@90",
		`SELECT group_concat(from_status || '>' || to_status) FROM bug_events WHERE bug_id = 2`:                      ">open",
	} {
		var got string
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: esperado %q, obtido %q (%v)", query, want, got, err)
		}
	}
}
