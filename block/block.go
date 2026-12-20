package block

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/HonLaderDev/bedrock-world-operator/block/intintmap"
	"github.com/HonLaderDev/bedrock-world-operator/define"
	"github.com/segmentio/fasthash/fnv1"
)

// BlockRuntimeIDTableConfig holds options used to create a BlockRuntimeIDTable.
type BlockRuntimeIDTableConfig struct {
	// UseNetworkIDHashes indicates whether runtime IDs should be block state hashes.
	UseNetworkIDHashes bool
	// AutoRegisterStates registers unknown precise block states when StateToRuntimeID is called.
	AutoRegisterStates bool
	// BlockStateVersion is assigned to block states registered automatically.
	BlockStateVersion int32
}

// New returns a new BlockRuntimeIDTable from the block states passed.
// The block states must be ordered by their runtime IDs when UseNetworkIDHashes is false.
func (config BlockRuntimeIDTableConfig) New(blockStates []define.BlockState) (*BlockRuntimeIDTable, error) {
	airBlockRuntimeID := uint32(0)
	blockEntries := make([]BlockEntry, len(blockStates))
	mapSize := len(blockStates)
	if mapSize == 0 {
		mapSize = 1
	}
	blockHashToEntryIndex := intintmap.New(mapSize, 0.60)
	defaultBlockStates := make(map[string]BlockEntry)
	blockStateVersion := config.BlockStateVersion

	for index, value := range blockStates {
		blockStateVersion = max(blockStateVersion, value.Version)
		hash := ComputeBlockHash(value.Name, value.Properties)

		_, found := blockHashToEntryIndex.Get(int64(hash))
		if found {
			return nil, fmt.Errorf("BlockRuntimeIDTableConfig.New: cannot register the same state twice (%+v)", value)
		}

		rid := uint32(index)
		if config.UseNetworkIDHashes {
			rid = hash
		}
		if value.Name == "minecraft:air" {
			airBlockRuntimeID = rid
		}
		entry := BlockEntry{
			Block:     value,
			RuntimeID: rid,
		}

		blockEntries[index] = entry
		blockHashToEntryIndex.Put(int64(hash), int64(index))
		if _, ok := defaultBlockStates[value.Name]; !ok {
			defaultBlockStates[value.Name] = entry
		}
	}

	return &BlockRuntimeIDTable{
		useNetworkIDHashes:    config.UseNetworkIDHashes,
		autoRegisterStates:    config.AutoRegisterStates,
		blockStateVersion:     blockStateVersion,
		airBlockRuntimeID:     airBlockRuntimeID,
		blockEntries:          blockEntries,
		blockHashToEntryIndex: blockHashToEntryIndex,
		defaultBlockStates:    defaultBlockStates,
	}, nil
}

// BlockRuntimeIDTable is a block runtime ID table that
// supports converting blocks between blocks themselves
// and their runtime IDs description.
type BlockRuntimeIDTable struct {
	useNetworkIDHashes    bool
	autoRegisterStates    bool
	blockStateVersion     int32
	airBlockRuntimeID     uint32
	blockEntries          []BlockEntry
	blockHashToEntryIndex *intintmap.Map
	defaultBlockStates    map[string]BlockEntry
}

// NewBlockRuntimeIDTable returns a new BlockRuntimeIDTable.
// useNetworkIDHashes indicates whether the runtime IDs are the network ID hashes.
func NewBlockRuntimeIDTable(useNetworkIDHashes bool) *BlockRuntimeIDTable {
	table, err := BlockRuntimeIDTableConfig{
		UseNetworkIDHashes: useNetworkIDHashes,
	}.New(blockStates)
	if err != nil {
		panic(err)
	}
	return table
}

// NewBlockRuntimeIDTableFromStates returns a new BlockRuntimeIDTable from the
// provided block states. The block states must be ordered by their runtime IDs.
// useNetworkIDHashes indicates whether the runtime IDs are the network ID hashes.
func NewBlockRuntimeIDTableFromStates(blockStates []define.BlockState, useNetworkIDHashes bool) *BlockRuntimeIDTable {
	table, err := BlockRuntimeIDTableConfig{
		UseNetworkIDHashes: useNetworkIDHashes,
	}.New(blockStates)
	if err != nil {
		panic(err)
	}
	return table
}

