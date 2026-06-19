<h1 align="center">Bedrock World Operator</h1>
<h3 align="center">基于 Go 的 Minecraft Bedrock 存档读写库 fork 魔改版</h3>

<p align="center">
  <img src="https://forthebadge.com/images/badges/built-with-love.svg">
</p>

[go]: https://img.shields.io/badge/go-1.24-00ADD8?style=for-the-badge
[license]: https://img.shields.io/badge/LICENSE-MIT-228B22?style=for-the-badge

[![][go]](https://go.dev/)<br/>
[![][license]](LICENSE)<br/>

# 目录

- [说明](#说明)
- [和上游版本的关系](#和上游版本的关系)
- [当前定位](#当前定位)
- [主要能力](#主要能力)
- [文件系统支持](#文件系统支持)
- [快速上手](#快速上手)
- [重要限制](#重要限制)
- [模块与依赖](#模块与依赖)
- [许可证](#许可证)

# 说明

这是 `bedrock-world-operator` 的 fork 后魔改版本。

原项目文档主要面向“Go 底层 + Python 动态库调用”的使用方式；当前仓库已经调整为更偏 Go 侧直接使用的存档操作库，因此本文档按当前代码实际能力重新整理。

本库用于读取、创建、修改 Minecraft Bedrock Edition 世界存档中的 LevelDB 数据，重点处理区块、子区块、生物群系、方块实体 NBT 以及若干自定义扩展数据。

# 和上游版本的关系

本 fork 参考了原版 `TriM-Organization/bedrock-world-operator` 的设计和文档，但当前版本不是原版发布物的等价替代品。

主要差异：

- 当前仓库保留并强化 Go 包使用方式。
- 当前仓库增加了基于 `github.com/spf13/afero` 的文件系统抽象。
- 当前仓库增加了 `world.OpenWithFileSystem` 和基于 `afero/zipfs` 的 `world.OpenZip`。
- 当前仓库使用本地 `../worldswitcher` 替换 `github.com/EmptyDea-Team/worldswitcher`。
- 当前仓库不承诺原版 Python 包、PyPI 发布流程、动态库加载路径与上游完全一致。

如果需要了解原版项目的历史语境，可以参考本机模块缓存中的原版文档：

```text
/root/go/pkg/mod/github.com/!tri!m-!organization/bedrock-world-operator@v1.6.0/
```

# 当前定位

当前版本的目标是作为 Go 代码中的 Bedrock 世界操作组件使用。

它适合：

- 从目录形式的 Bedrock 世界中读取和保存区块。
- 在自定义文件系统中打开世界，例如内存文件系统、嵌入式文件系统代理、受限路径映射等。
- 只读打开 `.zip` / `.mcworld` 风格的压缩世界内容。
- 在需要时读写自定义 blob hash、时间戳、delta update 等扩展数据。

它不负责：

- 解密网易存档。
- 管理玩家数据、生物数据等尚未实现的数据域。
- 将只读 zipfs 世界直接原地写回 zip。
- 保证与上游 Python 包 API 完全兼容。

# 主要能力

核心包：

- `block`：方块状态表、运行时 ID 表、方块状态与 runtime ID 转换。
- `chunk`：区块、子区块、磁盘端编码、网络端编码。
- `define`：维度、区块坐标、子区块坐标、方块状态等基础定义。
- `world`：Bedrock LevelDB 世界打开、读取、保存和关闭。
- `world/leveldat`：`level.dat` 编解码。
- `world/storage`：把 `afero.Fs` 适配为 `goleveldb` 的 `storage.Storage`。

已实现的世界数据：

- 区块读写：`LoadChunk` / `SaveChunk`
- 子区块读写：`LoadSubChunk` / `SaveSubChunk`
- 生物群系读写：`LoadBiomes` / `SaveBiomes`
- 方块实体 NBT 读写：`LoadNBT` / `SaveNBT`
- 自定义 delta update 读写
- 自定义时间戳读写
- 自定义子区块 blob hash 读写

# 文件系统支持

## 普通目录

```go
db, err := world.Open("/path/to/world", nil, table)
```

`world.Open` 使用系统文件系统，行为等同于传统目录形式的 Bedrock 世界读写。

## afero 文件系统

```go
fs := afero.NewMemMapFs()
db, err := world.OpenWithFileSystem(fs, "/world", nil, table)
```

`OpenWithFileSystem` 会让以下内容都走传入的 `afero.Fs`：

- `level.dat`
- `levelname.txt`
- `db/` 下的 LevelDB 文件

LevelDB 通过 `world/storage` 包适配到 `afero.Fs`。

## zipfs

```go
db, err := world.OpenZip("/path/to/world.mcworld", nil, table)
```

`OpenZip` 使用 `github.com/spf13/afero/zipfs` 打开压缩包，因此它是只读的。

需要注意：

- `afero/zipfs` 不支持写入。
- `OpenZip` 会使用只读 LevelDB 选项。
- `CloseWorld` 在只读模式下不会更新 `level.dat` 和 `levelname.txt`。
- 如果需要修改 zip 世界，应先解包到可写文件系统，修改后再重新打包。

# 快速上手

下面示例创建或打开一个世界，在主世界 `(0, 0)` 区块的本地坐标 `(1, 64, 1)` 写入钻石块并保存。

```go
package main

import (
	"log"

	"github.com/EmptyDea-Team/bedrock-world-operator/block"
	"github.com/EmptyDea-Team/bedrock-world-operator/chunk"
	"github.com/EmptyDea-Team/bedrock-world-operator/define"
	"github.com/EmptyDea-Team/bedrock-world-operator/world"
)

func main() {
	table := block.NewBlockRuntimeIDTable(true)
	dimension := define.Dimension(define.DimensionIDOverworld)
	chunkPos := define.ChunkPos{0, 0}

	db, err := world.Open("/path/to/world", nil, table)
	if err != nil {
		log.Fatal(err)
	}
	defer db.CloseWorld()

	c, exists, err := db.LoadChunk(dimension, chunkPos)
	if err != nil {
		log.Fatal(err)
	}
	if !exists {
		c = chunk.NewChunk(table.AirRuntimeID(), dimension.Range())
	}

	runtimeID, found := table.StateToRuntimeID("minecraft:diamond_block", map[string]any{})
	if !found {
		log.Fatal("cannot resolve minecraft:diamond_block")
	}

	c.SetBlock(1, 64, 1, 0, runtimeID)
	if err := db.SaveChunk(dimension, chunkPos, c); err != nil {
		log.Fatal(err)
	}
}
```

使用 `afero`：

```go
fs := afero.NewMemMapFs()
db, err := world.OpenWithFileSystem(fs, "/world", nil, table)
```

只读打开 zip / mcworld：

```go
db, err := world.OpenZip("/path/to/world.mcworld", nil, table)
```

# 重要限制

- `OpenZip` 是只读打开，不支持保存回 zip。
- `afero/zipfs` 本身不允许 `Create`、`Mkdir`、`OpenFile` 写模式、`Remove`、`Rename`。
- 如果 `key` 非空，长度必须为 16 字节。
- 当前 `block_states.nbt` 是嵌入式数据，修改方块状态表需要重新生成或替换相关资源。
- `chunk.CurrentBlockVersion` 当前表示 `1.21.1.0`。
- `worldswitcher` 目前通过 `go.mod` 的本地 `replace` 指向 `../worldswitcher`。
- 未实现的 Bedrock 数据域不会被自动补齐，例如玩家数据、生物数据等。

# 模块与依赖

当前模块：

```text
github.com/EmptyDea-Team/bedrock-world-operator
```

主要依赖：

- `github.com/df-mc/goleveldb`
- `github.com/sandertv/gophertunnel`
- `github.com/spf13/afero`
- `github.com/EmptyDea-Team/worldswitcher`

本地开发时需要确保 `../worldswitcher` 存在，或自行调整 `go.mod` 中的 `replace`。

# 许可证

本项目依照 [MIT LICENSE](./LICENSE) 许可证进行许可和授权。
