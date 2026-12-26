# 90 — 悬浮小窗（PiP）在 PDF 页上快照空白（非 PDF 页正常）

> 状态：✅ 已实现（PDF 图渲染 + 左偏修复）· 2026-12-25
> 触发：用户（25 Dec 22:33，附截图）「悬浮窗，我在 PDF 下悬浮出来的图片怎么是没有内容的？但是我记得我在非 PDF 环境下是悬浮出来是有效果的。你给我排查一下，出个方案。」
> 现象：PDF 页上 Shift 框选 → Float window，浮窗里只有白底、**没有印刷字**；非 PDF（solid / pixmap）页正常。
> 关联：`plans/78-选区浮动小窗.md`、`plans/85-PDF批注与印刷字同原点.md`、`internal/canvas/raster.go`（`pipRender`/`pipdraw`）、`internal/canvas/pdfbg.go`（`drawPDFBackground`/`wantPDF`/`syncPDFs`/`renderPDF`）、`internal/canvas/render.go`（`DrawBackgroundUnder`）

---

## 一、根因（已定位，代码层）

PDF 页的印刷字**不是页面 item**，而是画在一张共享位图缓存里的整页图：

- `pdfs.m[pdfKey{PDFPath, PDFPage}]` 存着 `e.img`（PDFium 渲染后 `inkOnClear` 的整页图）。
- `drawPDFBackground(ops, p)`（`pdfbg.go:208`）只是读这个缓存：`sz := img.Size(); if sz.X == 0 { return }` —— **缓存里没图就只画了白底**。
- 而这个缓存**只由画布自己**在 `Canvas.syncPDFs`（`pdfbg.go:165`，从 `Layout` 里 `defer c.syncPDFs(visible)`）调用 `c.wantPDF(key, c.scale)` 发起渲染；渲染完成后再 `p.Touch()` 让页面重录。

**pip 的渲染路径完全绕开了这条链**：

`pipWorker` → `pipRender` → `pipDrawPage` / `pipdraw`（`raster.go:228`）→ `DrawBackgroundUnder(ops, p, …)` → `drawPDFBackground`。
1. **没有人替 pip 请求 PDF 渲染**：`pipRender` 不调 `wantPDF` / `RenderPDFNow`，它拿到的 `p` 是 `p.Snapshot()`（只是页面结构拷贝，不含 PDF 图）。
2. 于是 `pdfs.m[pdfKey]` 里 `e.img` 要么为空（**从未渲染过**）、要么是画布别的 scale 下的旧图、要么早已被 `evictPDFs` 挤掉 → `sz.X == 0` → `drawPDFBackground` 直接 `return` → 快照只剩 `DrawBackgroundUnder` 先前填的**白底纸**。
3. 即便缓存里恰好有图，也还有一个**版本不同步**的问题：`pipRender` 用 `job.ver = p.Version` 判「要不要重烘」，但 PDF 图渲染完成时画布走的是 `p.Touch()`（改 `p.Version`）；pip 的 `pips.shot.ver` 若在 `Touch` 之前已记录，就不会重烘。
4. 非 PDF 页（solid 纸色/横线、pixmap、手写 ink）都在 `DrawBackgroundUnder`/`drawItem` 里直接画，**不依赖 `pdfs.m` 缓存** → 所以用户看到「非 PDF 正常」。

**一句话**：pip 只画了「PDF 背景的壳」，而壳里的整页位图从没被 pip 这条线请求/等待过。

## 二、方案

### 目标
PDF 页上 Float window 的快照与「主画布在同一区域看到的」一致：纸张 + PDF 印刷字 + 批注/文字/图片/高亮（含 85 号 `PDFLeftMargin`），不返回空白。

### 做法（推荐 A：让 pip 等 PDF 图就绪再烘）

在 `pipRender`（或 `PipImage` 发起 job 之前）对 PDF 页加一段「确保 PDF 图已渲染」：

```go
// raster.go pipRender（或 job 发起处）
if p.Background.Type == "pdf" && p.Background.PDFPath != "" {
    key := pdfKey{p.Background.PDFPath, p.Background.PDFPage}
    // 1) 缓存里有图且够用 → 直接用
    // 2) 没有 → 同步渲染一档合适 dpi（RenderPDFNow 或 pdf.Render + inkOnClear）
    //    渲染完写入 pdfs.m（或直接拿到 *image.RGBA 画进 ops）
    // 3) 仍失败 → 按失败处理，不要静默出白纸
}
```