// NewEmptyBlockRuntimeIDTable returns a new empty BlockRuntimeIDTable.
// useNetworkIDHashes indicates whether the runtime IDs are the network ID hashes.
func NewEmptyBlockRuntimeIDTable(useNetworkIDHashes bool) *BlockRuntimeIDTable {
	table, err := BlockRuntimeIDTableConfig{
		UseNetworkIDHashes: useNetworkIDHashes,
	}.New(nil)
	if err != nil {
		panic(err)
	}
	return table
}

// AirRuntimeID returns the runtime ID of the air block.
func (b *BlockRuntimeIDTable) AirRuntimeID() (runtimeID uint32) {
	return b.airBlockRuntimeID
}

// UseNetworkIDHashes returns if the block runtime IDs are using network hashes or not.
func (b *BlockRuntimeIDTable) UseNetworkIDHashes() bool {
	return b.useNetworkIDHashes
}

// AutoRegisterStates returns if unknown precise block states are registered when StateToRuntimeID is called.
func (b *BlockRuntimeIDTable) AutoRegisterStates() bool {
	return b.autoRegisterStates
}

// BlockStateVersion returns the block state version assigned to block states registered automatically.
func (b *BlockRuntimeIDTable) BlockStateVersion() int32 {
	return b.blockStateVersion
}

// BlockEntries returns all block entries currently registered in the table.
//
// BlockEntries 返回当前运行时 ID 表中已注册的全部方块条目。
func (b *BlockRuntimeIDTable) BlockEntries() []BlockEntry {
	return slices.Clone(b.blockEntries)
}

// RuntimeIDToState converts a runtime ID to a name and its state properties.
func (b *BlockRuntimeIDTable) RuntimeIDToState(runtimeID uint32) (name string, properties map[string]any, found bool) {
	if b.useNetworkIDHashes {
		if index, found := b.blockHashToEntryIndex.Get(int64(runtimeID)); found {
			entry := b.blockEntries[index]
			return entry.Block.Name, entry.Block.Properties, true
		}
		return "", nil, false
	}
	if runtimeID < uint32(len(b.blockEntries)) {
		entry := b.blockEntries[runtimeID]
		return entry.Block.Name, entry.Block.Properties, true
	}
	return "", nil, false
}

// StateToRuntimeID converts a name and its state properties to a runtime ID.
func (b *BlockRuntimeIDTable) StateToRuntimeID(name string, properties map[string]any) (runtimeID uint32, found bool) {
	if runtimeID, found := b.runtimeIDByState(name, properties); found {
		return runtimeID, true
	}

	if !strings.HasPrefix(name, "minecraft:") {
		name = "minecraft:" + name
		if runtimeID, found := b.runtimeIDByState(name, properties); found {
			return runtimeID, true
		}
	}

	if b.autoRegisterStates && b.shouldAutoRegisterState(name, properties) {
		runtimeID, err := b.registerAutoBlockState(define.BlockState{
			Name:       name,
			Properties: properties,
			Version:    b.blockStateVersion,
		})
		if err == nil {
			return runtimeID, true
		}
	}

	if entry, ok := b.defaultBlockStates[name]; ok {
		return entry.RuntimeID, true
	}
	return 0, false
}

func (b *BlockRuntimeIDTable) runtimeIDByState(name string, properties map[string]any) (runtimeID uint32, found bool) {
	if index, found := b.blockHashToEntryIndex.Get(int64(ComputeBlockHash(name, properties))); found {
		return b.blockEntries[index].RuntimeID, true
	}
	return 0, false
}

func (b *BlockRuntimeIDTable) shouldAutoRegisterState(name string, properties map[string]any) bool {
	if len(properties) != 0 {
		return true
	}
	_, hasDefault := b.defaultBlockStates[name]
	return !hasDefault
}

func (b *BlockRuntimeIDTable) registerAutoBlockState(block define.BlockState) (uint32, error) {
	if runtimeID, found := b.runtimeIDByState(block.Name, block.Properties); found {
		return runtimeID, nil
	}
	if err := b.RegisterCustomBlock(block); err != nil {
		return 0, err
	}
	b.FinaliseRegister()
	if runtimeID, found := b.runtimeIDByState(block.Name, block.Properties); found {
		return runtimeID, nil
	}
	return 0, fmt.Errorf("registerAutoBlockState: cannot find registered block state; block = %#v", block)
}

