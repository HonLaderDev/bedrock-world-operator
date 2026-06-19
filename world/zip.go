package world

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/spf13/afero"
)

const zipWorldRoot = "/world"

// OpenZip opens a world stored in a zip file. The zip is unpacked into an
// in-memory filesystem, and CloseWorld writes the updated world back to the zip.
func OpenZip(zipPath string, key []byte, table *block.BlockRuntimeIDTable) (*BedrockWorld, error) {
	fs := afero.NewMemMapFs()
	if err := loadZipWorld(fs, zipPath, zipWorldRoot); err != nil {
		return nil, err
	}
	db, err := OpenWithFileSystem(fs, zipWorldRoot, key, table)
	if err != nil {
		return nil, err
	}
	db.afterClose = func() error {
		return writeZipWorld(fs, zipWorldRoot, zipPath)
	}
	return db, nil
}

func loadZipWorld(fs afero.Fs, zipPath, root string) error {
	reader, err := zip.OpenReader(zipPath)
	if os.IsNotExist(err) {
		return fs.MkdirAll(root, 0755)
	}
	if err != nil {
		return fmt.Errorf("open zip world: %w", err)
	}
	defer reader.Close()

	if err := fs.MkdirAll(root, 0755); err != nil {
		return fmt.Errorf("create zip world root: %w", err)
	}
	for _, file := range reader.File {
		name := filepath.Clean(filepath.FromSlash(file.Name))
		if name == "." || strings.HasPrefix(name, ".."+string(filepath.Separator)) || filepath.IsAbs(name) {
			return fmt.Errorf("open zip world: unsafe path %q", file.Name)
		}
		target := filepath.Join(root, name)
		if file.FileInfo().IsDir() {
			if err := fs.MkdirAll(target, file.Mode()); err != nil {
				return fmt.Errorf("create zip directory %q: %w", file.Name, err)
			}
			continue
		}
		if err := fs.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return fmt.Errorf("create zip parent %q: %w", file.Name, err)
		}
		if err := copyZipFile(fs, target, file); err != nil {
			return err
		}
	}
	return nil
}

func copyZipFile(fs afero.Fs, target string, file *zip.File) error {
	src, err := file.Open()
	if err != nil {
		return fmt.Errorf("open zip file %q: %w", file.Name, err)
	}
	defer src.Close()

	dst, err := fs.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, file.Mode())
	if err != nil {
		return fmt.Errorf("create zip file %q: %w", file.Name, err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("copy zip file %q: %w", file.Name, err)
	}
	return nil
}

func writeZipWorld(fs afero.Fs, root, zipPath string) error {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	if err := afero.Walk(fs, root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if info.IsDir() {
			_, err := writer.CreateHeader(&zip.FileHeader{
				Name:     strings.TrimSuffix(name, "/") + "/",
				Method:   zip.Store,
				Modified: info.ModTime(),
			})
			return err
		}
		return writeZipFile(fs, writer, path, name, info)
	}); err != nil {
		_ = writer.Close()
		return fmt.Errorf("walk zip world: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close zip writer: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(zipPath), 0755); err != nil {
		return fmt.Errorf("create zip parent: %w", err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("write zip world: %w", err)
	}
	return nil
}

func writeZipFile(fs afero.Fs, writer *zip.Writer, path, name string, info os.FileInfo) error {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate

	dst, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}
	src, err := fs.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	_, err = io.Copy(dst, src)
	return err
}
