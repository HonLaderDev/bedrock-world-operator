<h1 align="center">Bedrock World Operator</h1>
<h3 align="center">Minecraft Bedrock Edition 世界存档操作库</h3>

<p align="center">
  <img src="https://forthebadge.com/images/badges/built-with-love.svg">
</p>

[go]: https://img.shields.io/badge/go-1.24-00ADD8?style=for-the-badge
[license]: https://img.shields.io/badge/LICENSE-MIT-228B22?style=for-the-badge

[![][go]](https://go.dev/)<br/>
[![][license]](LICENSE)<br/>

# 目录

- [项目说明](#项目说明)
- [Fork 版本改动](#fork-版本改动)
- [新增功能](#新增功能)
- [核心能力](#核心能力)
- [文件系统支持](#文件系统支持)
- [快速上手](#快速上手)
- [限制说明](#限制说明)
- [模块说明](#模块说明)
- [许可证](#许可证)

# 项目说明

**Bedrock World Operator** 是一个基于 Go 实现的 Minecraft Bedrock Edition 世界存档操作库。

本项目基于上游 `TriM-Organization/bedrock-world-operator` fork 后继续维护，并根据当前使用场景进行了定制化改造。原项目主要面向“Go 底层实现 + Python 动态库调用”的形态；本 fork 更偏向在 Go 项目中直接作为库使用。

本库主要用于操作 Bedrock 世界目录中的 LevelDB 数据，包括区块、子区块、生物群系、方块实体 NBT 和部分扩展数据。

# Fork 版本改动

相对上游版本，本 fork 主要做了以下调整：

- 保留核心 Go 世界读写能力，并将 Go API 作为主要使用入口。
- 引入 `github.com/spf13/afero` 文件系统抽象，使世界数据不再只能从操作系统文件目录中读取。
- 为 LevelDB 增加 `afero.Fs` 适配层，使 `db/` 目录下的 LevelDB 文件也可以走自定义文件系统。
- 扩展 `level.dat` 读写逻辑，支持从 `afero.Fs` 读取和写入。
- 增加 `world.OpenWithFileSystem`，允许调用方传入自定义文件系统。
- 增加 `world.OpenZip`，基于 `afero/zipfs` 只读打开 `.zip` / `.mcworld` 世界。
- 调整只读世界关闭逻辑，避免只读模式下写回 `level.dat` 和 `levelname.txt`。
- 保留动态 `BlockRuntimeIDTable` 使用方式，调用方需要显式传入方块运行时 ID 表。

# 新增功能

## 自定义文件系统打开世界

```go
db, err := world.OpenWithFileSystem(fs, "/world", nil, table)
```

该接口会将以下文件统一映射到传入的 `afero.Fs`：

- `level.dat`
- `levelname.txt`
- `db/` 下的 LevelDB 文件

这使得世界可以存放在内存文件系统、路径代理文件系统、嵌入式文件系统包装层或其他实现了 `afero.Fs` 的后端中。

## zip / mcworld 只读打开

```go
db, err := world.OpenZip("world.mcworld", nil, table)
```

`OpenZip` 使用 `github.com/spf13/afero/zipfs` 打开压缩包，因此它是只读接口。它适合读取 `.zip` 或 `.mcworld` 中的世界数据，不适合直接保存修改。

如果需要修改压缩世界，应先解包到可写文件系统，完成修改后再重新打包。

## afero LevelDB storage

新增 `world/storage` 包，用于把 `afero.Fs` 适配为 `goleveldb` 所需的 `storage.Storage`。

这部分能力是 `OpenWithFileSystem` 的基础。没有该适配层时，即使 `level.dat` 可以通过自定义文件系统访问，LevelDB 仍然只能访问真实文件系统。

# 核心能力

已实现的数据读写能力包括：

- 区块：`LoadChunk` / `SaveChunk`
- 子区块：`LoadSubChunk` / `SaveSubChunk`
- 生物群系：`LoadBiomes` / `SaveBiomes`
- 方块实体 NBT：`LoadNBT` / `SaveNBT`
- 自定义 delta update
- 自定义时间戳
- 自定义子区块 blob hash

主要包说明：

- `block`：方块状态表、运行时 ID 表、方块状态与 runtime ID 转换。
- `chunk`：区块、子区块、磁盘端编码和网络端编码。
- `define`：维度、区块坐标、子区块坐标、方块状态等基础定义。
- `world`：Bedrock 世界打开、读取、保存和关闭。
- `world/leveldat`：`level.dat` 编解码。
- `world/storage`：`afero.Fs` 到 LevelDB storage 的适配。

# 文件系统支持

## 普通目录

```go
db, err := world.Open("path/to/world", nil, table)
```

`world.Open` 使用操作系统文件系统，适用于传统目录形式的 Bedrock 世界。

## afero 文件系统

```go
fs := afero.NewMemMapFs()
db, err := world.OpenWithFileSystem(fs, "/world", nil, table)
```

适用于需要自定义存储后端的场景。

## zipfs

```go
db, err := world.OpenZip("world.mcworld", nil, table)
```

`OpenZip` 使用 `afero/zipfs`，当前仅支持读取。

# 快速上手

下面示例打开或创建一个世界，并在主世界 `(0, 0)` 区块的本地坐标 `(1, 64, 1)` 写入钻石块。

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

	db, err := world.Open("path/to/world", nil, table)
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

# 限制说明

- `OpenZip` 是只读接口，不能保存修改回 zip 或 mcworld。
- `afero/zipfs` 本身不支持写入、删除、重命名和创建目录。
- `key` 非空时长度必须为 16 字节。
- 当前不提供网易存档解密能力。
- 当前未覆盖玩家数据、生物数据等完整 Bedrock 数据域。
- 修改方块状态资源后需要重新构建或替换嵌入资源。
- 依赖中的 `worldswitcher` 可根据实际项目环境调整来源。

# 模块说明

当前模块路径：

```text
github.com/EmptyDea-Team/bedrock-world-operator
```

主要依赖：

- `github.com/df-mc/goleveldb`
- `github.com/sandertv/gophertunnel`
- `github.com/spf13/afero`
- `github.com/EmptyDea-Team/worldswitcher`

# 许可证

本项目依照 [MIT LICENSE](./LICENSE) 许可证进行许可和授权。
