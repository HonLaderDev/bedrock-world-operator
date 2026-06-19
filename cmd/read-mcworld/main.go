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

	dimension := define.Dimension(define.DimensionIDOverworld)
	startChunkX := floorDiv(minBlockX, 16)
	endChunkX := floorDiv(maxBlockX, 16)
	startChunkZ := floorDiv(minBlockZ, 16)
	endChunkZ := floorDiv(maxBlockZ, 16)

	totalStart := time.Now()
	var (
		foundChunks int
		totalRead   time.Duration
	)
	for chunkX := startChunkX; chunkX <= endChunkX; chunkX++ {
		for chunkZ := startChunkZ; chunkZ <= endChunkZ; chunkZ++ {
			chunkPos := define.ChunkPos{int32(chunkX), int32(chunkZ)}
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

			blockX := clamp(minBlockX, chunkX*16, chunkX*16+15)
			blockY := clamp(0, minBlockY, maxBlockY)
			blockZ := clamp(minBlockZ, chunkZ*16, chunkZ*16+15)
			localX := uint8(blockX - chunkX*16)
			localZ := uint8(blockZ - chunkZ*16)
			runtimeID := c.Block(localX, int16(blockY), localZ, 0)
			name, properties, found := table.RuntimeIDToState(runtimeID)
			if !found {
				name = "<unknown>"
			}

			fmt.Printf("chunk read: index=%d chunk=%v elapsed=%s sample_block=(%d,%d,%d) local=(%d,%d,%d) runtime_id=%d state=%s%v\n",
				foundChunks,
				chunkPos,
				elapsed,
				blockX, blockY, blockZ,
				localX, blockY, localZ,
				runtimeID,
				name,
				properties,
			)
		}
	}

	totalElapsed := time.Since(totalStart)
	if foundChunks == 0 {
		return fmt.Errorf("no chunk found in block range (%d,%d,%d)~(%d,%d,%d), chunk range (%d,%d)~(%d,%d), elapsed=%s",
			minBlockX, minBlockY, minBlockZ,
			maxBlockX, maxBlockY, maxBlockZ,
			startChunkX, startChunkZ,
			endChunkX, endChunkZ,
			totalElapsed,
		)
	}

	fmt.Printf("summary: world=%q range=(%d,%d,%d)~(%d,%d,%d) chunk_range=(%d,%d)~(%d,%d) found_chunks=%d total_elapsed=%s total_chunk_read_elapsed=%s average_chunk_read_elapsed=%s\n",
		worldPath,
		minBlockX, minBlockY, minBlockZ,
		maxBlockX, maxBlockY, maxBlockZ,
		startChunkX, startChunkZ,
		endChunkX, endChunkZ,
		foundChunks,
		totalElapsed,
		totalRead,
		totalRead/time.Duration(foundChunks),
	)
	return nil
}

func floorDiv(value, divisor int) int {
	result := value / divisor
	if value%divisor != 0 && (value < 0) != (divisor < 0) {
		result--
	}
	return result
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
