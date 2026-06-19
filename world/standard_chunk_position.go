package world

import (
	"encoding/binary"
	"sort"

	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	world_define "github.com/EmptyDea-Team/bedrock-world-operator/world/define"
)

// ChunkPositions returns all chunk positions grouped by dimension.
func (b *BedrockWorld) ChunkPositions() (map[define.Dimension][]define.ChunkPos, error) {
	seen := make(map[define.Dimension]map[define.ChunkPos]struct{})
	if err := b.ForEachKey(func(key []byte) error {
		dm, chunkPos, ok := parseChunkPositionKey(key)
		if !ok {
			return nil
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
		sort.Slice(result[dm], func(i, j int) bool {
			if result[dm][i][0] == result[dm][j][0] {
				return result[dm][i][1] < result[dm][j][1]
			}
			return result[dm][i][0] < result[dm][j][0]
		})
	}
	return result, nil
}

func parseChunkPositionKey(key []byte) (define.Dimension, define.ChunkPos, bool) {
	switch len(key) {
	case 9:
		if !isChunkVersionKey(key[8]) {
			return 0, define.ChunkPos{}, false
		}
		return define.Dimension(define.DimensionIDOverworld), parseChunkPos(key), true
	case 13:
		if !isChunkVersionKey(key[12]) {
			return 0, define.ChunkPos{}, false
		}
		dm := define.Dimension(int32(binary.LittleEndian.Uint32(key[8:12])))
		return dm, parseChunkPos(key), true
	default:
		return 0, define.ChunkPos{}, false
	}
}

func parseChunkPos(key []byte) define.ChunkPos {
	return define.ChunkPos{
		int32(binary.LittleEndian.Uint32(key[:4])),
		int32(binary.LittleEndian.Uint32(key[4:8])),
	}
}

func isChunkVersionKey(key byte) bool {
	return key == world_define.KeyVersion || key == world_define.KeyVersionOld
}
