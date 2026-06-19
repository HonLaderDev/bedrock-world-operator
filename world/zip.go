package world

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/df-mc/goleveldb/leveldb/opt"
	"github.com/spf13/afero/zipfs"
)

// OpenZip opens a read-only world stored in a zip file using afero's zipfs.
func OpenZip(zipPath string, key []byte, table *block.BlockRuntimeIDTable) (*BedrockWorld, error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open zip world: %w", err)
	}
	addMissingZipDirectories(&reader.Reader)

	db, err := Config{
		FileSystem: zipfs.New(&reader.Reader),
		LDBOptions: &opt.Options{
			ReadOnly: true,
		},
	}.Open("/", key, table)
	if err != nil {
		_ = reader.Close()
		return nil, err
	}
	db.afterClose = reader.Close
	return db, nil
}

func addMissingZipDirectories(reader *zip.Reader) {
	seen := make(map[string]struct{}, len(reader.File))
	for _, file := range reader.File {
		name := filepath.ToSlash(file.Name)
		seen[name] = struct{}{}
	}
	for _, file := range reader.File {
		dir := filepath.Dir(filepath.ToSlash(file.Name))
		for dir != "." && dir != "/" {
			name := strings.TrimPrefix(dir, "/") + "/"
			if _, ok := seen[name]; ok {
				dir = filepath.Dir(dir)
				continue
			}
			header := &zip.FileHeader{Name: name}
			header.SetMode(os.ModeDir | 0755)
			reader.File = append(reader.File, &zip.File{FileHeader: *header})
			seen[name] = struct{}{}
			dir = filepath.Dir(dir)
		}
	}
}
