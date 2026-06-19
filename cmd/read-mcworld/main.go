package main

import (
	"fmt"
	"log"
	"time"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/EmptyDea-Team/bedrock-world-operator/world"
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

	chunkPositionsByDimension, err := db.ChunkPositions()
	if err != nil {
		return fmt.Errorf("collect chunk positions: %w", err)
	}
	dimension := define.Dimension(define.DimensionIDOverworld)
	chunkPositions := chunkPositionsByDimension[dimension]
	totalStart := time.Now()
	var (
		foundChunks int
		totalRead   time.Duration
	)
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

func clamp(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}
