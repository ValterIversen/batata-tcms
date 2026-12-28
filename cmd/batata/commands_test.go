package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/store"
)

func execute(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = runCommand(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestResetPasswordDoesNotCreateDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BATATA_DATA_DIR", dir)

	code, _, stderr := execute("reset-password", "alguem@batata.test")
	if code != 1 || !strings.Contains(stderr, "BATATA_DATA_DIR") {
		t.Fatalf("código %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "batata.db")); !os.IsNotExist(err) {
		t.Fatal("o comando não deveria criar um banco vazio")
	}
}

func TestResetPasswordCommand(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("BATATA_DATA_DIR", dir)

	db, err := store.Open(filepath.Join(dir, "batata.db"))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	defer db.Close()
	svc := service.New(store.New(db))
	if _, err := svc.Setup(ctx, service.SetupInput{
		OrgName: "Batata QA", ColorPrimary: "#2563eb", ColorSecondary: "#0f172a", ColorAccent: "#16a34a",
		Locale: "pt-BR", RootName: "Valter", RootEmail: "root@batata.test", RootPassword: "senha-super-secreta",
	}); err != nil {
		t.Fatalf("Setup: %v", err)
	}

	// A conexão acima segue aberta de propósito: o comando roda com o servidor
	// no ar.
	code, out, stderr := execute("reset-password")
	if code != 0 || !strings.Contains(out, "root@batata.test") || !strings.Contains(out, "Root") {
		t.Fatalf("lista: código %d, saída %q, stderr %q", code, out, stderr)
	}

	code, out, stderr = execute("reset-password", "root@batata.test")
	if code != 0 {
		t.Fatalf("reset: código %d, stderr %q", code, stderr)
	}
	match := regexp.MustCompile(`Senha temporária: (\S+)`).FindStringSubmatch(out)
	if match == nil {
		t.Fatalf("saída sem a senha: %q", out)
	}
	if _, err := svc.Authenticate(ctx, "root@batata.test", match[1], "127.0.0.1"); err != nil {
		t.Fatalf("a senha impressa deveria funcionar: %v", err)
	}

	if code, _, _ := execute("reset-password", "ninguem@batata.test"); code != 1 {
		t.Fatalf("e-mail desconhecido deveria falhar, veio %d", code)
	}
}

func TestUnknownCommand(t *testing.T) {
	if code, _, stderr := execute("apagar-tudo"); code != 2 || !strings.Contains(stderr, "Uso:") {
		t.Fatalf("código %d, stderr %q", code, stderr)
	}
}

// O backup precisa abrir como uma instalação nova: banco e anexos no lugar.
func TestBackupCommand(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("BATATA_DATA_DIR", dir)

	if code, _, stderr := execute("backup", filepath.Join(dir, "x.tar.gz")); code != 1 || !strings.Contains(stderr, "BATATA_DATA_DIR") {
		t.Fatalf("sem banco: código %d, stderr %q", code, stderr)
	}

	db, err := store.Open(filepath.Join(dir, "batata.db"))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	defer db.Close()
	if _, err := service.New(store.New(db)).Setup(ctx, service.SetupInput{
		OrgName: "Batata QA", ColorPrimary: "#2563eb", ColorSecondary: "#0f172a", ColorAccent: "#16a34a",
		Locale: "pt-BR", RootName: "Valter", RootEmail: "root@batata.test", RootPassword: "senha-super-secreta",
	}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	attachment := filepath.Join(dir, "attachments", "ab", "print.png")
	if err := os.MkdirAll(filepath.Dir(attachment), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attachment, []byte("imagem"), 0o640); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "backup.tar.gz")
	if code, _, stderr := execute("backup", target); code != 0 {
		t.Fatalf("código %d, stderr %q", code, stderr)
	}
	if code, _, _ := execute("backup", target); code != 1 {
		t.Error("um backup existente não deveria ser sobrescrito")
	}
	if code, out, _ := execute("backup", "-"); code != 0 || !strings.HasPrefix(out, "\x1f\x8b") {
		t.Error("com \"-\", a saída deveria ser só o arquivo compactado")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "backup-*")); len(left) != 0 {
		t.Errorf("sobraram arquivos temporários: %v", left)
	}

	restored := t.TempDir()
	if out, err := exec.Command("tar", "-xzf", target, "-C", restored).CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, out)
	}
	if content, err := os.ReadFile(filepath.Join(restored, "attachments", "ab", "print.png")); err != nil || string(content) != "imagem" {
		t.Errorf("anexo ausente no backup: %v", err)
	}
	t.Setenv("BATATA_DATA_DIR", restored)
	if code, out, stderr := execute("reset-password"); code != 0 || !strings.Contains(out, "root@batata.test") {
		t.Errorf("o banco restaurado deveria abrir: %q %q", out, stderr)
	}
}

func TestTestEmailCommand(t *testing.T) {
	t.Setenv("BATATA_SMTP_HOST", "")
	if code, _, stderr := execute("test-email", "eu@batata.test"); code != 1 || !strings.Contains(stderr, "BATATA_SMTP_HOST") {
		t.Errorf("sem SMTP: código %d, stderr %q", code, stderr)
	}
	if code, _, stderr := execute("test-email"); code != 2 || !strings.Contains(stderr, "Uso:") {
		t.Errorf("sem destinatário: código %d, stderr %q", code, stderr)
	}

	// Uma porta que acabou de fechar: o erro da conexão precisa aparecer.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	t.Setenv("BATATA_SMTP_HOST", listener.Addr().String())
	t.Setenv("BATATA_SMTP_FROM", "tcms@batata.test")
	if code, _, stderr := execute("test-email", "eu@batata.test"); code != 1 || !strings.Contains(stderr, "conectar ao SMTP") {
		t.Errorf("servidor fora do ar: código %d, stderr %q", code, stderr)
	}
}

// Quem recupera o acesso pelo servidor precisa saber que falta a segunda etapa.
func TestResetPasswordMentionsTheCode(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Setenv("BATATA_DATA_DIR", dir)
	t.Setenv("BATATA_SMTP_HOST", "")

	db, err := store.Open(filepath.Join(dir, "batata.db"))
	if err != nil {
		t.Fatalf("abrir banco: %v", err)
	}
	defer db.Close()
	st := store.New(db)
	root, err := service.New(st).Setup(ctx, service.SetupInput{
		OrgName: "Batata QA", ColorPrimary: "#2563eb", ColorSecondary: "#0f172a", ColorAccent: "#16a34a",
		Locale: "pt-BR", RootName: "Valter", RootEmail: "root@batata.test", RootPassword: "senha-super-secreta",
	})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := st.SetUserTwoFactor(ctx, root.ID, true, time.Now()); err != nil {
		t.Fatal(err)
	}

	if _, out, _ := execute("reset-password", root.Email); strings.Contains(out, "código") {
		t.Errorf("sem SMTP, só a senha é pedida: %q", out)
	}
	t.Setenv("BATATA_SMTP_HOST", "smtp.batata.test")
	if _, out, _ := execute("reset-password", root.Email); !strings.Contains(out, "código enviado por e-mail") {
		t.Errorf("faltou avisar da segunda etapa: %q", out)
	}
}
