package world_test

import (
	"testing"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/EmptyDea-Team/bedrock-world-operator/chunk"
	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/EmptyDea-Team/bedrock-world-operator/world"
	"github.com/spf13/afero"
)

func TestOpenWithFileSystemWritesAndReadsWorld(t *testing.T) {
	fs := afero.NewMemMapFs()
	table := block.NewBlockRuntimeIDTable(true)
	dimension := define.Dimension(define.DimensionIDOverworld)
	chunkPos := define.ChunkPos{0, 0}

	db, err := world.OpenWithFileSystem(fs, "/world", nil, table)
	if err != nil {
		t.Fatalf("open world: %v", err)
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
		t.Fatalf("close world: %v", err)
	}

	reopened, err := world.OpenWithFileSystem(fs, "/world", nil, table)
	if err != nil {
		t.Fatalf("reopen world: %v", err)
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
	if _, err := fs.Stat("/world/level.dat"); err != nil {
		t.Fatalf("stat level.dat: %v", err)
	}
	if _, err := fs.Stat("/world/levelname.txt"); err != nil {
		t.Fatalf("stat levelname.txt: %v", err)
	}
}
