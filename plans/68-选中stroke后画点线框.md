# 方案 68 — 选中 stroke 后，外面四条边包一圈 dotted 虚线框

> 状态：✅ **完成 · 2026-12-19**
> 触发：用户（12:08）「当 stroke 被矩形区域选中后，外面四条边包一圈虚线，dotted的虚线。写入 68 号更新。」
> 关联：方案 20（套索/选中框改点线）、方案 27（当时删掉了选中框点线、只留手柄）、方案 62（矩形选区：起笔/停笔矩形）。

## 一、需求

当 stroke（笔迹）被（矩形区域）选中后，在选区外面画一圈 **dotted 点线框**——就是选区框的四条边，点线由圆点组成（`dottedPolyline` / `dotCenters`，方案 20 的实现）。

方案 27 曾把选中框的 dotted 边框删掉、只留手柄；本方案把它**加回来**，但只对「选区里含 stroke」的选区显示。

## 二、实现（`internal/canvas/tools.go`）

1. 新增 `func (c *Canvas) selectionHasStroke() bool`：遍历 `c.sel.items`，是否有 `*document.Stroke`。（nil 选区、纯文字/图片/表格选区 → false。）
2. 在 `drawSelectionChrome()` 里，`r := c.selScreenRect()` 之后：

```go
if c.selectionHasStroke() {
    dottedPolyline(gtx, []f32.Point{
        f32.Pt(float32(r.Min.X), float32(r.Min.Y)),
        f32.Pt(float32(r.Max.X), float32(r.Min.Y)),
        f32.Pt(float32(r.Max.X), float32(r.Max.Y)),
        f32.Pt(float32(r.Min.X), float32(r.Max.Y)),
    }, true, 2)
}
```

- **坐标系**：`drawSelectionChrome` 里是屏幕 px（未 push page transform），所以点直径直接用 `2`（px），**不要**除 `c.scale`（和方案 20 一致）。
- 矩形的四角来自 `selScreenRect()`（选区包围盒，旋转时是轴对齐包围盒），所以旋转/缩放/拖动时框跟着选区走。
- `dottedPolyline`（`canvas.go`）与 `dotCenters` 原样复用，没有新写点线算法。
- 其它手柄（四角、边手柄、旋转旋钮、顶点/弯曲手柄）全部不动。
- 只影响编辑期辅助显示，不进导出/存盘。

## 三、测试

- 新增 `internal/canvas/selbox68_test.go`：
  - `TestSelectionHasStroke`：nil 选区 false；含 stroke 选区 true；纯文字选区 false；stroke+文字混合选区 true。
  - `TestSelectionOutlineDots`：`selScreenRect` 的四角走 `dotCenters(closed=true, w=2)`，四条边上都有点且都在矩形内。
- `go build ./internal/... ./cmd/...` 通过；`go test ./internal/... -count=1` 全绿（仅 `ld: duplicate -lobjc` 警告）。

## 四、如何验收

`go run ./cmd/dot` → V（选择）工具 → 用套索/矩形框选一块含笔迹的区域 → 选区四周出现一圈点线框（dotted），四角/边手柄和旋转旋钮照旧；只选文字时没有这圈框。

## 五、补充（13:15）：静止显示、运动隐藏

- 用户：「当元素被选中的时候，分两种情况显示 dot 框，分别是静止和运动：静止的时候，显示 dotted 的框；运动的时候，不显示 dotted 框。」
- 改动（`internal/canvas/tools.go`）：
  - 新增 `selectionMoving(handleDragging bool) bool`：`c.gesture == gMove || handleDragging`（handleDragging 来自 `c.dragging()`，覆盖 gScale/gStretch/gRotate/gVertex/gBend/gConnect）。
  - `drawSelectionChrome` 的绘制条件改为 `if c.selectionHasStroke() && !c.selectionMoving(dragging)` —— 静止（gesture==gNone）显示 dotted 框；拖动整体（gMove）或拖手柄缩放/拉伸/旋转/顶点/弯曲/连线时隐藏。
  - 与选区无关的手势（如用笔画线 gInk）不算「运动」，不隐藏框。
- 测试：`selbox68_test.go` 新增 `TestSelectionMovingHidesDottedBox`（gNone→false；gMove→true；gScale/gRotate/gStretch/gVertex/gBend/gConnect→true；gInk→false）。全量测试与构建通过。
