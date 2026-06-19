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
	worldPath = "VOH3-0主城@[0,0,0]~[170,320,220].mcworld"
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
		_, exists, err := db.LoadChunk(dimension, chunkPos)
		elapsed := time.Since(readStart)
		if err != nil {
			return fmt.Errorf("load chunk %v: %w", chunkPos, err)
		}
		if !exists {
			continue
		}
		foundChunks++
		totalRead += elapsed

		fmt.Printf("chunk decoded: index=%d/%d chunk=%v elapsed=%s\n",
			foundChunks,
			len(chunkPositions),
			chunkPos,
			elapsed,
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
