package world_test

import (
	"path/filepath"
	"testing"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/EmptyDea-Team/bedrock-world-operator/chunk"
	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/EmptyDea-Team/bedrock-world-operator/world"
)

func TestOpenZipWritesBackWorld(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "world.zip")
	table := block.NewBlockRuntimeIDTable(true)
	dimension := define.Dimension(define.DimensionIDOverworld)
	chunkPos := define.ChunkPos{0, 0}

	db, err := world.OpenZip(zipPath, nil, table)
	if err != nil {
		t.Fatalf("open zip world: %v", err)
	}
	c := chunk.NewChunk(table.AirRuntimeID(), dimension.Range())
	blockRuntimeID, found := table.StateToRuntimeID("minecraft:diamond_block", map[string]any{})
	if !found {
		t.Fatal("find runtime id for minecraft:diamond_block")
	}
	c.SetBlock(1, 64, 1, 0, blockRuntimeID)
	if err := db.SaveChunk(dimension, chunkPos, c); err != nil {
		t.Fatalf("save chunk: %v", err)
	}
	if err := db.CloseWorld(); err != nil {
		t.Fatalf("close zip world: %v", err)
	}

	reopened, err := world.OpenZip(zipPath, nil, table)
	if err != nil {
		t.Fatalf("reopen zip world: %v", err)
	}
	defer reopened.CloseWorld()

	savedChunk, exists, err := reopened.LoadChunk(dimension, chunkPos)
	if err != nil {
		t.Fatalf("load saved chunk: %v", err)
	}
	if !exists {
		t.Fatal("saved chunk does not exist")
	}
	if got := savedChunk.Block(1, 64, 1, 0); got != blockRuntimeID {
		t.Fatalf("saved block runtime id = %d, want %d", got, blockRuntimeID)
	}
}
