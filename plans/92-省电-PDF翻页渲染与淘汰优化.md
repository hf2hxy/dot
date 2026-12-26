# 92 — 省电：PDF 翻页渲染与淘汰优化（含质量损失评估）

> 状态：📋 待执行（2026-12-26）
> 触发：用户（26 Dec 00:33-00:37）「PDF 每次大翻页都要重新渲染一次……能不能像其他一样反应快一点」，随后明确「**哪种方案最省电？我希望是比现在更省电**」「先判定一下，然后再写进方案。记住，一定要省电，然后再在省电的前提下，评估一下损失了哪些质量。我要看能不能接受。」
> 关联：`internal/canvas/pdfbg.go`（`wantPDF`/`renderPDF`/`syncPDFs`/`evictPDFs`/`shrinkPDFs`）、`internal/canvas/canvas.go`（`Layout`/`syncPage`/`drawPageVisible`）、`internal/canvas/raster.go`（`pageRaster`/`evictRasters`）、`internal/canvas/pdfuse.go`（`pdfStale`/`pdfIdle`）、`plans/90-…`

---

## 一、现状判定（只读核对，均已确认）

PDF 页图的耗电链条（`pdfbg.go`）：

| # | 位置 | 现在的行为 | 耗电 |
|---|---|---|---|
| 1 | `wantPDF` | 每帧对**可见**页 `go renderPDF`（异步、单线程：`pdfRender` 互斥锁，一次只渲一页） | 必付：要看到图就得渲 |
| 2 | `renderPDF`（117 行） | 开工前只查 `stale := e == nil \|\| framesSince(sharedFrame, e.lastUsed) > pdfStale`，`pdfStale=30` 帧 | **快速翻页时，离开的页在 30 帧内照样被渲完 → 白渲** |
| 3 | `syncPDFs`（186-193 行） | 每帧把所有 `pdfs.m` 条目按 gen 比较一遍；再调 `evictPDFs`（308 行起）**每帧**遍历全表统计字节、选 LRU | 每帧 O(页数) 的纯 CPU + 锁，几百页的笔记本一直烧 |
| 4 | `evictPDFs`（329-347 行） | 超 `pdfBudget`(64MB) 把最旧清晰页交 `shrinkPDFs` 用 `xdraw.BiLinear.Scale` **整图降采样**到 72dpi | 整图重采样，30MB 级拷贝 |
| 5 | `pdfuse.go` | `pdfIdle=60s` 无 PDF 在屏才 `pdf.Trim` 关 PDFium；`pdfCleanup=15s` 检查 | 合理，**不动** |
| 6 | `raster.go pageRaster` | `scale < rasterBelow(0.5)` 才走页面光栅，其内容含 PDF 背景 | 与主路径无关，**不动** |

**关键事实**：翻到远页「一片空白」不是 bug，是缓存设计——`drawPDFBackground` 在 `e.img.Size().X==0` 时直接 `return` 画白纸，等异步渲染完 `p.Touch()` 再重录。设「省电」为第一目标，**不能靠加预算、加预取、加两段渲染**（都增加调度量）；要把上面的浪费砍掉。

---

## 二、方案（纯省电，不改交互、不增内存）

### ① 离开屏幕即放弃渲染（改 `renderPDF` 的 stale 判定，`pdfbg.go:117`）

现状只认 `framesSince(...) > pdfStale(30)`。改法：开工前额外检查「该页此刻是否在任何画布的 `pdfs.shown` 里」（`syncPDFs` 每帧已把每画布的可见 key 写进去）——

```go
onScreen := false
for _, keys := range pdfs.shown {
    if keys[key] { onScreen = true; break }
}
stale := e == nil || !onScreen || framesSince(sharedFrame.Load(), e.lastUsed) > pdfStale
```

- **省电**：快速翻页/连续滚动时，已经划过去的页在**排队期间**就放弃渲染（现在要等 30 帧≈0.5s 才放弃，这段时间它照样在渲）。
- **零成本**：只是多一个 map 查，比渲染便宜几个数量级。`pdfs.shown` 已在 `pdfs` 锁内，直接遍历即可（或用 `Canvas` 匿名集合查）。
- **不会误杀**：慢速滚到页边又退回来，页仍在 `shown` 里，照常渲。

### ② 淘汰时不降采样，直接丢（改 `evictPDFs` / `shrinkPDFs`，`pdfbg.go:329-347、372-395`）

现状：清晰页被挤出去时，先 `shrinkPDFs` 把 30MB 图 `xdraw.BiLinear.Scale` 到 72dpi 存成替身。

