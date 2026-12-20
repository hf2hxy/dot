# 方案 51 — Ruled / Lined 横线纸的横线由蓝色改为淡灰色

> 状态：✅ **已完成（2026-12-18）**
> 需求原话：「下一版更新，把这个横向的条纹 Ruled 和 lined 纸张切换成淡灰色，我不想看见这个蓝色。」（附截图：深色纸上蓝灰色横线）
> 关联：`internal/document/ruling.go` 的 `Page.RulingIn`（页面上的纸张线）；`internal/ui/panels.go` 的 `paperTile`（页面设置面板里的纸张样式小预览）。

## 一、改法（已落地）

| 位置 | 改动 |
|---|---|
| `internal/document/ruling.go` | Ruled/Lined 使用的线色：浅色纸 `{0x40,0xa0,0xff}`（亮蓝）→ **`{0xbd,0xbd,0xbd}` 淡灰**；深色纸 `{0x3a,0x5a,0x80}`（蓝灰）→ **`{0x6a,0x6a,0x6e}` 淡灰**。Graph 的线色不变（仍用原 `grey`：浅 `{0xbd,0xbd,0xbd}` / 深 `{0x40,0x40,0x40}`）。 |
| `internal/ui/panels.go` | `paperTile` 里小预览的横线色同步：浅 `{0x40,0xa0,0xff,0xb0}` → `{0xbd,0xbd,0xbd,0xb0}`；深 `{0x80,0x80,0x90,0xb0}` → `{0x6a,0x6a,0x6e,0xb0}`。 |

说明：
- 只改 **Ruled/Lined 的横线**；`StyleLined` 左侧的**竖边距线**（`MarginColor` 粉红）未动——如果也要改灰，告诉一声。
- 点阵 `StyleDotted` 的圆点色未动（深色纸上是浅灰点）。
- `go build ./...` + `go test ./internal/...` 全绿（无测试断言旧蓝色）。
