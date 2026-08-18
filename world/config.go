package world

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/HonLaderDev/bedrock-world-operator/block"
	"github.com/HonLaderDev/bedrock-world-operator/world/leveldat"
	world_storage "github.com/HonLaderDev/bedrock-world-operator/world/storage"
	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
	"github.com/spf13/afero"
)

// Config holds the optional parameters of a DB.
type Config struct {
	// Log is the Logger that will be used to log errors and debug messages to.
	// If set to nil, Log is set to slog.Default().
	Log *slog.Logger
	// LDBOptions holds LevelDB specific default options, such as the block size
	// or compression used in the database.
	LDBOptions *opt.Options
	// FileSystem is the filesystem used for the world directory.
	// If set to nil, FileSystem is set to afero.NewOsFs().
	FileSystem afero.Fs
	// BatchChunkLimit 是自动合并写入的最大区块数量。
	// 设置为 0 时使用默认值 64。
	BatchChunkLimit int
	// BatchBytesLimit 是自动合并写入的近似最大字节数。
	// 设置为 0 时使用默认值 16 MiB。
	BatchBytesLimit int
}

// Open creates a new DB reading and writing from/to files under the path
// passed. If a world is present at the path, Open will parse its data and
// initialise the world with it. If the data cannot be parsed, an error is
// returned.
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
func (conf Config) Open(dir string, key []byte, table *block.BlockRuntimeIDTable) (*BedrockWorld, error) {
	if conf.BatchChunkLimit == 0 {
		conf.BatchChunkLimit = defaultBatchChunkLimit
	}
	if conf.BatchBytesLimit == 0 {
		conf.BatchBytesLimit = defaultBatchBytesLimit
	}
	if conf.BatchChunkLimit < 0 || conf.BatchBytesLimit < 0 {
		return nil, fmt.Errorf("Open: batch limits cannot be negative")
	}
	if conf.Log == nil {
		conf.Log = slog.Default()
	}
	conf.Log = conf.Log.With("provider", "mcdb")
	if conf.LDBOptions == nil {
		conf.LDBOptions = new(opt.Options)
	}
	if conf.LDBOptions.BlockSize == 0 {
		conf.LDBOptions.BlockSize = 16 * opt.KiB
	}
	if conf.LDBOptions.WriteBuffer == 0 {
		conf.LDBOptions.WriteBuffer = 32 * opt.MiB
	}
	if conf.LDBOptions.BlockCacheCapacity == 0 {
		conf.LDBOptions.BlockCacheCapacity = 64 * opt.MiB
	}
	if conf.FileSystem == nil {
		conf.FileSystem = afero.NewOsFs()
	}
	_ = conf.FileSystem.MkdirAll(filepath.Join(dir, "db"), 0777)

	db := &BedrockWorld{
		databaseConfig:      conf,
		worldMainDir:        dir,
		leveldatData:        &leveldat.Data{},
		blockRuntimeIDTable: table,
	}
	if _, err := conf.FileSystem.Stat(filepath.Join(dir, "level.dat")); os.IsNotExist(err) {
		// A level.dat was not currently present for the world.
		db.leveldatData.FillDefault()
	} else {
		ldat, err := leveldat.ReadFileFS(conf.FileSystem, filepath.Join(dir, "level.dat"))
		if err != nil {
			return nil, fmt.Errorf("open db: read level.dat: %w", err)
		}
		ver := ldat.Ver()
		if ver != leveldat.Version && ver >= 10 {
			return nil, fmt.Errorf("open db: level.dat version %v is unsupported", ver)
		}
		if err = ldat.Unmarshal(db.leveldatData); err != nil {
			return nil, fmt.Errorf("open db: unmarshal level.dat: %w", err)
		}
	}

	if len(key) != 0 && len(key) != 16 {
		return nil, fmt.Errorf("Open: The length of given key must be 16")
	}
	stor, err := world_storage.Open(conf.FileSystem, filepath.Join(dir, "db"), conf.LDBOptions.GetReadOnly())
	if err != nil {
		return nil, fmt.Errorf("open db: storage: %w", err)
	}
	ldb, err := leveldb.Open(stor, conf.LDBOptions)
	if err != nil {
		_ = stor.Close()
		return nil, fmt.Errorf("open db: leveldb: %w", err)
	}

	database := &database{
		ldb:             ldb,
		key:             key,
		batchChunkLimit: conf.BatchChunkLimit,
		batchBytesLimit: conf.BatchBytesLimit,
	}
	db.LevelDB = database
	db.database = database
	return db, nil
}
