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

- [项目定位](#项目定位)
- [相对上游的主要改动](#相对上游的主要改动)
- [核心能力](#核心能力)
- [打开世界](#打开世界)
- [遍历区块](#遍历区块)
- [读写区块](#读写区块)
- [文件系统与 zip 支持](#文件系统与-zip-支持)
- [模块说明](#模块说明)
- [兼容性与限制](#兼容性与限制)
- [许可证](#许可证)

# 项目定位

**Bedrock World Operator** 是一个基于 Go 的 Minecraft Bedrock Edition 世界存档操作库，用于读取和写入 Bedrock 世界目录中的 `level.dat` 与 LevelDB 数据。

本仓库是基于 `TriM-Organization/bedrock-world-operator` fork 后的定制版本。上游项目主要面向“Go 底层实现 + Python 动态库调用”的使用方式；本 fork 将 Go API 作为主要入口，并围绕自定义文件系统、压缩世界读取和区块遍历做了增强。

本项目仍然保留上游的核心世界数据模型，包括区块、子区块、生物群系、方块实体 NBT、方块状态表和 Bedrock 磁盘端编码逻辑。

# 相对上游的主要改动

本 fork 重点新增和调整了以下能力：

- 将 Go 库接口作为主要使用方式，保留并整理世界打开、读取、保存和关闭流程。
- 引入 `github.com/spf13/afero` 作为文件系统抽象，世界数据不再强绑定到操作系统目录。
- 新增 `world.OpenWithFileSystem`，允许调用方传入任意 `afero.Fs`。
- 新增 `world/storage`，把 `afero.Fs` 适配为 `goleveldb/storage.Storage`，使 LevelDB 文件也能走自定义文件系统。
- 扩展 `level.dat` 与 `levelname.txt` 的读写流程，使其与 `afero.Fs` 保持一致。
- 新增 `world.OpenZip`，基于 `afero/zipfs` 只读打开 `.zip` / `.mcworld` 世界。
- `OpenZip` 会兼容压缩包中缺失显式目录项的情况，例如只有 `db/CURRENT` 而没有 `db/` 目录项的 mcworld。
- 只读世界关闭时不会写回 `level.dat` 或 `levelname.txt`，避免 zipfs 等只读文件系统报错。
- 新增 LevelDB key-only 遍历接口 `ForEachKey`，用于只遍历 key，避免读取 value。
- 新增 `Dimensions`，可从数据库 key 中快速判断世界包含哪些维度。
- 新增 `ChunkPositions`，可从数据库 key 中收集所有存在的区块坐标，并按维度返回。

# 核心能力

当前已实现的标准 Bedrock 世界操作包括：

- 读取和保存完整区块：`LoadChunk` / `SaveChunk`
- 读取和保存区块 payload：`LoadChunkPayloadOnly` / `SaveChunkPayloadOnly`
- 读取和保存子区块：`LoadSubChunk` / `SaveSubChunk`
- 读取和保存生物群系：`LoadBiomes` / `SaveBiomes`
- 读取和保存方块实体 NBT：`LoadNBT` / `SaveNBT`
- 读取和保存 `level.dat`
- 查询世界中存在的维度：`Dimensions`
- 查询世界中存在的区块坐标：`ChunkPositions`

当前保留的扩展能力包括：

- delta update
- 区块时间戳
- delta update 时间戳
- 子区块 blob hash

# 打开世界

所有世界打开方式都需要显式传入 `BlockRuntimeIDTable`。通常可以使用：

```go
table := block.NewBlockRuntimeIDTable(true)
```

## 打开普通目录世界

```go
db, err := world.Open("path/to/world", nil, table)
if err != nil {
	log.Fatal(err)
}
defer db.CloseWorld()
```

`world.Open` 使用操作系统文件系统，适合直接操作已解包的 Bedrock 世界目录。

## 使用 afero 文件系统打开世界

```go
fs := afero.NewOsFs()

db, err := world.OpenWithFileSystem(fs, "path/to/world", nil, table)
if err != nil {
	log.Fatal(err)
}
defer db.CloseWorld()
```

`OpenWithFileSystem` 会通过传入的 `afero.Fs` 访问以下内容：

- `level.dat`
- `levelname.txt`
- `db/` 下的 LevelDB 文件

这适用于内存文件系统、路径包装文件系统、只读文件系统、虚拟文件系统或业务侧自定义存储后端。

## 打开 mcworld / zip 世界

```go
db, err := world.OpenZip("world.mcworld", nil, table)
if err != nil {
	log.Fatal(err)
}
defer db.CloseWorld()
```

`OpenZip` 基于 `afero/zipfs`，因此只能读取，不能保存修改回 `.mcworld` 或 `.zip`。

如果需要修改压缩世界，应先解包到可写文件系统，完成保存后再重新打包。

# 遍历区块

## 获取所有维度

```go
dimensions, err := db.Dimensions()
if err != nil {
	log.Fatal(err)
}

for _, dimension := range dimensions {
	fmt.Println(dimension)
}
```

`Dimensions` 只遍历 LevelDB key，并且只识别区块版本 key。它不会读取 value，也不会解码区块，适合用最低成本判断一个世界包含哪些维度。返回结果会按维度 ID 升序排序。

## 获取所有区块坐标

```go
positionsByDimension, err := db.ChunkPositions()
if err != nil {
	log.Fatal(err)
}

overworld := define.Dimension(define.DimensionIDOverworld)
for _, pos := range positionsByDimension[overworld] {
	fmt.Println(pos)
}
```

`ChunkPositions` 会遍历 LevelDB key 并从版本 key 中提取区块坐标，返回值类型为：

```go
map[define.Dimension][]define.ChunkPos
```

返回结果不会排序。如果调用方需要稳定顺序，应在业务层自行排序。

## 只遍历 LevelDB key

```go
err := db.ForEachKey(func(key []byte) error {
	// 这里只读取 key，不读取 value。
	return nil
})
```

`ForEachKey` 适合扫描数据库结构、收集区块坐标或做轻量统计。它不会主动读取 value，比遍历 key-value 更适合这类场景。

# 读写区块

下面示例打开一个目录世界，并在主世界 `(0, 0)` 区块的本地坐标 `(1, 64, 1)` 写入钻石块。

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

# 文件系统与 zip 支持

## `world/storage`

`world/storage` 是本 fork 新增的 LevelDB storage 适配层。它把 `afero.Fs` 转换为 `goleveldb` 可使用的 `storage.Storage`，从而让 LevelDB 的 `CURRENT`、`MANIFEST`、`.log`、`.ldb` 等文件全部通过同一个文件系统抽象访问。

这也是 `OpenWithFileSystem` 和 `OpenZip` 能正常工作的基础。

## zipfs 只读行为

`afero/zipfs` 本身是只读文件系统，不支持：

- 创建文件
- 写入文件
- 删除文件
- 重命名文件
- 创建目录

因此 `OpenZip` 会以只读 LevelDB 选项打开世界。调用方应只使用读取接口，例如 `ChunkPositions`、`LoadChunk`、`LoadSubChunk`、`LoadNBT` 等。

## mcworld 目录项兼容

部分 `.mcworld` 压缩包只包含 `db/CURRENT`、`db/MANIFEST-...`、`db/000001.log` 等文件，但没有显式的 `db/` 目录项。

`OpenZip` 会在内存中补齐这些缺失的目录项，再交给 `afero/zipfs` 使用。这个过程不会修改原始压缩包。

# 模块说明

当前模块路径：

```text
github.com/EmptyDea-Team/bedrock-world-operator
```

主要包：

- `block`：方块状态表、运行时 ID 表、方块状态与 runtime ID 转换。
- `chunk`：区块、子区块、磁盘端编码和网络端编码。
- `define`：维度、区块坐标、子区块坐标、方块状态等基础定义。
- `world`：Bedrock 世界打开、读取、保存和关闭。
- `world/define`：世界数据库 key 类型等定义。
- `world/leveldat`：`level.dat` 编解码。
- `world/storage`：`afero.Fs` 到 LevelDB storage 的适配。

主要依赖：

- `github.com/df-mc/goleveldb`
- `github.com/sandertv/gophertunnel`
- `github.com/spf13/afero`
- `github.com/EmptyDea-Team/worldswitcher`

# 兼容性与限制

- `OpenZip` 只能读取，不能把修改保存回 `.zip` 或 `.mcworld`。
- 使用只读文件系统时，不应调用保存类接口。
- `key` 非空时长度必须为 16 字节。
- 本项目不包含网易存档解密实现。
- 当前未完整覆盖玩家数据、生物实体数据等所有 Bedrock 数据域。
- 方块运行时 ID 表需要由调用方显式创建并传入。
- 如果替换方块状态资源，需要重新构建或更新相关嵌入资源。

# 许可证

本项目依照 [MIT LICENSE](./LICENSE) 许可证进行许可和授权。
