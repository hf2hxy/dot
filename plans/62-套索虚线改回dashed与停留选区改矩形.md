# 方案 62 — 套索虚线改回 dashed + 停留自动选中的选区改为起笔/停笔矩形

> 状态：✅ **已完成（2026-12-19 00:26 前后）**
> 用户原话：「套索的选中框还是改回 dashed 吧。还有一个问题是之前让你更新的功能：当套索停留时自动切换到选中。就是 select object 模式。但是，你 select 的区域不对……你要去找套索起笔和最终停笔的位置，它会是一个区域。起笔位置的横坐标横向做一条线，纵向再做一条直线；停笔位置也是横向做一条直线，纵向做一条直线。这四条直线会形成一个矩形区域，这个矩形区域就是 select 的区域。做吧，这条就作为第 62 条更新。」
> 关联：方案 20（套索/选中框改 dotted）、方案 27（删选中框边框）、方案 15（停留转拖动）、方案 33（套索回原工具）。

## 一、两处改动

### 改动 1：套索轨迹线 dotted → dashed

- 位置：`internal/canvas/canvas.go` `drawOverlay` 两处（闭合矩形 lasso、开放 lasso）。
- 把 `dottedPolyline(gtx, c.lasso, true/false, 3.4/c.scale)` 改回 `dashedPolyline(gtx, ..., 3.4/c.scale)`。
- `dashedPolyline` / `dashSpans` 函数从方案 10 起一直保留（方案 20 只切换了调用、没删函数），所以这次只是调用点回切；方案 20 新增的 `dotCenters` / `dottedPolyline` 及 `dots_test.go` 一并保留（现在无调用者，但随时可再切回，且测试仍通过）。
- 只影响套索轨迹的视觉；不改任何笔迹/图形、不进导出。

### 改动 2：停留自动选中的选区 = 起笔/停笔围成的矩形

**问题**：`checkLassoHold`（笔未抬起、停留 `holdSnap` 后自动选中并转 gMove 拖动）原先调用 `c.selectLasso(c.gPage, c.lasso)`，用的是整条套索多边形的"圈选"语义——用户画到哪就圈到哪，选区不合预期。

**改法**（`internal/canvas/tools.go`）：

1. 新增纯函数 `selectRect(a, b f32.Point) []f32.Point`：过点 a 与点 b 各作一条横线、一条竖线，四条线围成的轴对齐矩形，四角按 TL→TR→BR→BL 返回；用 `min/max` 保证哪个角是停笔都对。
2. `checkLassoHold` 里改为 `c.selectLasso(c.gPage, selectRect(c.lasso[0], holdPt))`：
   - `c.lasso[0]` = 套索起笔位置；
   - `holdPt` = 笔停下的位置（自由套索 `lasso[last]`，矩形套索模式 `lasso[2]`）；
   - 选区只看这两个角，与中途路径无关——路径可以任意绕行。
3. **闭合圈兜底**：若 `hypot(holdPt − lasso[0]) < 12/c.scale`（起笔≈停笔，套索绕一圈回到起点，四条线塌缩成一点），改用 `polyBoundsRect(c.lasso)`（整条轨迹的包围盒）作选区。这样典型的"画一圈圈选"不会失效；新增纯函数 `polyBoundsRect`。
4. 其余逻辑一律不动：`gMove` 转换、`c.gStart = holdPt`（拖动从停笔点起算，方案 15）、`c.lasso = c.lasso[:0]`、选中项/手柄/条框保持。
5. **矩形套索模式（`SelectBox=true`）行为不变**：该模式 lasso 本身就是 `[起笔, (停.X,起.Y), 停, (起.X,停.Y)]`，`selectRect(lasso[0], lasso[2])` 正好等于原矩形，`TestLassoHoldRectMovesFromCorner` 继续通过。

## 二、验证

- 新增 `internal/canvas/lasso62_test.go`：
  - `TestSelectRectCorners`：反序传入两角，四角顺序/数值正确；
  - `TestPolyBoundsRectClosedTrail`：乱序轨迹的包围盒四角正确；
  - `TestLassoHoldSelectsByStartStopRectangle`：开放套索起笔 (180,270)→停笔 (300,330)，中途绕到 y=110；矩形内一条 stroke 被选中、绕行区 (y≈120) 的一条不被选中——证明选区是起笔/停笔矩形，既不是路径圈选也不是轨迹包围盒。
- 回归：`TestLassoHoldSelectsAndTurnsToMove`（闭圈兜底）、`TestLassoHoldOpenEndMovesFromHoldPoint`、`TestLassoHoldRectMovesFromCorner`、`TestDashSpans*`、`TestDotCenters*` 全过。
- `go build ./internal/... ./cmd/...` 通过；`go test ./internal/... -count=1` 全绿（仅 `ld: duplicate -lobjc` 警告）。

## 三、注意 / 边界

- **只改"停留自动选中"这条路径**：普通抬笔套索（`gLasso` release → `selectLasso(c.lasso)`）仍是原来的自由多边形圈选，用户没要求改，保持不变。
- `tap` 判定仍由 `selectLasso` 内部按选区多边形的 `polyLen < 6/c.scale` 处理；起笔/停笔很近（但非闭圈）时矩形很短，可能退化成点选，这是 `selectLasso` 既有语义。
- 纯 `internal/canvas` 改动，桌面与 Android 手机/平板共用此包，自动全平台生效；`android_mobile/ui` 无需同步。
