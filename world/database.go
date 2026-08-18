package world

import (
	"sync"

	"github.com/deatil/go-cryptobin/cryptobin/crypto"
	"github.com/df-mc/goleveldb/leveldb"
)

const (
	// 批处理达到任一阈值后自动提交，避免大世界转换时无限积累内存。
	defaultBatchChunkLimit = 64
	defaultBatchBytesLimit = 16 << 20
)

// Database wrapper a level database,
// and expose some useful functions.
type database struct {
	ldb *leveldb.DB
	key []byte

	mu              sync.Mutex
	pending         leveldb.Batch
	pendingBytes    int
	pendingChunks   int
	batchChunkLimit int
	batchBytesLimit int
}

// Has returns true if the DB does contains the given key.
//
// It is safe to modify the contents of the argument after Has returns.
func (db *database) Has(key []byte) (has bool, err error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.flushLocked(); err != nil {
		return false, err
	}
	return db.ldb.Has(key, nil)
}

// Get gets the value for the given key. It returns ErrNotFound if the
// DB does not contains the key.
//
// The returned slice is its own copy, it is safe to modify the contents
// of the returned slice.
// It is safe to modify the contents of the argument after Get returns.
//
// Note that if the key is not exist, then return nil value and nil error.
func (db *database) Get(key []byte) (value []byte, err error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.flushLocked(); err != nil {
		return nil, err
	}
	value, err = db.ldb.Get(key, nil)
	if err == leveldb.ErrNotFound {
		return nil, nil
	}
	if len(db.key) != 0 {
		value = crypto.
			FromBytes(value).
			SetKey(string(db.key)).
			Aes().
			ECB().
			PKCS7Padding().
			Decrypt().
			ToBytes()
	}
	return
}

// Put sets the value for the given key. It overwrites any previous value
// for that key; a DB is not a multi-map. Write merge also applies for Put, see
// Write.
//
// It is safe to modify the contents of the arguments after Put returns but not
// before.
func (db *database) Put(key []byte, value []byte) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.flushLocked(); err != nil {
		return err
	}
	value = db.encrypt(value)
	return db.ldb.Put(key, value, nil)
}

// Delete deletes the value for the given key. Delete will not returns error if
// key doesn't exist. Write merge also applies for Delete, see Write.
//
// It is safe to modify the contents of the arguments after Delete returns but
// not before.
func (db *database) Delete(key []byte) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.flushLocked(); err != nil {
		return err
	}
	return db.ldb.Delete(key, nil)
}

// ForEachKey iterates over all keys in the database without reading values.
func (db *database) ForEachKey(fn func(key []byte) error) error {
	db.mu.Lock()
	if err := db.flushLocked(); err != nil {
		db.mu.Unlock()
		return err
	}
	db.mu.Unlock()
	iter := db.ldb.NewIterator(nil, nil)
	defer iter.Release()
	for iter.Next() {
		key := append([]byte(nil), iter.Key()...)
		if err := fn(key); err != nil {
			return err
		}
	}
	return iter.Error()
}

// Close closes the DB. This will also releases any outstanding snapshot,
// abort any in-flight compaction and discard open transaction.
//
// It is not safe to close a DB until all outstanding iterators are released.
// It is valid to call Close multiple times. Other methods should not be
// called after the DB has been closed.
func (db *database) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := db.flushLocked(); err != nil {
		return err
	}
	return db.ldb.Close()
}

func (db *database) encrypt(value []byte) []byte {
	if len(db.key) == 0 {
		return value
	}
	return crypto.
		FromBytes(value).
		SetKey(string(db.key)).
		Aes().
		ECB().
		PKCS7Padding().
		Encrypt().
		ToBytes()
}

// batchPut 将值按数据库配置加密后追加到批处理中，并返回近似占用字节数。
func (db *database) batchPut(batch *leveldb.Batch, key, value []byte) int {
	value = db.encrypt(value)
	batch.Put(key, value)
	return len(key) + len(value) + 16
}

// batchDelete 将删除操作追加到批处理中，并返回近似占用字节数。
func (db *database) batchDelete(batch *leveldb.Batch, key []byte) int {
	batch.Delete(key)
	return len(key) + 16
}

// enqueueBatch 直接把一个区块追加到全局 Batch，达到阈值后提交。
// appendBatch 必须返回本次追加操作的近似字节数。
func (db *database) enqueueBatch(chunks int, appendBatch func(batch *leveldb.Batch) int) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.pendingBytes += appendBatch(&db.pending)
	db.pendingChunks += chunks
	if db.pendingChunks >= db.batchChunkLimit || db.pendingBytes >= db.batchBytesLimit {
		return db.flushLocked()
	}
	return nil
}

func (db *database) flushLocked() error {
	if db.pending.Len() == 0 {
		return nil
	}
	if err := db.ldb.Write(&db.pending, nil); err != nil {
		return err
	}
	db.pending.Reset()
	db.pendingBytes = 0
	db.pendingChunks = 0
	return nil
}
