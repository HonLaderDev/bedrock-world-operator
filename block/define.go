package block

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"slices"

	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

var (
	//go:embed block_states.nbt
	blockStatesBytes   []byte
	blockStates        []define.BlockState
	netEaseBlockStates []define.NetEaseBlock
)

// BlockEntry holds a block with its runtime id.
type BlockEntry struct {
	Block     define.BlockState
	RuntimeID uint32
}

// StateEnum holds a single block property key and its possible values.
type StateEnum struct {
	StateKeyName   string
	PossibleValues []any
}

func init() {
	type nemc struct {
		Blocks []define.NetEaseBlock `nbt:"blocks"`
	}

	var neteaseBlocks nemc
	gzipReader, err := gzip.NewReader(bytes.NewBuffer(blockStatesBytes))
	if err != nil {
		panic(`init: Failed to unzip "netease_block_states.nbt" (Stage 1)`)
	}
	defer gzipReader.Close()

	unzipedBytes, err := io.ReadAll(gzipReader)
	if err != nil {
		panic(`init: Failed to unzip "netease_block_states.nbt" (Stage 2)`)
	}
	err = nbt.NewDecoderWithEncoding(bytes.NewBuffer(unzipedBytes), nbt.BigEndian).Decode(&neteaseBlocks)
	if err != nil {
		panic("init: Failed to decode netease blocks from NBT")
	}

	// Register all block states present in the block_states.nbt file. These are all possible options registered
	// blocks may encode to.
	netEaseBlockStates = neteaseBlocks.Blocks
	for _, value := range netEaseBlockStates {
		blockStates = append(blockStates, define.BlockState{
			Name:       value.Name,
			Properties: value.States,
			Version:    value.Version,
		})
	}
}

// BlockStates returns all built-in block states loaded from block_states.nbt.
//
// BlockStates 返回从 block_states.nbt 加载的全部内置方块状态。
func BlockStates() []define.BlockState {
	return slices.Clone(blockStates)
}

// NetEaseBlockStates returns all NetEase block states loaded from block_states.nbt.
func NetEaseBlockStates() []define.NetEaseBlock {
	return slices.Clone(netEaseBlockStates)
}
