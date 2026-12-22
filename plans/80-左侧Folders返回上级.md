# 方案 80 — 左侧 Folders 列加「返回上级」，进出都在左侧同一位置

> 状态：✅ 已实现 · 2026-12-21（`homeSide` 的 `sideFolders` 子目录时最前插「Up one level」行、`sideUpBtn` 独立 clickable 走 `folderClicks` 同 `upBtn` 逻辑；测试 `plan79_80_test.go` `TestSideFoldersUpRow80`）
> 触发：用户（21 Dec 19:17）「我在 Folders 里面一层一层选下去之后，返回要到右边笔记本列表界面一层一层返回，很不方便。我希望在 Folders 里面点了之后，还是能在原相同的位置返回回来」；选方案 A（左侧列顶部加「返回上级」一行）。
> 关联：`internal/ui/home_side.go:211-228` `sideFolders`、`home_folders.go:54-73` `folderClicks`（`h.upBtn`）、`home.go:623-633` `openFolder`、`home_folders.go:39-51` `homeCrumbs`（层级深度）、`home_folders.go:186-199` `homePath`（现有右侧 Back/面包屑，不动）。

## 一、现状与问题

- 左侧 Folders 列 = `sideFolders`，只渲染**当前目录的直接子文件夹**（`h.folders`，来自 `os.ReadDir(当前目录)`）。
- 进入子目录后，上一级从左侧列表里消失 → 左侧没有返回入口。
- 返回只能靠右侧 `homePath`（`Back` 按钮 `h.upBtn` + 面包屑，`home_folders.go:186-199`）——在右侧笔记本列表区域顶部，所以用户要「到右边去一层层返回」。

## 二、方案 A（已选）：左侧列顶部加「↑ 返回上级」一行

- 在 `sideFolders` 的 `parts` **最前面**插入一行「↩ 返回上级」（或「↑ 上级：<父目录名>」），仅当 `len(a.homeCrumbs()) > 1`（即在子目录里）时出现；回到根（`homeCrumbs` 长度 == 1）就不显示。
- 点击 → `a.openFolder(filepath.Dir(a.homeDir()))`（与现有 `h.upBtn` 的逻辑一致，`home_folders.go:62-64`）。
- 行样式复用 `sideRow` + 一个 icon（`gUndo`/`gLeft` 之类现有 glyph），点击用现有 `h.upBtn` 或新增一个 `widget.Clickable`（复用 `h.upBtn` 最简单——注意 `upBtn` 同时在右侧 `homePath` 用；两个都渲染的帧里同一个 clickable 只能一个点，所以建议**新增独立 clickable** `sideUpBtn` 避免抢点击）。
- 位置：Folders 标题 `sideFoldersHeading` 之后、子文件夹列表之前 —— 用户下潜/返回都在左侧同一列同一位置点。

## 三、交互细节

- 根目录时不显示该行（没上级）；子目录里显示，点一次退一层，可连续点。
- 左侧目录列表本身语义不变（仍是当前层的子文件夹），只是前面多了返回上级入口。
- 右侧 `homePath` 的 Back/面包屑保留不动（两条路都在，互不影响）。

## 四、实现落点

- `internal/ui/home.go`：`homeState` 加 `sideUpBtn widget.Clickable`（或复用 `h.upBtn` 但需处理两处渲染的点击归属，推荐新增字段）。
- `internal/ui/home_side.go` `sideFolders`：开头当 `len(a.homeCrumbs()) > 1` 时 append 一行（`sideRow(gtx, &h.sideUpBtn, gUndo/gLeft, "Up one level", false, sideLook{})`）。
- `internal/ui/home_folders.go` `folderClicks`（或 `homeClicks`）：`if h.sideUpBtn.Clicked(gtx) { a.openFolder(filepath.Dir(a.homeDir())); return }`。

## 五、验收

1. 左侧 Folders 进入 `A` → `A/B` → `A/B/C` 后，左侧列顶部出现「返回上级」，点一次回 `A/B`、再点回 `A`、再点回根；回到根时该行消失。
2. 点击不会误触右侧 `upBtn`/面包屑（各自独立 clickable）。
3. 右侧 `Back`/面包屑仍正常工作。
4. 左列「当前层子文件夹」列表行为不变（新建文件夹的 `+` 仍在标题行，`folderNameField` 仍可用）。
5. `go build ./...` 通过；`go test ./internal/ui/ -count=1` 全绿；新增小测：子目录时 `sideFolders` 含返回行、根目录不含。

## 六、文件清单

- 改：`internal/ui/home.go`（加 `sideUpBtn` 字段）、`internal/ui/home_side.go`（`sideFolders` 插返回行）、`internal/ui/home_folders.go`（`folderClicks` 处理 `sideUpBtn`）
- 不动：`homePath`（右侧）、`openFolder`、`homeCrumbs`
