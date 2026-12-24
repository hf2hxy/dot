# 83 — 扩 Note margin 时手写的字也不动（双向扩展）

> 状态：❌ 已否决（12-24）— A′ 锚「页面左缘」只能保住手写字，PDF 印刷字因自带 `+PDFLeftMargin` 反而右移 `ΔW/2`。定稿改为 [85-PDF批注与印刷字同原点.md](85-PDF批注与印刷字同原点.md)：让批注与印刷字共享 `PDFLeftMargin`，两边都不动，且不需要锚点。
> 起因：2026-12-23 00:36 用户反馈「你改为两边扩展之后，写的字又在跟着扩展动了」
> 关联：`plans/03-PDF导入留白批注.md`、`plans/08-二次开发批次.md` 步骤 4 追加、commit `2ce6e30`（方案 A：拖动中锚定视野）

---

## 一、现象与原因（先把「谁跟着什么动」说清）

画布把页面画在哪：`pageOrigin(i).X = (contentW - W)/2`（`canvas.go`），`contentW = 最宽页的宽度`（`layoutPages`）。页宽 `W` 变了，页在屏幕上的左缘就动 `ΔW/2`。

方案 A（`2ce6e30`）只做了**拖动过程中**的视野锚定：

- `PinPDFCentre()` 记下「文档列中心 `contentW/2` 的屏幕 x」，`updateTransform` 里 `off.X = sx - docX·scale`。
- 拖动中，PDF 页的页左缘左移 `ΔW/2`、页内 PDF 因 `PDFLeftMargin = pdfW·margin/2` 右移 `+ΔW/2` ⇒ **PDF 字在屏幕上不动**。
- 手写的每一笔，页内坐标固定（笔落在哪就是哪），屏幕上位置 = `off.X + (pageOrigin.X + 笔.x)·scale`。拖动中 `off.X` 不动、`pageOrigin.X` 左移 ⇒ **手写字在拖动中也在左移**（`ΔW/2`）——只是 PDF 字不动，两者正好反向。
- 松手时 `ReleasePDFCentre()` 清掉锚点，回到 `<列居中>`：`pan.X = 0`，`off.X = (V - cw)/2`。**页面整体跳回居中** ⇒ PDF 字与手写字一起跳。

所以现在：拖 PDF 字不动、手写字动；松手后一起跳。用户要的是**两个都不动**。

---

## 二、目标（可验收）

1. 拖 Note margin 滑块时：**PDF 印刷字不动，手写的字（墨迹/高亮/图片/文本）也不动**；屏幕整页像素不横移。
2. 松手后（页宽已更新、撤销已记录）：画面不跳，保持松手前的一帧。
3. 只对 **PDF 页**生效（Note margin 本来就只在 PDF 背景上）；非 PDF 页/`allPages` 的批量扩宽不强求（见 §五）。
4. 不改 `document`/`pdf`/`export` 的数据语义：仍是左右对称 `W = pdfW·(1+m)`、`PDFLeftMargin = pdfW·m/2`；字框/导出/xopp 不变。
5. 不引入持久化的「页面偏移」字段（旧文件/旧版本打开行为不变）。

---

## 三、方案 A′（推荐）— 锚「页面左缘的屏幕 x」

### 3.1 想法

A 锚的是「列中心 `contentW/2`」。因为页宽变化时页左缘相对它移 `-ΔW/2`，所以锚列中心只能让 PDF 字不动。
A′ 改为**锚当前页的左缘**：记下页左缘的屏幕 x `sx`，之后 `off.X` 每帧按 `sx` 反算 —— 页左缘屏幕 x 恒等于 `sx`，页面不横移；页内一切内容（手写字、PDF 字、图、批注）相对页面的坐标都不变 ⇒ **屏幕上全都不动**。

### 3.2 公式

设锚定页宽 `W`（锚定期间变）、`contentW`、`scale`：

```
pageOrigin(i).X = (contentW - W)/2
屏左缘 X = off.X + pageOrigin(i).X * scale          （定义：= sx）
=> off.X = sx - (contentW - W)/2 * scale
```

`updateTransform` 锚定分支：

```go
if c.pdfPin != nil {
    p := c.Doc.Pages[c.pdfPin.page]
    offX := c.pdfPin.sx - (c.contentW-p.Width)/2*c.scale
    c.off = f32.Pt(offX, margin*2-c.clampPanY(c.pan.Y, margin, vh))
    return
}
```

`pan.X` 的夹紧在这条分支里不生效（同 A）——直接写 `off.X`，绕开 `clampPanX`。

### 3.3 生命周期（与 A 的差别就是「松手后不回到居中」）

| 时刻 | 动作 |
|---|---|
| 拖动开始（首次 `pdfMarginF.Update` 为真） | `PinPageLeft()`：`pan.X = 0` 让页面先居中，再取 `sx = (V - cw)/2 + (contentW - W)/2 * scale`，记 `page` |
| 拖动中，每帧 `applyFormat` 改 `W`/`margin` | `updateTransform` 按 §3.2 反算 `off.X`，页左缘钉在 `sx` |
| 松手（`applyFormat` 完成、`Release`） | **不回到居中**：把当前 `off.X` 换算成 `pan.X`（`pan.X = (V - cw)/2 - off.X`）并清 pin —— 之后走正常规则，画面保持。这个 `pan.X` 必然在 `±slack` 内（见 3.4），不会被夹掉 |
| `⌘Z` / `⇧⌘Z` 撤销/重做 margin | `App.undo()/redo()` 前后各取一次锚定页左缘的屏幕 x `sx`；执行 Undo/Redo 后若 `W` 变了，按 `off.X = sx - (contentW-W)/2·scale` 写回 `off.X` 并同步 `pan.X`（同 3.4） |

