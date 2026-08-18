package world

import (
	"encoding/binary"
	"fmt"

	"github.com/HonLaderDev/bedrock-world-operator/chunk"
	"github.com/HonLaderDev/bedrock-world-operator/define"
	world_define "github.com/HonLaderDev/bedrock-world-operator/world/define"
	"github.com/df-mc/goleveldb/leveldb"
)

// LoadChunkPayloadOnly loads a chunk at the position passed from the leveldb database.
// If it doesn't exist, exists is false.
// If an error is returned, exists is always assumed to be true.
// Note that we here don't decode chunk data and just return the origin payload.
func (b *BedrockWorld) LoadChunkPayloadOnly(dm define.Dimension, position define.ChunkPos) (subchunksBytes [][]byte, exists bool, err error) {
	subchunksBytes = make([][]byte, dm.Height()>>4)
	// This key is where the version of a chunk resides. The chunk version has changed many times, without any
	// actual substantial changes, so we don't check this.

	has, err := b.Has(world_define.Sum(dm, position, world_define.KeyVersion))
	if err == nil && !has {
		// The new key was not found, so we try the old key.
		has, err = b.Has(world_define.Sum(dm, position, world_define.KeyVersionOld))
		if err == nil && !has {
			return nil, false, nil
		}
	} else if err != nil {
		return nil, true, fmt.Errorf("error reading version: %w", err)
	}

	for i := range subchunksBytes {
		subchunksBytes[i], err = b.Get(
			world_define.Sum(
				dm, position,
				world_define.KeySubChunkData, uint8(i+(dm.Range()[0]>>4)),
			),
		)
		if len(subchunksBytes[i]) == 0 && err == nil {
			// No sub chunk present at this Y level. We skip this one and move to the next, which might still
			// be present.
			continue
		} else if err != nil {
			return nil, true, fmt.Errorf("error reading sub chunk data %v: %w", i, err)
		}
	}

	return subchunksBytes, true, err
}

// LoadChunk loads a chunk at the position passed from the leveldb database. If it doesn't exist, exists is
// false. If an error is returned, exists is always assumed to be true.
func (b *BedrockWorld) LoadChunk(dm define.Dimension, position define.ChunkPos) (c *chunk.Chunk, exists bool, err error) {
	subchunksBytes, exists, err := b.LoadChunkPayloadOnly(dm, position)
	if !exists || err != nil {
		return nil, exists, err
	}

	biomes, err := b.LoadBiomes(dm, position)
	if err != nil {
		biomes = make([]byte, 0)
	}

	c, err = chunk.DiskDecode(
		chunk.SerialisedData{
			SubChunks: subchunksBytes,
			Biomes:    biomes,
		},
		dm.Range(),
		b.blockRuntimeIDTable,
	)
	return c, true, err
}

// SaveChunkPayloadOnly saves a serialized chunk at the position passed to the leveldb database.
// Its version is written as the version in the chunkVersion constant.
func (b *BedrockWorld) SaveChunkPayloadOnly(dm define.Dimension, position define.ChunkPos, subchunksBytes [][]byte) error {
	return b.database.enqueueBatch(1, func(batch *leveldb.Batch) int {
		return b.appendChunkPayload(batch, dm, position, subchunksBytes)
	})
}

// SaveChunk saves a chunk at the position passed to the leveldb database. Its version is written as the
// version in the chunkVersion constant.
func (b *BedrockWorld) SaveChunk(dm define.Dimension, position define.ChunkPos, c *chunk.Chunk) error {
	if c == nil {
		return nil
	}
	serialisedData := chunk.Encode(c, chunk.DiskEncoding, b.blockRuntimeIDTable)

	biomesKey := world_define.Sum(dm, position, world_define.Key3DData)
	if err := b.database.enqueueBatch(1, func(batch *leveldb.Batch) int {
		bytes := 0
		if len(serialisedData.Biomes) == 0 {
			bytes += b.database.batchDelete(batch, biomesKey)
		} else {
			biomes := append(make([]byte, 512), serialisedData.Biomes...)
			bytes += b.database.batchPut(batch, biomesKey, biomes)
		}
		return bytes + b.appendChunkPayload(batch, dm, position, serialisedData.SubChunks)
	}); err != nil {
		return fmt.Errorf("SaveChunk: %w", err)
	}
	return nil
}

func (b *BedrockWorld) appendChunkPayload(batch *leveldb.Batch, dm define.Dimension, position define.ChunkPos, subchunksBytes [][]byte) int {
	bytes := 0
	bytes += b.database.batchPut(
		batch,
		world_define.Sum(dm, position, world_define.KeyVersion),
		[]byte{world_define.ChunkVersion},
	)

	var finalisation [4]byte
	binary.LittleEndian.PutUint32(finalisation[:], world_define.FinalisationGenerated)
	bytes += b.database.batchPut(
		batch,
		world_define.Sum(dm, position, world_define.KeyFinalisation),
		finalisation[:],
	)

	for i, sub := range subchunksBytes {
		key := world_define.Sum(
			dm, position,
			world_define.KeySubChunkData, byte(i+(dm.Range()[0]>>4)),
		)
		if len(sub) == 0 {
			bytes += b.database.batchDelete(batch, key)
			continue
		}
		bytes += b.database.batchPut(batch, key, sub)
	}
	return bytes
}
