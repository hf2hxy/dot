# 方案 66 — 自动进纸条件修订：下方 Z 空 + 中间带 Z-2%~Z 有 stroke；停笔只由 stroke 决定

> 状态：🗑️ **空间条件已被方案 67 替换（2026-12-19 10:46）** — 下方 Z 空 + 前沿带 Z-2%~Z 的判定换成「从底往上逐行 5% 扫描，第 4 行有 stroke 才进纸」；25% AutoFeedZone 参数已撤。方案 66 的「停笔只由 stroke 决定」（§三/§12）仍然有效。
> 原状态：✅ 完成 · 2026-12-19
> **12-20 追加（用户「把停笔 3 秒改成 2 秒」）**：停笔等待 `autoFeedRest` 由 3s 改为 **2s**（`autofeed.go:42`），代码注释/测试注释/断言文本同步；判定时长口径从 3 秒全面改为 2 秒。空间条件仍以方案 67 二次改版（Z 区动笔前/停笔后对比）为准。
> 触发：用户（07:50）「你把条件改为 1 下方 25% 的区域内没有 stroke。2 是 25% 减 5%~25% 之间，这个 25% 就是系统里面可调的一个参数，有 stroke 才进纸。这个检测发生在停笔 3 秒以后。这样就不会发生下方有字，但中间段写字也引发进纸的情况。并写进之前的优化算法。」；随后（08:31）「停笔是指停止写 stroke。不含其他任何停笔的因素，包括橡皮、lasso、激光笔等等。」
> 关联：方案 49（自动进纸，追加 §11 §12）、方案 58（门控不清 feedAt、定时唤醒）、方案 65（橡皮擦取消欠账 —— 被本方案**撤回**）。

## 一、新规则（三条，全部满足才进纸）

1. **下方 Z 区没有 stroke**：屏幕可见范围内，底部 Z 比例（`AutoFeedZone`，设置滑块 0–50%，默认 25%）区间 `[bot-h·Z, bot]` 内无笔迹。
2. **前沿带 Z-2%~Z 有 stroke**：底区**上方紧邻**的 2% 带 `[bot-h·Z - h*0.02, bot-h·Z]` 内有笔迹（Z=25% 时即屏幕 73%~75%）。
3. **停笔 2 秒**（12-20 由 3 秒改）：距最后一次 **stroke 提交** 已满 `autoFeedRest = 2s`，期间没有新的 stroke。

**"停笔"的定义（用户 08:31）**：只指停止写 stroke。橡皮擦、套索、激光笔等**不计入停笔**——既不重置计时，也不取消计时（它们只被 `gesture != gNone` 门控暂缓兑现，见 §三）。

目的：下方 25% 已写满（有字）时不滚；刚越过 25% 线写在 23%~25% 带内才滚。解决"下方有字、中间段写字也引发进纸"的问题。

## 二、改动（`internal/canvas/autofeed.go`）

- 新增常量 `autoFeedBand = 0.02`（前沿带宽度；08:35 用户把 5% 改 2%：「有点太大」）。
- 新增 `midZoneHasStroke(p, top, bot, zone, band)`：`z1 = bot - h·zone`（底区上边），`z0 = z1 - h·band`（带上边，夹到 ≥top），判 `bandHasStroke(p, z0, z1)`。
  - 方向要点：带在底区**之上**（屏幕 y 更小），不是底区里面。Z=0.25 时带是 73%~75%。
- 新增 `frontierReached(p, top, bot, zone)` = `!bottomZoneHasStroke(p, top, bot, zone) && midZoneHasStroke(p, top, bot, zone, autoFeedBand)`。
- `feedReady()` 与 `feedNow()` 的判定都由 `bottomZoneHasStroke` 改为 `frontierReached`（两处，防竞态）。
- `checkAutoFeed` 注释同步为新规则；2 秒等待（12-20 由 3 秒改）/ 定时唤醒 / 节流 / 门控不变。

## 三、撤回方案 65 的「橡皮擦取消欠账」

- `internal/canvas/tools.go` `release()` 的 `case gErase` 与 `cancelGesture()` 的 `case gErase`：**删除** `c.feedAt = time.Time{}` 两行。
- 理由：按「停笔只由 stroke 决定」，橡皮擦不算停笔，不该取消已开始的 2 秒计时。橡皮擦按住期间 `checkFeedRest` 被 `gesture != gNone` 门控挡住（`feedAt` 保留，方案 58 语义）；松手时若 2 秒已过且空间规则成立 → 照常进纸。
- `feedAt` 仍只在 `checkAutoFeed`（`release()` 的 `gInk` 分支，`wasInk` 才调用）写入 → 只有 stroke 能布账/重置；套索、激光笔、图形、文字都不影响计时。

## 四、验证

- `go build ./internal/... ./cmd/...` 通过；`go test ./internal/... -count=1` 全绿。
- `internal/canvas/autofeed_test.go` 更新（触发用例的 stroke 改到 73%~75% 带，`b0 = top+(bot-top)*0.732`）：
  - `TestAutoFeedScrollsAfterPenCommit`、`TestAutoFeedZoneSetting`（stroke 改 48.2%，Z=50% 带为 48%~50%）、`TestAutoFeedWaitsForRestAfterShortMark`、`TestAutoFeedNoScrollWhileStillWriting`、`TestAutoFeedNoRealtimeFeedInMiddle`、`TestAutoFeedTwoRulesTogether`、`TestAutoFeedSchedulesWakeup`、`TestAutoFeedRestWaitsOutGate`、`TestAutoFeedAddsPageAtEnd`；
  - `TestAutoFeedScrollsUntilBottomQuarterClear` → `TestAutoFeedScrollsUntilFrontierBandClear`；
  - `TestAutoFeedBottom20DoesNotBlock` → `TestAutoFeedBottomZoneBlocks`（底区有字 → 不进纸，即使带内也有字）。
- `internal/canvas/erasefeed65_test.go`：`TestEraseCancelsDeferredFeed` → `TestEraseDoesNotStopTheRestClock`（写笔布账 → 橡皮按住越过 2 秒不进纸 → 松手即进纸）；`TestEraseAloneNeverFeeds`、`TestPenFeedStillWorksWithoutErase` 保留。
- 坑：`document.ItemBounds` 给 stroke 上下界加半线宽（2pt 线 → ±1pt）；2% 带很窄，测试 stroke 的 `y+8` 合计 10pt 要整个落在带内（73%~75% 约 11.8pt），否则串进底区 → `frontierReached=false`。

## 五、当前完整触发逻辑（供查阅）

- **布账**：笔提交（`release()` 的 `gInk`）时 `checkAutoFeed` 若 `feedReady()`（= 下方 Z 空 且 带 Z-2%~Z 有 stroke）→ `feedAt = now + 2s`，并 `InvalidateCmd{At: feedAt}` 定时唤醒。
- **兑现**：每帧 `checkFeedRest`：`now >= feedAt` 且门控放行（`gesture==gNone`、非滚动/缩放/跟随、无选区/编辑、无 `pauseMarkAt`、节流 600ms、手动滚动静默 500ms）且 `feedReady()` 仍成立 → `feedNow()` 滚一行（普通本到最底加一页）。`feedReady()` 不成立 → 清 `feedAt`。
- **重置**：新的 stroke 提交会重新布账（2 秒重新计时）。橡皮擦、套索、激光笔不重置、不取消。
