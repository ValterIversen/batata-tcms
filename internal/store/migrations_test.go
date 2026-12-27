package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// migratedDB abre um banco novo na última versão e o provider que anda entre elas.
func migratedDB(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	provider, err := newMigrator(db)
	if err != nil {
		t.Fatal(err)
	}
	return db, provider
}

// Quem já usa o Batata atualiza com bugs e execuções no banco: a migração
// precisa completar o que eles não tinham.
func TestBugTrackingMigrationFillsExistingData(t *testing.T) {
	ctx := context.Background()
	db, provider := migratedDB(t)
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

// A documentação refaz a tabela de anexos: as evidências que já existem precisam
// continuar lá, com o mesmo id, porque os bugs apontam para elas.
func TestDocsMigrationKeepsAttachments(t *testing.T) {
	ctx := context.Background()
	db, provider := migratedDB(t)
	if _, err := provider.DownTo(ctx, 8); err != nil {
		t.Fatalf("voltar para a versão 8: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO attachments (id, owner_type, owner_id, filename, size, storage_key, created_at) VALUES
			(3, 'bug', 1, 'tela.png', 10, 'aa/1', 5), (7, 'result', 2, 'log.txt', 20, 'bb/2', 6)`); err != nil {
		t.Fatal(err)
	}

	list := func() (out string) {
		if err := db.QueryRowContext(ctx, `SELECT group_concat(id || ':' || owner_type || ':' || storage_key) FROM attachments`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	const want = "3:bug:aa/1,7:result:bb/2"

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("atualizar: %v", err)
	}
	if got := list(); got != want {
		t.Errorf("depois de atualizar: %s", got)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO attachments (owner_type, owner_id, filename, storage_key, created_at) VALUES ('doc', 1, 'a.png', 'cc/3', 7)`); err != nil {
		t.Errorf("imagem da documentação recusada: %v", err)
	}
	if _, err := provider.DownTo(ctx, 8); err != nil {
		t.Fatalf("desfazer com uma imagem no banco: %v", err)
	}
	if got := list(); got != want {
		t.Errorf("depois de desfazer: %s", got)
	}
}

// As versões já publicadas viram correções de texto: ninguém marcou mudança no
// sistema nelas. Desfazer a migração mantém as versões.
func TestDocChangesMigrationKeepsVersions(t *testing.T) {
	ctx := context.Background()
	db, provider := migratedDB(t)
	if _, err := provider.DownTo(ctx, 9); err != nil {
		t.Fatalf("voltar para a versão 9: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO projects (id, key, name, created_at, updated_at) VALUES (1, 'APP', 'Aplicativo', 1, 1);
		INSERT INTO doc_pages (id, project_id, title, body, version, created_at, updated_at) VALUES (1, 1, 'Cupom', 'RN-01 x', 1, 1, 1);
		INSERT INTO doc_versions (page_id, number, title, body, note, created_at) VALUES (1, 1, 'Cupom', 'RN-01 x', 'Primeira', 1);
	`); err != nil {
		t.Fatalf("dados da versão 9: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("atualizar: %v", err)
	}
	var behavior int
	var systemVersion, note string
	if err := db.QueryRowContext(ctx, `SELECT behavior, system_version, note FROM doc_versions WHERE page_id = 1`).Scan(&behavior, &systemVersion, &note); err != nil || behavior != 0 || systemVersion != "" || note != "Primeira" {
		t.Errorf("versão depois de atualizar: %d %q %q (%v)", behavior, systemVersion, note, err)
	}
	if _, err := provider.DownTo(ctx, 9); err != nil {
		t.Fatalf("desfazer: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT note FROM doc_versions WHERE page_id = 1`).Scan(&note); err != nil || note != "Primeira" {
		t.Errorf("versão depois de desfazer: %q (%v)", note, err)
	}
}

// O registro de tags nasce com as tags que a equipe já usa, sem repetir as que
// aparecem em mais de um lugar, e a partir daí recebe cada tag nova sozinho.
func TestTagRegistryMigrationCollectsUsedTags(t *testing.T) {
	ctx := context.Background()
	db, provider := migratedDB(t)
	if _, err := provider.DownTo(ctx, 10); err != nil {
		t.Fatalf("voltar para a versão 10: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO projects (id, key, name, created_at, updated_at) VALUES (1, 'APP', 'Aplicativo', 1, 1), (2, 'ADM', 'Admin', 1, 1);
		INSERT INTO suites (id, project_id, name, position, created_at, updated_at) VALUES (1, 1, 'Login', 0, 1, 1);
		INSERT INTO test_cases (id, project_id, suite_id, seq, created_at, updated_at) VALUES (1, 1, 1, 1, 1, 1);
		INSERT INTO case_versions (id, case_id, version, status, title, priority, created_at, updated_at) VALUES
			(1, 1, 1, 'ready', 'Entrar', 'high', 1, 1);
		INSERT INTO case_tags (version_id, tag) VALUES (1, 'login'), (1, 'smoke');
		INSERT INTO bugs (id, project_id, seq, title, severity, status, created_at, updated_at) VALUES
			(1, 1, 1, 'Erro 500', 'high', 'open', 1, 1), (2, 2, 1, 'Outro projeto', 'low', 'open', 1, 1);
		INSERT INTO bug_tags (bug_id, tag) VALUES (1, 'login'), (2, 'login');
		INSERT INTO doc_pages (id, project_id, title, created_at, updated_at) VALUES (1, 1, 'Cupom', 1, 1);
		INSERT INTO doc_tags (page_id, tag) VALUES (1, 'cupom');
	`); err != nil {
		t.Fatalf("dados da versão 10: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("atualizar: %v", err)
	}

	registry := func() string {
		t.Helper()
		var got sql.NullString
		if err := db.QueryRowContext(ctx, `SELECT group_concat(project_id || ':' || name) FROM (SELECT * FROM tags ORDER BY project_id, name)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got.String
	}
	if got := registry(); got != "1:cupom,1:login,1:smoke,2:login" {
		t.Errorf("registro depois da migração: %q", got)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO case_tags (version_id, tag) VALUES (1, 'checkout');
		INSERT INTO bug_tags (bug_id, tag) VALUES (2, 'painel');
		INSERT INTO doc_tags (page_id, tag) VALUES (1, 'login');
	`); err != nil {
		t.Fatal(err)
	}
	if got := registry(); got != "1:checkout,1:cupom,1:login,1:smoke,2:login,2:painel" {
		t.Errorf("registro depois de tags novas: %q", got)
	}
}

// Quem já usa o Batata tem Admin, Membro e Leitor no banco: cada um vira o perfil
// mais parecido com o que a pessoa podia fazer. Desfazer devolve os papéis.
func TestProfilesMigrationConvertsRoles(t *testing.T) {
	ctx := context.Background()

	// upgrade cria uma organização na versão 12, com os membros dados, e atualiza.
	upgrade := func(locale, members string) (*sql.DB, *goose.Provider) {
		t.Helper()
		db, provider := migratedDB(t)
		if _, err := provider.DownTo(ctx, 12); err != nil {
			t.Fatalf("voltar para a versão 12: %v", err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO organization (id, name, default_locale, created_at, updated_at) VALUES (1, 'Loja', '`+locale+`', 1, 1);
			INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES
				(1, 'Ana', 'ana@batata.test', 'x', 1, 1), (2, 'Bia', 'bia@batata.test', 'x', 1, 1), (3, 'Caio', 'caio@batata.test', 'x', 1, 1);
			INSERT INTO projects (id, key, name, created_at, updated_at) VALUES (1, 'APP', 'Aplicativo', 1, 1);
			INSERT INTO test_plans (id, project_id, name, created_at, updated_at) VALUES (1, 1, 'Regressivo', 1, 1);
			INSERT INTO project_members (project_id, user_id, role, created_at) VALUES `+members); err != nil {
			t.Fatalf("dados da versão 12: %v", err)
		}
		if _, err := provider.Up(ctx); err != nil {
			t.Fatalf("atualizar: %v", err)
		}
		return db, provider
	}
	check := func(db *sql.DB, query, want string) {
		t.Helper()
		var got string
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: esperado %q, obtido %q (%v)", query, want, got, err)
		}
	}
	const names = `SELECT group_concat(name) FROM (SELECT name FROM profiles ORDER BY id)`

	db, provider := upgrade("pt-BR", `(1, 1, 'admin', 5), (1, 2, 'member', 6), (1, 3, 'viewer', 7)`)
	check(db, names, "Dev,PO,QA,Gestor,Leitor")
	check(db, `SELECT group_concat(line) FROM (
		SELECT m.user_id || ':' || p.name || '@' || m.created_at AS line
		FROM project_members m JOIN profiles p ON p.id = m.profile_id ORDER BY m.user_id)`, "1:Gestor@5,2:QA@6,3:Leitor@7")
	check(db, `SELECT count(*) FROM test_plans WHERE name = 'Regressivo' AND created_by IS NULL`, "1")
	// Quem atualiza recebe os mesmos perfis de uma instalação nova.
	for _, profile := range domain.InitialProfiles("Gestor") {
		check(db, `SELECT permissions FROM profiles WHERE name = '`+profile.Name+`'`, domain.EncodePermissions(profile.Permissions))
	}

	if _, err := provider.DownTo(ctx, 12); err != nil {
		t.Fatalf("desfazer: %v", err)
	}
	check(db, `SELECT group_concat(line) FROM (
		SELECT user_id || ':' || role || '@' || created_at AS line FROM project_members ORDER BY user_id)`, "1:admin@5,2:member@6,3:viewer@7")

	// Em inglês muda o nome do gestor, e sem leitores o quinto perfil não aparece.
	db, _ = upgrade("en", `(1, 1, 'admin', 5)`)
	check(db, names, "Dev,PO,QA,Manager")
}

// Quem atualiza continua entrando só com a senha até ligar a segunda etapa.
func TestTwoFactorMigrationStartsOff(t *testing.T) {
	ctx := context.Background()
	db, provider := migratedDB(t)
	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatalf("voltar para a versão 13: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO organization (id, name, created_at, updated_at) VALUES (1, 'Batata QA', 1, 1);
		INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES (1, 'Ana', 'ana@batata.test', 'x', 1, 1);
	`); err != nil {
		t.Fatalf("dados da versão 13: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	st := New(db)
	if user, err := st.GetUser(ctx, 1); err != nil || user.TwoFactor {
		t.Errorf("a conta não deveria mudar: %+v, %v", user, err)
	}
	if inUse, err := st.TwoFactorInUse(ctx); err != nil || inUse {
		t.Errorf("ninguém ligou ainda: %v, %v", inUse, err)
	}
	if err := st.SetUserTwoFactor(ctx, 1, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if inUse, err := st.TwoFactorInUse(ctx); err != nil || !inUse {
		t.Errorf("uma conta ligada já conta: %v, %v", inUse, err)
	}
}

// Quem estava com o sistema aberto continua dentro depois da atualização, e o banco
// deixa de guardar o que abre a sessão.
func TestSessionMigrationKeepsPeopleIn(t *testing.T) {
	ctx := context.Background()
	db, provider := migratedDB(t)
	if _, err := provider.DownTo(ctx, 14); err != nil {
		t.Fatalf("voltar para a versão 14: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES (1, 'Ana', 'ana@batata.test', 'x', 1, 1);
		INSERT INTO sessions (id, user_id, created_at, expires_at) VALUES ('primeira', 1, 1, 100), ('segunda', 1, 1, 100);
	`); err != nil {
		t.Fatalf("dados da versão 14: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("atualizar: %v", err)
	}

	st := New(db)
	for _, id := range []string{"primeira", "segunda"} {
		sum := sha256.Sum256([]byte(id))
		if user, err := st.SessionUser(ctx, hex.EncodeToString(sum[:]), time.Unix(50, 0)); err != nil || user.ID != 1 {
			t.Errorf("a sessão %q se perdeu: %v", id, err)
		}
		if _, err := st.SessionUser(ctx, id, time.Unix(50, 0)); err == nil {
			t.Errorf("a sessão %q continua legível no banco", id)
		}
	}
}