### 3.4 为什么松手后写 `pan.X` 就能保持

页宽 > 视口时 `slack = (cw - vw)/2 + margin`，页左缘在视口内 ⇒ `sx ∈ [0, vw]` ⇒ `pan.X = (vw - cw)/2 - off.X = (vw-cw)/2 - sx + (contentW-W)/2·scale`。
单页 `W = cw` 时 ≈ `(vw - W·s)/2 - sx + 0`；`|pan.X| ≤ slack` 成立（`(cw-vw)/2 + margin` 是允许区间）。页宽 < 视口时 `slack < 0` ⇒ 本来没有横向自由度（`pan.X = 0`），也无需锚定——这正好对应「页放得下时居中，手写字本也不动」的旧行为，**不受影响**。

### 3.5 落点（改哪些文件）

- `internal/canvas/canvas.go`
  - `pdfPin` 结构改为 `{sx float32; page int}`（原 `{sx, docX}`）。`docX` 不再需要（A 是锚列中心 `contentW/2`，A′ 锚页左缘、每帧按 `(contentW-W)/2` 重算）。
  - `PinPDFCentre()` → `PinPageLeft()`（保留旧名做别名也可，但建议改名更诚实）：`c.pan.X = 0; c.layoutPages();` 后取 `sx`（见 3.3）。
  - `ReleasePDFCentre()` → `ReleasePageLeft()`：`pan.X = (vw - cw)/2 - off.X`，清 pin。
  - `updateTransform`：锚定分支按 3.2。
  - 新增 `PageLeftScreenX(i int) float32`（给 `undo()`/`redo()` 与测试用）和 `AnchorPageLeft(sx float32, i int)`（撤销/重做后重新锚定，见 3.3 最后一行）。
- `internal/ui/clicks.go`：调用改名；`ReleasePageLeft` 仍在 `applyFormat` 之后。
- `internal/ui/app.go`：`undo()` / `redo()` 里加「margin 变化时保字不动」（3.3 最后一行）。**这一步可选**，见 §六 的拍板点。

### 3.6 多页（`allPages`）

`applyFormat` 会同时改多页（`scopePages()`）。`contentW` 变、每页的 `pageOrigin` 都变，锚定只让**当前页**不动，其它页会横移 `ΔW/2`。建议本次**只保当前页**；`allPages` 的批量扩宽在文档里注明「其它页跟随列居中调整」，或者干脆在 `allPages && 非当前页` 时不做特别处理（维持现在）。

### 3.7 测试

- `internal/canvas/panx_test.go`（改）：页 1000 → 1500、margin 0 → 0.5：
  - `PageToScreen(0, pt)` 对页内任意点（PDF 中点 + 一个手写点）屏幕 x 都不变；
  - `ReleasePageLeft()` 后再 `Layout` 两帧，仍不变（覆盖 3.4）；
  - 页仍是左右各 +250（`PDFLeftMargin=250`）。
- `internal/ui/pagemargin_keep_test.go`（改）：同上走 `applyFormat` 真实路径；再加 `undo()` / `redo()` 后字不动的断言。
- 回归：`go test ./internal/canvas/ ./internal/ui/ -count=1`；`go build ./...`。

---

## 四、备选方案 B — 手写墨迹跟着「漂」回去

margin 变宽时，把页内所有笔迹横向平移 `-ΔW/2`（`shiftItems`，与 `applyFormat` 里 unlimited→finite 同一机制），使笔迹在屏幕上与 PDF 一样不动。

- 优点：不改 `off`/`pan` 规则，不碰撤销问题；doc 坐标自洽（导出/字框/高亮一致）。
- 缺点：**改用户数据坐标**（老文件重新打开时笔迹相对页面的位置变了）、撤销链里多一批 item 位移、与「笔落在页内是固定」的契约冲突。**不推荐**。

---

## 五、不做 / 边界

- 不改 `document`/`pdf`/`export`（题 4）。
- 非 PDF 页的 `Note margin` 滑块本来就不显示（`if cur.Background.Type != "pdf"`）。
- 多页批量扩宽只保当前页（§3.6）。
- 缩放、滚动、加页、删页等其它操作不锚定（维持原行为）。

---

## 六、待拍板（选 A′ 后我按这个做）

1. 采用 **A′**？
2. 是否包含 §3.5 最后一条「`⌘Z`/`⇧⌘Z` 撤销重做 margin 时字也不动」？（做的话 `undo()/redo()` 需前后采样页左缘；不做则撤销时字会跳一次）
3. `allPages` 多页批量扩宽只保当前页，可以接受吗？

---

## 附：当前实现（`2ce6e30`）的关键代码位置

- `internal/canvas/canvas.go`：`pdfPin`、`PinPDFCentre`、`ReleasePDFCentre`、`updateTransform` 的 `pdfPin != nil` 分支。
- `internal/ui/clicks.go`：`pdfMarginF.Update` 首次为真时 `PinPDFCentre()`，松手 `applyFormat` 后 `ReleasePDFCentre()`。
- 症状的数值验证：页 1000、margin 0→0.5（ΔW=500）：拖动中页左缘左移 `ΔW/2 = 250`、PDF 右移 250 ⇒ PDF 字静止、手写字左移 250；松手 `ReleasePDFCentre` 后 `pan.X = 0` 恢复居中 ⇒ 页面回移 250，PDF 字与手写字同时跳 250。