要点：
- **不能用后台 `wantPDF` 就走**：`wantPDF` 的 `renderPDF(..., force=false)` 会在 `e.lastUsed` 太旧时判定 stale 直接 return（`pdfbg.go:112-122`）；pip 不能再依赖「画布恰好帮它渲染过」。
- 最省事：pip 在 `pipRender` 里直接调 `pdf.Render(path, page, dpi)` + `inkOnClear` 拿到图，再在 ops 里按 `PDFNativeWidth/PDFLeftMargin` 缩放贴上去（**等价于 `drawPDFBackground` 的几何**），完全不碰 `pdfs.m` 的并发状态。
  - 代价：每次重烘多一次 PDFium 渲染（受 `pdfRender` 互斥锁），但 pip 只在 `p.Version` 变 / 框选变化时烘一次，可接受。
  - 若想缓存：优先读 `pdfs.m`，miss 再渲染并写回（注意 `evictPDFs` 的 `shown` 保护，pip 用的 key 要能让画布认为它在用或至少不被立刻挤掉）。
- **版本同步**：pip 要能感知 PDF 图换新。二选一：
  - 简单：烘完把 `pips.shot.ver` 记为 `p.Version`，并在 `syncPDFs` 完成时（`p.Touch()` 后）让 pip 重新触发一次（已有 `PipImage` 按 `p.Version` 判 fresh，`Touch` 会 bump 版本）；或
  - 直接：pip 的快照只在框选/版本变时烘，PDF 图在 `pipRender` 里同步取最新即可（推荐，简单不依赖事件顺序）。

### 另一条路（B，不动 pipRender，改为让 pip 复用画布的 `pageOps`）
把主画布已经录好（含 PDF 图）的 `drawPageVisible` 结果裁一小块给 pip 用——但 `pageCache` 是画布私有且带裁剪/LOD，直接拿来做 pip 的 headless 渲染反而绕，**不推荐**。

## 三、验收

1. PDF 页上 Shift 框选 → Float window：浮窗里**能看到该区域的印刷字**，位置/缩放与主画布一致（含 85 号 margin 居中）。
2. 非 PDF 页（solid / pixmap / 手写）不回归。
3. 改动画布内容（批注/文字）后，pip 能刷新到新内容。
4. 缩放/滚动后 pip 仍有效；换文档清空。
5. 自检：`go build ./...` + `canvas` 全量测试；新增用例：构造一个 PDF 背景页（用现有测试 PDF fixture）走 `pipRender`，断言快照**不是全白**（有非白像素），且与 `drawPDFBackground` 的几何一致。

## 四、改动范围

| 文件 | 内容 |
|---|---|
| `internal/canvas/raster.go` | `pipRender`（或 `pipdraw`）对 PDF 页先确保有图：`pdf.Render`+`inkOnClear`（或读 `pdfs.m`），按 `PDFNativeWidth/PDFLeftMargin` 贴图；失败不静默白纸 |
| `internal/canvas/pdfbg.go` | 视实现决定是否暴露一个「取当前 PDF 图（必要时渲染）」的 helper（如 `ensurePDFImage(key, dpi) (paint.ImageOp, image.Point, bool)`） |
| 测试 | `internal/canvas/piprender_test.go` 增加 PDF 背景用例 |
| 文档 | 本文件 + INDEX 90 行 |

## 五、附：为什么「非 PDF 正常」

`DrawBackgroundUnder` 对 `solid` 页只 `fillBox` + `drawRuling`（无外部依赖）；`pixmap` 页 `drawImageBackground` 直接画内置图片；手写/文字/图片都是 `drawItem` 直接画。**只有 `pdf` 分支依赖 `pdfs.m` 这张共享缓存图**，而 pip 没去要过它。

## 六、追加排查（2026-12-25 22:56，用户实测：不是「空白」而是「整体左偏」）

用户 `go run` 实测后指出：**PDF 页上 float 出来的图与选中区域不是同一块，明显向左偏移**——选左半 → 快照空白（内容被推到界面外）；选右半 → 快照显示的是页面左边的内容。「空白」只是这个偏移的结果，不是 PDF 图没画。

**根因（已由代码 + 单元测试复现）**：

- `lassoRect` 是**页面 item 坐标**（`c.lasso = append(…, pt)`，`pt = c.local(page, screen)`，而 `local` = `toDoc(screen) - inkOrigin`，`inkOrigin` 含 `+PDFLeftMargin`）。即 lasso 的 x 以 **PDF 左缘**为 0（已减去 `left`）。
- 但 `pipdraw`/`pipRender` 的坐标是**页面原点（纸张左缘）**：`pipRender` 只按 `-r.Min`（item 坐标）平移，`drawPDFImage` 画 PDF 时又加了 `+left`。
- 于是 `rect` 被当成页面坐标使用 → 整窗**相对内容向左偏 `left`**（`left = PDFNativeWidth*PDFMargin/2`，`PDFMarginDefault=0.2` 时 `left≈61pt`）。左半边本来就贴着纸张左边，再左偏 61pt 就完全出界 → 白；右半边左偏后就落到左半内容上。**与用户描述逐条吻合**。
- 6 次验证（`pipRenderTest`）：整页快照印字落在 page pt 164–250（即 `left+100`）✅；请求 rect[100..300] 墨迹落在 164–250 ✅（说明 pip 按 **页面坐标** 裁剪）；而用 item 坐标 `164-left..250-left` 请求时，快照里字落在 px 122–167（`size=172`），**字被推到窗口外** ✅ = 实测偏移。

