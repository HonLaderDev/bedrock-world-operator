package world

import (
	"encoding/binary"
	"sort"

	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	world_define "github.com/EmptyDea-Team/bedrock-world-operator/world/define"
)

// Dimensions returns all dimensions that have chunk version keys.
func (b *BedrockWorld) Dimensions() ([]define.Dimension, error) {
	seen := make(map[define.Dimension]struct{})
	if err := b.ForEachKey(func(key []byte) error {
		switch len(key) {
		case 9:
			if key[8] == world_define.KeyVersion || key[8] == world_define.KeyVersionOld {
				seen[define.Dimension(define.DimensionIDOverworld)] = struct{}{}
			}
		case 13:
			if key[12] == world_define.KeyVersion || key[12] == world_define.KeyVersionOld {
				seen[define.Dimension(int32(binary.LittleEndian.Uint32(key[8:12])))] = struct{}{}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	result := make([]define.Dimension, 0, len(seen))
	for dm := range seen {
		result = append(result, dm)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i] < result[j]
	})
	return result, nil
}

// ChunkPositions returns all chunk positions grouped by dimension.
func (b *BedrockWorld) ChunkPositions() (map[define.Dimension][]define.ChunkPos, error) {
	seen := make(map[define.Dimension]map[define.ChunkPos]struct{})
	if err := b.ForEachKey(func(key []byte) error {
		var dm define.Dimension
		switch len(key) {
		case 9:
			if key[8] != world_define.KeyVersion && key[8] != world_define.KeyVersionOld {
				return nil
			}
			dm = define.Dimension(define.DimensionIDOverworld)
		case 13:
			if key[12] != world_define.KeyVersion && key[12] != world_define.KeyVersionOld {
				return nil
			}
			dm = define.Dimension(int32(binary.LittleEndian.Uint32(key[8:12])))
		default:
			return nil
		}
		chunkPos := define.ChunkPos{
			int32(binary.LittleEndian.Uint32(key[:4])),
			int32(binary.LittleEndian.Uint32(key[4:8])),
		}
		if _, ok := seen[dm]; !ok {
			seen[dm] = make(map[define.ChunkPos]struct{})
		}
		seen[dm][chunkPos] = struct{}{}
		return nil
	}); err != nil {
		return nil, err
	}

	result := make(map[define.Dimension][]define.ChunkPos, len(seen))
	for dm, positions := range seen {
		result[dm] = make([]define.ChunkPos, 0, len(positions))
		for position := range positions {
			result[dm] = append(result[dm], position)
		}
	}
	return result, nil
}
