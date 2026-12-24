# 85 — 扩 Note margin 时手写批注与印刷字都不动（同原点）

> 状态：✅ 已实现 · 12-24
> 分支：`feat/plan76-comfort`
> 起因：2026-12-23 用户反馈「改为两边扩展之后，写的字又在跟着扩展动了」；12-24 讨论确定「用跟印刷体字同样的算法」，否决 83 号 A′「换锚点」
> 关联：`plans/03-PDF导入留白批注.md`、`plans/83-扩-margin-时手写字不动.md`（已否决）、commit `2ce6e30`（方案 A，已被本方案替换）

---

## 一、两个概念的区别

| | ① 锚在印刷字体上（方案 A / A′） | ② 跟印刷字体同样的算法（本方案） |
|---|---|---|
| 操作对象 | 相机 `off.X`（屏幕偏移） | 内容：批注的页内坐标原点 |
| 改了什么 | 只改视野，不改元素相对页的位置 | 让批注与 PDF 印刷字共享 `PDFLeftMargin` |
| 效果 | 只能保住一方：A 保印刷字、手写左移 `ΔW/2`；A′ 保手写、印刷字右移 `ΔW/2` | 双方同步，屏幕净变化均为 0，相对位置恒定 |

根因是两者的**页内坐标对 margin 的变化率不同**：印刷字 `x = left + pdfX`（`left = PDFLeftMargin = (W − pdfW)/2`，随 margin 变 `+ΔW/2`），手写等批注原本是裸 `ink.x`（不变）。单一 `off.X` 无法同时抵消两种变化率。

## 二、原理与公式

默认居中 `off.X = (V − contentW·scale)/2`，`pageOrigin.X = (contentW − W)/2`。令批注与印刷字同用 `left` 偏移后，任意内容的屏幕 x：

```
屏幕x = off.X + (pageOrigin.X + left + x)·scale
      = (V − contentW·s)/2 + ((contentW − W)/2 + (W − pdfW)/2 + x)·s
      = (V − pdfW·s)/2 + x·s
```

`contentW`、`W`、`PDFMargin` 全部消去 ⇒ **与 margin 无关**，且批注与印刷字的相对距离 `(left + ink.x) − (left + pdfX) = ink.x − pdfX` 恒定。因此**不需要任何锚点**（`pdfPin` 删除），拖动、松手、⌘Z/⇧⌘Z 全都不跳。

数值（margin 0→0.5，`pdfW=1000`，`ΔW=500`）：`off.X` 变 −250，印刷字页内 +250，批注页内 +250 ⇒ 两者净变化 0。

## 三、改动清单

| 层 | 文件 / 位置 | 做法 |
|---|---|---|
| 内容原点 | `internal/canvas/canvas.go` 新增 `inkOrigin(i)` | `pageOrigin(i) + (PDFLeftMargin, 0)`；非 PDF 页 `left=0` 时恒等 |
| 坐标换算 | `canvas.go` `pageAt` / `local` / `toScreen` / `PageToScreen` | 用 `inkOrigin`；`pageAt` 页框命中仍用 `pageOrigin` |
| 墨迹渲染 | `canvas.go` `drawPageVisible` | `ch.call` 包 `op.Affine(...).Offset(left, 0)`，chunk 可见性判断加 `left`；`pdfbg.go` 背景自身的 `left` 不动 |
| 页内浮层 | `canvas.go` `Layout` 中 `drawFound`/`drawOverlay`/`drawFlashes`/`drawItemFX` | 同包一层 `Offset(left, 0)` |
| 导出 | `internal/export/final.go` `overlay()` + `shiftOverlayX` | `pdf.Merge` 把原 PDF 右移 `LeftMargin`，overlay 的 Fills/Lines/Texts/Images（含 `Text.Centre`）全部 x 加 `LeftMargin` |
| 锚点清理 | `canvas.go`、`internal/ui/clicks.go` | 删 `pdfPin`、`PinPDFCentre`、`ReleasePDFCentre` 与调用 |
| 作用范围 | `internal/ui/app.go` `applyFormatOn`/`applyPDFMargin`、`ui/clicks.go` | Note margin 滑块始终作用于**整个文档的全部 PDF 页**，一次撤销步；不受面板「This page / All pages」影响，非 PDF 页不动（12-24 用户补充要求） |
| 测试 | `canvas/pdfmargin_test.go`、`ui/pagemargin_keep_test.go`、`export/pdfmargin85_test.go` | 印刷字/手写屏幕不动、命中往返、非 PDF 恒等、导出四类元素偏移、撤销重做、全文档多页同步 |

**保留纸面坐标的地方**（不应加 `left`）：`ViewCenter`（缩略图标记）、`applyPendingView`（阅读位置恢复）、`find.go` 的 `scrollToBox`/`CentreOnPoint`（搜索框/缩略图点击传入的已是页坐标）、`Layout` 的页框可见性与阴影。

## 四、边界与兼容

- **按页生效，不按文档**：判据 `Background.Type == "pdf" && PDFMargin > 0`（`xopp.go:88-98, 334-335`）。纯笔记/图片背景页 `left ≡ 0`，渲染/命中/导出都是恒等变换，无需任何代码分支或迁移。混合文档只影响其中 PDF 页，公式对任意 `contentW` 成立。
- **语义**：页内存储坐标 x=0 从「页左缘」改为「PDF 左缘」，即批注锚在印刷内容上而非纸的外框上。扩 margin = 只加宽两侧空白。
- **老文件**：本次用户确认 PDF 标注文件极少，**不做迁移**。若将来需要，使用仓库外的一次性离线脚本，对含 `PDFMargin>0` 的 PDF 页把所有元素 x 减该页 `PDFLeftMargin`，校验后切换新版；主程序不留任何兼容分支或迁移代码。迁移前后的文件不可混用新旧版本打开。

## 五、自检与已知问题

- `go build ./...` 全绿；`go test ./internal/... -count=1` 中 `canvas`、`export`、`document` 等包全绿，`ui` 新增 `TestNoteMarginKeepsPrintedWordsAndInkStill` 通过。
- 清理了分支上引用已删字段、无法编译的 15 个历史调试/过时测试文件（如 `SetPanX`/`PanX`、`PinPDFCentre`、`pdfComfortB`）。
- **已知既有测试竞态**：`go test ./internal/...` 全量跑时 `ui` 有 4 个 PDF 测试因 `TestDbg22...` 临时改 `HOME` 污染全局 pdfium wasm 缓存路径而失败；单独复跑这 4 个全过，与本次改动无关。

## 六、回滚

`git revert` 本次提交即可恢复；如需恢复方案 A 的 `pdfPin`，也可从 `2ce6e30` 取回。
