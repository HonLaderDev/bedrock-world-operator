package world

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/HonLaderDev/bedrock-world-operator/block"
	"github.com/HonLaderDev/bedrock-world-operator/world/leveldat"
	"github.com/spf13/afero"
)

// BedrockWorld implements a world provider for the Minecraft world format, which
// is based on a leveldb database.
type BedrockWorld struct {
	LevelDB
	database            *database
	databaseConfig      Config
	worldMainDir        string
	leveldatData        *leveldat.Data
	blockRuntimeIDTable *block.BlockRuntimeIDTable
	afterClose          func() error
}

// Open creates a new provider reading and writing from/to files under the path
// passed using default options. If a world is present at the path, Open will
// parse its data and initialise the world with it. If the data cannot be
// parsed, an error is returned.
//
// key is used to encrypt the payload of the leveldb key. The encrypt way
// is AES+ECB+PKCS7Padding. Given a key that is nil or 0 length will disable
// encrypt.
//
// table is the block runtime ID table that convert block between itself
// and its runtime ID description. You can use [block.NewBlockRuntimeIDTable]
// to create a new block runtime ID table if not have one.
//
// Note that the length of given key must be 16, otherwise return an error.
func Open(dir string, key []byte, table *block.BlockRuntimeIDTable) (*BedrockWorld, error) {
	var conf Config
	return conf.Open(dir, key, table)
}

// OpenWithFileSystem creates a provider reading and writing from/to files under
// the path passed using the given filesystem.
func OpenWithFileSystem(fs afero.Fs, dir string, key []byte, table *block.BlockRuntimeIDTable) (*BedrockWorld, error) {
	return Config{FileSystem: fs}.Open(dir, key, table)
}

// BlockRuntimeIDTable returns its internal block runtime ID table.
func (db *BedrockWorld) BlockRuntimeIDTable() *block.BlockRuntimeIDTable {
	return db.blockRuntimeIDTable
}

// LevelDat return the level dat of this world.
func (db *BedrockWorld) LevelDat() *leveldat.Data {
	return db.leveldatData
}

// UpdateLevelDat update level dat immediately.
func (db *BedrockWorld) UpdateLevelDat() error {
	var ldat leveldat.LevelDat
	if err := ldat.Marshal(*db.leveldatData); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	fs := db.databaseConfig.FileSystem
	if fs == nil {
		fs = afero.NewOsFs()
	}
	if err := ldat.WriteFileFS(fs, filepath.Join(db.worldMainDir, "level.dat")); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	if err := afero.WriteFile(fs, filepath.Join(db.worldMainDir, "levelname.txt"), []byte(db.leveldatData.LevelName), 0644); err != nil {
		return fmt.Errorf("close: write levelname.txt: %w", err)
	}
	return nil
}

// CloseWorld closes the provider, saving any file that might need to be saved, such as the level.dat.
func (db *BedrockWorld) CloseWorld() error {
	if db.databaseConfig.LDBOptions != nil && db.databaseConfig.LDBOptions.GetReadOnly() {
		if err := db.Close(); err != nil {
			return err
		}
		if db.afterClose != nil {
			return db.afterClose()
		}
		return nil
	}
	db.leveldatData.LastPlayed = time.Now().Unix()
	if err := db.UpdateLevelDat(); err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	if db.afterClose != nil {
		return db.afterClose()
	}
	return nil
}