改法：**不做降采样替身**——`evictPDFs` 在超 `pdfBudget` 时直接 `delete(pdfs.m, key)`（把「清晰→替身→删」三步变「清晰→删」一步），`shrinkPDFs`/`shrinkJob` 整段可删（或保留但不再被调用）。

- **省电**：省掉每次淘汰的**整图重采样拷贝**（288dpi 页 30MB → 每淘汰一页省一次 30MB 读+写）。
- **质量**：翻回被淘汰的旧页时没有 72dpi 替身，**要重渲一次 72dpi**（72dpi 像素量只有 288 的 1/16，渲染比替你降采样还便宜）。多等一次轻渲染，换来淘汰时的重拷贝。

### ③ 节流每帧的全表遍历（改 `syncPDFs`，`pdfbg.go:186-193`）

现状每帧（60Hz）对 `pdfs.m` 全表遍历比对 gen、统计字节、找 LRU。

改法：

- **`finished` 的 gen 遍历**：只在 `sharedFrame` 的帧号 % 4 == 0 时做（或只在有 `pending` 时做——渲染中才需要知道谁完成了）。渲染是异步慢操作，60Hz 检查是浪费。
- **`evictPDFs`**：只有当「上次统计的 total > pdfBudget」或每 N 帧（如 30 帧）才执行一次；中间帧直接跳过。用一个包级 `atomic` 或 canvas 字段记 `lastEvictFrame`。

- **省电**：把每帧几十微秒 × 60 = 每秒几毫秒的 CPU + 锁竞争降到 1/4~1/30。
- **质量**：**无**。淘汰是「晚几帧才发生」，不是「不发生」。

### ④ 可选加分（要你拍板）：PDFium 空闲更早关

`pdfuse.go` 的 `pdfIdle = 60s` —— 无 PDF 在屏要等 60 秒才 `pdf.Trim` 关掉 PDFium（wasm 实例 + 内存页）。对省电：**早关省后台内存/页表驻留**，但再打开要重启引擎（<1s）。建议考虑 **30s**（连续快速翻页间隔通常 <10s，不会误关）。

---

## 三、质量损失评估（「省电的前提下」逐项对照）

| 项 | 省电 | 质量 / 体感损失 | 能否接受 |
|---|---|---|---|
| ① 离屏即弃渲 | 快翻页少渲大量废页（大 PDF 上可能省一半以上渲染次数） | 极快翻页后立刻翻回刚划过的页，可能多等一次渲染（原来那页已在渲，现在被放弃） | **可接受**（快翻本就不该等它） |
| ② 淘汰不降采样 | 每淘汰一页省一次整图重采样 | 翻回旧页要重渲 72dpi（很轻，比降采样便宜）；若 72dpi 以下才看，图片略软（原本替身也软） | **可接受** |
| ③ 遍历节流 | 每帧 O(页数) 的 CPU 降到 1/4~1/30 | 淘汰晚发生几帧，内存峰值可能多占一点点（不超过预算几帧的增量） | **完全无感** |
| ④ pdfIdle 60→30s | 更快释放 PDFium 内存 | 离开 PDF 后 30s 再进 PDF 要重启引擎（<1s，磁盘已缓存 wasm 编译产物） | **可接受，但可选** |

**明确不做的**（都更耗电）：扩大 `pdfBudget`（A）、预取邻页（B）、两段 dpi 渲染（D）。**C（贴替身）** 在 ② 之后失去载体，也不做。

**不改变**：`dpiSteps`（72/108/144/216/288）——它是质量底线，缩它会糊，与省电无关（省电靠「少渲」不是「渲得糊」）。

---

## 四、落地与自检

1. `internal/canvas/pdfbg.go`：① `renderPDF` 加 `shown` 判定；② 删 `shrinkJob`/`shrinkPDFs` 或让其不被调用、`evictPDFs` 超预算直接 `delete`；③ `syncPDFs` 的 gen 遍历与 `evictPDFs` 加节流（帧计数）。
2. `internal/canvas/pdfuse.go`：④ 可选改 `pdfIdle`。
3. **既有测试依赖 `low` 替身的已确认**：`internal/canvas/pdfbg_test.go`（23-130 行）大量断言「淘汰后还有 100×100 的 72dpi 替身」（`e.low`/`e.dpi == pdfLowDPI`/`shrinkPDFs(jobs)`），方案 ② 删掉 `shrinkPDFs` 后这些用例必须改写为「淘汰即删除」的断言；`split_test.go:75` 只借用 `pdfBudget`，不受影响。
4. 自检：`go build ./...`；`go test ./internal/canvas -count=1`；手工翻一个大 PDF 看是否仍「白一下再出来」但更少白、更快。
