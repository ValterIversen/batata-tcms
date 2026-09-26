package files

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveAndOpen(t *testing.T) {
	storage, err := New(filepath.Join(t.TempDir(), "anexos"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	key, size, err := storage.Save(strings.NewReader("conteúdo do print"), "print da tela.PNG")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if size != int64(len("conteúdo do print")) {
		t.Errorf("tamanho inesperado: %d", size)
	}
	// A extensão é preservada em minúsculas; o nome original, não.
	if filepath.Ext(key) != ".png" {
		t.Errorf("esperada extensão .png, obtida %q", filepath.Ext(key))
	}
	if strings.Contains(key, "print da tela") {
		t.Error("o nome enviado pelo usuário não deveria ir para o disco")
	}

	file, err := storage.Open(key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer file.Close()

	content, _ := io.ReadAll(file)
	if string(content) != "conteúdo do print" {
		t.Errorf("conteúdo lido diferente: %q", content)
	}
}

func TestSaveRejectsOversizedFile(t *testing.T) {
	storage, _ := New(filepath.Join(t.TempDir(), "anexos"))

	big := bytes.Repeat([]byte("a"), MaxSize+10)
	if _, _, err := storage.Save(bytes.NewReader(big), "grande.bin"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("esperado ErrTooLarge, obtido %v", err)
	}
}

func TestOpenRejectsEscapingKey(t *testing.T) {
	root := filepath.Join(t.TempDir(), "anexos")
	storage, _ := New(root)

	// Um arquivo fora do diretório de anexos, que não deve ser alcançável.
	outside := filepath.Join(filepath.Dir(root), "segredo.txt")
	if err := os.WriteFile(outside, []byte("segredo"), 0o600); err != nil {
		t.Fatalf("preparar arquivo: %v", err)
	}

	for _, key := range []string{"../segredo.txt", "..%2Fsegredo.txt", "ab/../../segredo.txt"} {
		if _, err := storage.Open(key); err == nil {
			t.Errorf("a chave %q deveria ser recusada", key)
		}
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	storage, _ := New(filepath.Join(t.TempDir(), "anexos"))

	key, _, err := storage.Save(strings.NewReader("x"), "a.txt")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := storage.Delete(key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Apagar de novo não é erro.
	if err := storage.Delete(key); err != nil {
		t.Fatalf("Delete repetido: %v", err)
	}
}

func TestSafeExt(t *testing.T) {
	cases := map[string]string{
		"print.PNG":           ".png",
		"video.webm":          ".webm",
		"sem-extensao":        "",
		"arquivo.tar.gz":      ".gz",
		"estranho.p!g":        "",
		"longo.extensaolonga": "",
	}

	for filename, want := range cases {
		if got := safeExt(filename); got != want {
			t.Errorf("safeExt(%q) = %q, esperado %q", filename, got, want)
		}
	}
}
