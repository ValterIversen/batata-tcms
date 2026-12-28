package store

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Backup escreve em out um .tar.gz com o banco e os anexos. Pode rodar com o
// servidor no ar: o VACUUM INTO tira uma cópia consistente do SQLite.
func Backup(ctx context.Context, databasePath, attachmentsDir string, out io.Writer) error {
	tmp, err := os.MkdirTemp(filepath.Dir(databasePath), "backup-*")
	if err != nil {
		return fmt.Errorf("criar diretório temporário: %w", err)
	}
	defer os.RemoveAll(tmp)

	// Abre sem aplicar migrations: copiar o banco não pode alterá-lo.
	db, err := sql.Open("sqlite", databasePath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return fmt.Errorf("abrir banco: %w", err)
	}
	defer db.Close()

	snapshot := filepath.Join(tmp, "batata.db")
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", snapshot); err != nil {
		return fmt.Errorf("copiar banco: %w", err)
	}

	gz := gzip.NewWriter(out)
	archive := tar.NewWriter(gz)

	// O banco vai primeiro: um anexo enviado durante o backup pode sobrar na
	// cópia, mas nenhum registro fica sem o seu arquivo.
	if err := addFile(archive, snapshot, "batata.db"); err != nil {
		return err
	}
	err = filepath.WalkDir(attachmentsDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		name, err := filepath.Rel(attachmentsDir, path)
		if err != nil {
			return err
		}
		return addFile(archive, path, "attachments/"+filepath.ToSlash(name))
	})
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("copiar anexos: %w", err)
	}

	if err := archive.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func addFile(archive *tar.Writer, path, name string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = name
	if err := archive.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.Copy(archive, file)
	return err
}