**修法（待用户拍板后改）**：

- **A（推荐，最小）**：`pinPip` 里把 lassoRect 的 item 坐标换算回页面坐标：`x += PDFLeftMargin(p.Width)`（y 不变）再存 `pip.rect`。即在 `internal/ui/pip78.go` 的 `pinPip` 加一行 `r.Min.X += left; r.Max.X += left`。
- **B**：让 `pipRender`/`pipdraw` 统一改用 item 坐标（在 `pipRender` 的 `off` 里再加 `+left` 抵消 `drawPDFImage` 的 `+left`，同时不画 `PDFLeftMargin` 的偏移）——但 `drawItem`/高亮也依赖 `+left`，牵一发动全身，**不推荐**。
- 不论 A/B，都要补测试：用 item 坐标（=page-left）请求 rect 时，墨迹必须落在请求窗口内（追加到 `piprender_test.go`，替代当前只测「非全白」的弱断言）。

---

## 七、状态

✅ **已实现（2026-12-25 23:02，方案 A 修左偏）**。

- §一~§五 的 PDF 图渲染：`pdfImageFor` + `drawPDFImage`（实测 `path=cache` 命中 1978×3134 已证明其生效）。
- §六 的左偏修复（`internal/ui/pip78.go` `pinPip`）：
  ```go
  if left := p.Background.PDFLeftMargin(p.Width); left != 0 {
      r.Min.X += left
      r.Max.X += left
  }
  ```
  ——把 item 坐标的 lasso 矩形换回 pip 用的页面原点坐标；非 PDF 页 `left==0` 恒等不动。
- 新增测试：
  - `internal/canvas/piprender_test.go` `TestPipRenderPDFPickLandsInWindow`：用页面原点坐标框住印字 → 快照墨迹必须落在窗口内（不是全白 / 不偏出窗口）；
  - `internal/ui/pip78_test.go` `TestPinPipShiftsLassoRectByPDFLeftMargin`：`pinPip` 后 `pip.rect.Min.X = item.X + PDFLeftMargin`，y 不动；非 PDF 页不动。
- 自检：`go build ./...` 通过；`go test ./internal/canvas -count=1` 全绿；`go test ./internal/ui -run 'TestPip|TestPinPip|TestShiftDrag|TestLasso|TestNoteMargin'` 通过（`TestExportPDFPageWithMargin` 受既有 `TestDbg22…` 改 HOME 的 pdfium 缓存竞态影响，单独复跑通过）。



✅ **已实现（2026-12-25）**，按方案 A。

**落点**：

- `internal/canvas/pdfbg.go`：把 `drawPDFBackground` 里的「按 margin 缩放贴图」抽成 `drawPDFImage(ops, p, img, sz)`、「PDF not found」抽成 `drawPDFMissing`；新增 `pdfImageFor(b, dpi)` —— 先读共享缓存 `pdfs.m[pdfKey]`（**命中就不渲染**），缓存无图（或不可用）时同步 `pdf.Render` + `inkOnClear` 返回整页图。
- `internal/canvas/raster.go`：`pipDrawPage` / `pipdraw` 增加 `dpi` 参数（`pipRender` 里按 `int(72*s)` 传入）；`pipdraw` 对 `Background.Type == "pdf"` 页在 `DrawBackgroundUnder` 之后调用 `pdfImageFor(p, dpi)` 并 `drawPDFImage` 贴图。非 PDF 页路径不变。
- 测试 `internal/canvas/piprender_test.go` 新增 `TestPipRenderShowsPDFPage`：用最小 PDF（"Hello" 黑字）走 `pipRender`，断言快照里有深色像素（不是全白）。

**自检**：`go build ./...` 通过；`go test ./internal/canvas -count=1` 全绿；`go test ./internal/ui -run 'TestPip|TestShiftDrag|TestLasso|TestPDFExport|TestAnnotatePDFFromHome|TestExportPDFPageWithMargin|TestPickedFile'` 全绿（4 个既有 TestDbg22 噪音未纳入）。
