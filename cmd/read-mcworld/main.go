package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/EmptyDea-Team/bedrock-world-operator/world"
	world_define "github.com/EmptyDea-Team/bedrock-world-operator/world/define"
)

const (
	worldPath = "指令@[-50040,-60,-50041]~[-49966,320,-49966].mcworld"

	minBlockX = -50040
	minBlockY = -60
	minBlockZ = -50041
	maxBlockX = -49966
	maxBlockY = 320
	maxBlockZ = -49966
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	table := block.NewBlockRuntimeIDTable(true)
	db, err := world.OpenZip(worldPath, nil, table)
	if err != nil {
		return fmt.Errorf("open mcworld: %w", err)
	}
	defer db.CloseWorld()

	chunkPositions, err := collectChunkPositions(db)
	if err != nil {
		return fmt.Errorf("collect chunk positions: %w", err)
	}
	sort.Slice(chunkPositions, func(i, j int) bool {
		if chunkPositions[i][0] == chunkPositions[j][0] {
			return chunkPositions[i][1] < chunkPositions[j][1]
		}
		return chunkPositions[i][0] < chunkPositions[j][0]
	})

	totalStart := time.Now()
	var (
		foundChunks int
		totalRead   time.Duration
	)
	dimension := define.Dimension(define.DimensionIDOverworld)
	for _, chunkPos := range chunkPositions {
		readStart := time.Now()
		c, exists, err := db.LoadChunk(dimension, chunkPos)
		elapsed := time.Since(readStart)
		if err != nil {
			return fmt.Errorf("load chunk %v: %w", chunkPos, err)
		}
		if !exists {
			continue
		}
		foundChunks++
		totalRead += elapsed

		chunkX := int(chunkPos[0])
		chunkZ := int(chunkPos[1])
		blockX := chunkX * 16
		blockY := clamp(0, minBlockY, maxBlockY)
		blockZ := chunkZ * 16
		localX := uint8(0)
		localZ := uint8(0)
		runtimeID := c.Block(localX, int16(blockY), localZ, 0)
		name, properties, found := table.RuntimeIDToState(runtimeID)
		if !found {
			name = "<unknown>"
		}

		fmt.Printf("chunk read: index=%d/%d chunk=%v elapsed=%s sample_block=(%d,%d,%d) local=(%d,%d,%d) runtime_id=%d state=%s%v\n",
			foundChunks,
			len(chunkPositions),
			chunkPos,
			elapsed,
			blockX, blockY, blockZ,
			localX, blockY, localZ,
			runtimeID,
			name,
			properties,
		)
	}

	totalElapsed := time.Since(totalStart)
	if foundChunks == 0 {
		return fmt.Errorf("no chunk found by DB iteration, elapsed=%s",
			totalElapsed,
		)
	}

	fmt.Printf("summary: world=%q db_chunks=%d loaded_chunks=%d total_elapsed=%s total_chunk_read_elapsed=%s average_chunk_read_elapsed=%s\n",
		worldPath,
		len(chunkPositions),
		foundChunks,
		totalElapsed,
		totalRead,
		totalRead/time.Duration(foundChunks),
	)
	return nil
}

func collectChunkPositions(db *world.BedrockWorld) ([]define.ChunkPos, error) {
	seen := make(map[define.ChunkPos]struct{})
	if err := db.ForEachKey(func(key []byte) error {
		if len(key) != 9 {
			return nil
		}
		if key[8] != world_define.KeyVersion && key[8] != world_define.KeyVersionOld {
			return nil
		}
		chunkPos := define.ChunkPos{
			int32(binary.LittleEndian.Uint32(key[:4])),
			int32(binary.LittleEndian.Uint32(key[4:8])),
		}
		seen[chunkPos] = struct{}{}
		return nil
	}); err != nil {
		return nil, err
	}

	chunkPositions := make([]define.ChunkPos, 0, len(seen))
	for chunkPos := range seen {
		chunkPositions = append(chunkPositions, chunkPos)
	}
	return chunkPositions, nil
}

func clamp(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}