// RegisterCustomBlock registers a new custom block to the table.
// Registering a block state whose name and properties hash to an existing entry is a no-op: the state is
// already present, so there is nothing new to register and callers that populate the table from several
// sources (server-provided blocks and version-delta lists) do not need to de-duplicate beforehand.
// Note that you MUST call FinaliseRegister atfer register all custom blocks.
func (b *BlockRuntimeIDTable) RegisterCustomBlock(block define.BlockState) error {
	hash := ComputeBlockHash(block.Name, block.Properties)

	if index, found := b.blockHashToEntryIndex.Get(int64(hash)); found {
		// A state with the same name+properties hash is already registered. Keep the existing entry:
		// its wire identity is the hash, so registering again would add nothing.
		existing := b.blockEntries[index].Block
		if existing.Name == block.Name {
			return nil
		}
		return fmt.Errorf("RegisterCustomBlock: Cannot register the same block twice; block = %#v", block)
	}

	entry := BlockEntry{
		Block:     block,
		RuntimeID: hash,
	}
	b.blockHashToEntryIndex.Put(int64(hash), int64(len(b.blockEntries)))
	b.blockEntries = append(b.blockEntries, entry)

	if b.useNetworkIDHashes {
		_, ok := b.defaultBlockStates[block.Name]
		if !ok {
			b.defaultBlockStates[block.Name] = entry
		}
	}

	if block.Name == "minecraft:air" {
		b.airBlockRuntimeID = entry.RuntimeID
	}

	return nil
}

// RegisterMultipleStates registers all block
// states of a custom block to the table.
//
// stateEnums is a list of state enums that
// the block can have. Each element means a
// state key and its possible values.
//
// The function returns error if any of the
// states was already registered.
//
// Note that you MUST call FinaliseRegister
// after register all custom blocks.
func (b *BlockRuntimeIDTable) RegisterPermutation(blockName string, blockVersion int32, stateEnums []StateEnum) error {
	permutations := make([]map[string]any, 0)
	stepCounter := make([]int, len(stateEnums))

	for {
		var shouldBreak bool

		permutation := make(map[string]any)
		for index, value := range stepCounter {
			stateEnum := stateEnums[index]
			permutation[stateEnum.StateKeyName] = stateEnum.PossibleValues[value]
		}
		permutations = append(permutations, permutation)

		stepCounter[0]++
		for index, value := range stepCounter {
			if value < len(stateEnums[index].PossibleValues) {
				break
			}

			stepCounter[index] = 0
			if index+1 == len(stepCounter) {
				shouldBreak = true
				break
			}
			stepCounter[index+1]++
		}

		if shouldBreak {
			break
		}
	}

	for _, permutation := range permutations {
		err := b.RegisterCustomBlock(define.BlockState{
			Name:       blockName,
			Properties: permutation,
			Version:    blockVersion,
		})
		if err != nil {
			return fmt.Errorf("RegisterPermutation: %v", err)
		}
	}

	return nil
}

// FinaliseRegister is called after blocks have finished
// registering and the palette can be sorted and hashed.
func (b *BlockRuntimeIDTable) FinaliseRegister() {
	if b.useNetworkIDHashes {
		return
	}

	b.defaultBlockStates = make(map[string]BlockEntry)
	slices.SortStableFunc(b.blockEntries, func(a, b BlockEntry) int {
		return cmp.Compare(fnv1.HashString64(a.Block.Name), fnv1.HashString64(b.Block.Name))
	})

	for index, value := range b.blockEntries {
		hash := ComputeBlockHash(value.Block.Name, value.Block.Properties)

		entry := BlockEntry{
			Block:     value.Block,
			RuntimeID: uint32(index),
		}
		if value.Block.Name == "minecraft:air" {
			b.airBlockRuntimeID = entry.RuntimeID
		}

		b.blockEntries[index] = entry
		b.blockHashToEntryIndex.Put(int64(hash), int64(index))
		if _, ok := b.defaultBlockStates[value.Block.Name]; !ok {
			b.defaultBlockStates[value.Block.Name] = entry
		}
	}
}
