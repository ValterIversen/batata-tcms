// Package files guarda os anexos em disco, ao lado do banco.
package files

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// MaxSize limita cada anexo. Cabe a gravação de alguns minutos de tela.
const MaxSize = 100 << 20 // 100 MiB

// Storage grava os arquivos dentro de um diretório base.
type Storage struct {
	root string
}

func New(root string) (*Storage, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("criar diretório de anexos: %w", err)
	}
	return &Storage{root: root}, nil
}

// Save escreve o conteúdo e devolve a chave de armazenamento e o tamanho. A
// chave é aleatória, então o nome enviado pelo usuário nunca toca o disco.
func (s *Storage) Save(r io.Reader, filename string) (string, int64, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", 0, fmt.Errorf("gerar nome do arquivo: %w", err)
	}

	name := hex.EncodeToString(buf) + safeExt(filename)
	// Duas letras de prefixo espalham os arquivos em subpastas, para não deixar
	// um diretório gigante.
	key := filepath.Join(name[:2], name)

	full := filepath.Join(s.root, key)
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return "", 0, fmt.Errorf("criar subdiretório: %w", err)
	}

	file, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", 0, fmt.Errorf("criar arquivo: %w", err)
	}
	defer file.Close()

	size, err := io.Copy(file, io.LimitReader(r, MaxSize+1))
	if err != nil {
		os.Remove(full)
		return "", 0, fmt.Errorf("gravar arquivo: %w", err)
	}
	if size > MaxSize {
		os.Remove(full)
		return "", 0, ErrTooLarge
	}

	return key, size, nil
}

// Open abre o arquivo para leitura. A chave é validada para impedir que um
// valor manipulado escape do diretório base.
func (s *Storage) Open(key string) (*os.File, error) {
	path, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (s *Storage) Delete(key string) error {
	path, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Storage) resolve(key string) (string, error) {
	clean := filepath.Clean("/" + key)
	path := filepath.Join(s.root, clean)

	// Garantia extra contra caminhos como "../../etc/passwd".
	if !strings.HasPrefix(path, filepath.Clean(s.root)+string(os.PathSeparator)) {
		return "", ErrInvalidKey
	}
	return path, nil
}

// safeExt mantém só extensões curtas e alfanuméricas.
func safeExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if len(ext) < 2 || len(ext) > 6 {
		return ""
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return ext
}
