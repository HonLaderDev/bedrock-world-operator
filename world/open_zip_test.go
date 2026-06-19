package world_test

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/EmptyDea-Team/bedrock-world-operator/chunk"
	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/EmptyDea-Team/bedrock-world-operator/world"
)

func TestOpenZipReadsWorldFromAferoZipFS(t *testing.T) {
	tempDir := t.TempDir()
	worldDir := filepath.Join(tempDir, "world")
	zipPath := filepath.Join(tempDir, "world.zip")
	table := block.NewBlockRuntimeIDTable(true)
	dimension := define.Dimension(define.DimensionIDOverworld)
	chunkPos := define.ChunkPos{0, 0}

	db, err := world.Open(worldDir, nil, table)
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
	if err := zipDirectory(worldDir, zipPath); err != nil {
		t.Fatalf("zip world: %v", err)
	}

	zipped, err := world.OpenZip(zipPath, nil, table)
	if err != nil {
		t.Fatalf("open zip world: %v", err)
	}
	defer zipped.CloseWorld()

	savedChunk, exists, err := zipped.LoadChunk(dimension, chunkPos)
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

func zipDirectory(sourceDir, zipPath string) error {
	file, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := zip.NewWriter(file)
	defer writer.Close()

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == sourceDir {
			return nil
		}
		rel, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if info.IsDir() {
			_, err := writer.CreateHeader(&zip.FileHeader{
				Name:     name + "/",
				Method:   zip.Store,
				Modified: info.ModTime(),
			})
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = name
		header.Method = zip.Deflate
		dst, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(dst, src)
		return err
	})
}
