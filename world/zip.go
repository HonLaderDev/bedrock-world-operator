package world

import (
	"archive/zip"
	"fmt"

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
