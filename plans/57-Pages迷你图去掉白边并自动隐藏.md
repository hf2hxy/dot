# 方案 57 — Pages 迷你图：去掉白边 + 自动隐藏（光标靠近唤出）

> 状态：✅ **完成 · 2026-12-18**（12-20 追加 §十一：脉冲点改静态标记，省电）
> 需求原话：「@截屏 要去掉，而且左侧的也要去掉，并且帮我做成自动隐藏，光标靠近时唤出的形式。写入 57 号更新」
> 关联：方案 50（缩略图点击居中）、方案 49 §6/§7（无限页迷你图紧贴内容、透明度）；方案 74（动画降帧省电，同源讨论）。

## 一、问题（截图 2026-12-18 23:04）

- 截屏中 pages 面板左侧仍有一条米白竖带：面板卡片 `floating(gtx, 184)` 铺满整高，`pop` 定位 `Inset{Left: edge(10)}`，加上 `thumbBody` 的 `Inset{Left: 16, Right: 16}`，无限页迷你图只向右铺满，左侧留白。
- 面板只能点 Pages 按钮开/关，长期停靠左侧，会挡画布。

## 二、改法

### 1. 左侧白边去掉
- `internal/ui/panels.go` `canvasArea`：pages 面板的 `pop` 定位由 `layout.Inset{Left: edge, Top: top, Bottom: 70}` 改为 **`Left: 0`**，面板贴窗口左缘。
- `thumbBody`：无限页缩略图 `inner.Constraints.Max.X += gtx.Dp(32)`（还原左右各 16px inset）并把盒子左移 `outs = padX`（`op.Offset(-outs,0)`），绘制坐标从面板左缘（0）开始；返回尺寸 `size.X - outs`；`thumbGeom.padX = padX - outs` 保持点击映射正确。

### 2. 自动隐藏 / 光标靠近唤出
- `internal/ui/app.go` `App` 新字段：
  - `pagesPin bool` —— 用户点 Pages 按钮后「钉住」；
  - `pagesAuto bool` / `pagesShownAt time.Time` —— 悬停唤出的时间戳。
- `internal/ui/panels.go` 新增：
  - `pagesHot = 32dp`（热区：窗口左边缘一条竖带）、`pagesLinger = 600ms`（离开后的宽限）、`pagesPanelRect(gtx, top)`（面板卡片矩形：`Rect(0, top, 184dp, 高度-70)`）；
  - `pagesAutoShow(gtx, size, top)`：`pagesPin` → 保持显示；指针在热区或（已显示时）在面板内 → 显示并刷新 `pagesShownAt`；否则 `pagesShownAt + pagesLinger` 到期后 `showPages = false`（期间用 `InvalidateCmd{At: until}` 定时收）。`pointerAt == (0,0)` 视为「未知」不触发。
  - `pop` 的 open 条件仍是 `&a.showPages`，过渡动画不变。
- `internal/ui/clicks.go`：`pagesBtn` 点击改为切换 `pagesPin`（`showPages = pagesPin`）；`closePages`（X）→ `showPages, pagesPin = false, false`。

## 三、验证

- `internal/ui/pages57_test.go`：
  - `TestPagesPanelAutoHide`：指针不在左缘 → 不显示；移到左缘 → 显示；移开 → 宽限后自动收起；`pagesPin=true` → 移开不收；点 X → 收起并取消钉住；指针在面板上 → 保持显示。
  - `TestPagesPanelFlushLeft`：`pagesPanelRect` 左缘 = 0、右缘 = 184。
- 既有缩略图测试（`TestThumbnailClickJumpsToSpot` / `TestThumbnailClickCentresOnThatSpot`）通过。

## 四、补充（持久化语义）

- `settings.Settings.ShowPages` 原来存的就是 `a.showPages`；改为自动隐藏后，`applySettings` 把 `s.ShowPages` 映射为 `pagesPin/showPages`（用户存过「面板打开」= 钉住），`collectSettings` 写回 `a.pagesPin`（临时悬停唤出不会写入设置）。
- 既有 e2e 缩略图测试（`thumbclick_e2e_test.go`、`thumbjump_test.go`）在打开面板后补 `k.pagesPin = true`（自动隐藏前它一直开着）。

## 五、补充（23:20）：左侧与上下 6px 的白边也去掉

- 用户截图（23:04）里页面左侧仍有一条米白竖带（迷你图从面板左缘内缩 16px 开始），并追加「左侧的也要去掉」「上下 6px 的也要」。
- 改法（`internal/ui/panels.go` `thumbBody`）：
  - 无限页缩略图行 **不进入 16/6 的面板 inset**：`unlim` 时 `padX, padY = 0, 0`，`inset = Inset{Top:0, Bottom:6, Left:0, Right:0}`（顶边贴行顶、左右贴面板边缘）；普通页仍用原来的 `{6,6,16,16}`。
  - 迷你图缩放/尺寸按面板全宽 `tw` 计算（不再有 `+2*outs`）；`thumbGeom{padX: 0, padY: 0}` 对应新基准，`thumbJump` 映射不变。
  - 绘制流程：`ring` 圆角矩形打底（只作 3px 描边）→ `PushOpacity(0.60)` → `PageOps(p)`（`area = ContentBounds().Expand(0)`）→ `Pop`。
- 结果：无限页迷你图左、右、上三边完全贴面板卡片边缘，60% 透明，无米白边；下方 6px 留给页脚行（页码/操作按钮）。
- 测试：`TestPagesPanelAutoHide`、`TestPagesPanelFlushLeft`、`TestThumbnailClickJumpsToSpot`、`TestThumbnailClickCentresOnThatSpot` 通过。

## 六、补充（23:24）：去白边对所有页面生效；自动隐藏的误钉住修复

- 反馈：「去白边只对无限画布生效，希望对所有尺寸都生效」「自动隐藏，光标唤出没有生效」。
- 1) **所有页面贴边**（`internal/ui/panels.go` `thumbBody`）：原来只对 `p.Infinite` 把 inset 归零；现在**不论页面尺寸/是否无限**，缩略图行一律 `padX, padY = 0, 0`，`inset = Inset{Top:0, Bottom:6, Left:0, Right:0}`（左右/顶贴面板卡片边，底部 6px 留给页脚行）；`thumbGeom.padX/padY = 0` 与新基准一致。无限页仍是 `ContentBounds() + 60%` 透明；普通页按整页宽高填充。
- 2) **自动隐藏不生效的根因**：`Pages` 按钮点击走的是 `pagesPin = !pagesPin; showPages = pagesPin` —— 用户点过一次就被「钉住」，指针离开也不再收起，看起来像自动隐藏没生效。
  - 改：`internal/ui/clicks.go` 的 `pagesBtn` 只 **唤出**（`showPages = true; pagesShownAt = gtx.Now`），不钉住；指针离开左缘热区/面板后经 `pagesLinger = 600ms` 自动收起。
  - 热区 `pagesHot` 从 32dp 扩到 **48dp**（左缘一条竖带），更容易召出。
  - `pagesPin` 仍保留：只来自 `settings.ShowPages=true`（旧设置里开过面板的用户）或测试，X 关闭时清掉。
- 3) 测试：`pages57_test.go` 更新（按钮唤出不钉住 → 指针离开后自动收起；`pagesPin` 时保持直到 X）；新增用真实 `layout` + `pointer.Move` 的验证（悬停左缘 10px → `showPages=true`；移开 60 帧 → `false`）。

## 七、补充（2026-12-19 14:33）：调低唤出敏感度 —— 光标要到最边缘才唤醒

- 用户：「和 57 号：光标靠近自动唤出。调低敏感度，要到光标到达页面最边缘的时候才唤醒。」
- 改动（`internal/ui/panels.go`）：`pagesHot` 由 `unit.Dp(48)` 改为 **`unit.Dp(4)`** —— 左缘热区变成一条 4dp 的窄边，指针要贴到窗口最左缘（x < 4dp）才唤出面板；指针在 8dp 处（原 48dp 热区里）不再触发。
- 同时把右侧 setup 的 `setupHot` 也改为 4dp（方案 61 补充）。
- 测试 `pages57_test.go`：pointer 8px 不再唤出（断言）；pointer (1,400) 才唤出；面板内保持显示的路径改用 (1,400)。

## 八、补充（2026-12-19 14:58）：迷你图里显示当前视图中心的发光脉冲点

- 用户：「唤出 mini map 之后，这个 mini map 里面能不能显示一下我目前光标所在的位置？可以用一个发光的物体，以一定的频率闪动，比如说一秒钟闪一下，由亮逐渐到暗，循环往复。更新完后，插入这次更新的说明（57 号更新的说明 MD 文件）。」澄清：这里的「光标」= **当前可见视图的中心**（在页面上的位置）。
- 改动：
  - `internal/canvas/canvas.go` 新增 **`ViewCenter() (page int, at f32.Point, ok bool)`**：当前页 + 视图正中 `c.center()` 映射到当前页坐标（`toDoc - pageOrigin`，夹在 `[0,W]×[0,H]` 内，保证点总在缩略图上）。
  - 新文件 `internal/ui/minimap_marker.go`：
    - `minimapPulse` = 1s 一个脉冲周期；`minimapPulseAt(t)` = `0.5+0.5*cos(2π·相位)`（周期起点最亮 1 → 半程最暗 0 → 回到 1，由亮渐暗循环往复）。
    - `drawMinimapMarker(gtx, at, v)`：外层柔光晕（两层 Accent 椭圆，alpha 随 v 变化）+ 白色描边 + Accent 实心核，画在缩略图 local px。
    - `minimapMarkerAt(g thumbGeom, pt)`：页面 pt → 缩略图 local px，与 `thumbJump` 互逆（`(pt-area.Min)*scale + border`）。
  - `internal/ui/panels.go` `thumbBody`：在当前页（`current`）且面板显示（`a.showPages`）时，`PageOps` 画完、clip 与 affine 都 pop 之后，按 `ViewCenter()` 与 `minimapMarkerAt` 在缩略图上画脉冲光点；并 `gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(minimapPulse/30)})` 保证面板打开期间动画持续。
- 测试：`internal/ui/minimap_marker_test.go`（`TestMinimapPulseAt` 1s 周期亮→暗→亮与单调性；`TestMinimapMarkerAt` 与 thumbJump 互逆；`TestViewCenterOnCurrentPage` 在当前页内、夹边）；`go test ./internal/...` 全绿、构建通过。

## 九、变更记录一览（57 号）

- 2026-12-18 初版：去白边 + 自动隐藏（所有页面贴边、悬停唤出、按钮不钉住）；06 补充自动隐藏修复（`pagesPin` 仅来自设置/测试）。
- 2026-12-19 14:33：唤出热区 48dp → 4dp（到窗口最边缘才唤醒）。
- 2026-12-19 14:58：迷你图显示当前视图中心的活光脉冲点（1 秒一次，亮→暗循环）。
- 2026-12-19 15:05：脉冲周期改为 **2 秒**（用户：「更新一下脉冲的频率为两秒」）——`minimapPulse` 由 `time.Second` 改为 `2 * time.Second`，亮→暗→亮一周期 2s；测试用符号 `minimapPulse` 不受影响。
- 2026-12-20 18:01：脉冲点改**静态标记**（省电，见 §十一）——去掉每 66ms 的 `InvalidateCmd`，标记固定最亮。

## 十、补充（2026-12-19 21:01）：mini map 与页面设置面板加图钉（钉住不自动隐藏）

- 用户（引用 §七 更新说明）：「在此基础上再加个功能：给 mini map 和页面设置加一个图钉，当被图钉定住的时候，它就不能被自动隐藏。」
- 改动：
  - `internal/ui/app.go`：`setupPin bool` 字段（pages 已有 `pagesPin`）；`pinPages, pinSetup widget.Clickable`；`applySettings` 读 `s.ShowSetup` 同时置 `setupPin, showSetup`；`collectSettings` 写 `s.ShowSetup = a.setupPin`。
  - `internal/settings/settings.go`：`ShowSetup bool \`json:",omitempty"\``（与 `ShowPages` 对齐，钉住状态跨重启保存）。
  - `internal/ui/panels.go`：
    - `pagesAutoShow` 已有 `pagesPin` 短路（不变，仅注释补 plan 57 follow-up 来源）；`setupAutoShow` 开头加 `if a.setupPin { a.showSetup = true; return }`（镜像 pages 的钉住分支）。
    - `pagesPanel` 标题行加图钉按钮 `iconBtn(&a.pinPages, gPin, a.pagesPin, "Pin")`（位于标题与 add/close 之间）；`setupPanel` 标题行加 `iconBtn(&a.pinSetup, gPin, a.setupPin, "Pin")`（close 之前）。`gPin` 是现成的图钉 glyph（home_tags.go `pinGlyph`），active 时 `iconBtn` 自动 accent 高亮。
  - `internal/ui/clicks.go`：
    - `pinPages.Clicked` → 翻转 `pagesPin`；钉上时 `showPages=true`，取消时 `pagesShownAt=now`（右侧指针不在热区时从此刻起走 linger 600ms 再收，不瞬间消失）。
    - `pinSetup.Clicked` → 镜像翻转 `setupPin`，`setupShownAt=now`。
    - `closeSetup.Clicked` 增加 `a.setupPin = false`（关面板同时取消钉住，与 `closePages` 清 `pagesPin` 对齐）。
- 行为：
  - 钉住时 `pagesAutoShow`/`setupAutoShow` 每帧直接 `show=true`，指针离开热区/面板也不走 linger 收起；重启/重开设置页后仍钉住（持久化）。
  - 取消钉住后回到原自动隐藏规则。
  - 无钉住时行为与之前完全一致（57/61 既有测试不变、全过）。
- 测试：`internal/ui/pin57_test.go`：`TestPanelPinsKeepPanelsOpen`（两面板各跑：钉住→指针远离 60 帧仍开→取消钉住→linger 后收起→钉住时点 × 关闭并清 pin）、`TestPanelPinsPersist`（collect/apply round trip）。`go build ./internal/... ./cmd/...` 通过，`go test ./internal/ui/ ./internal/settings/ -count=1` 全绿（仅已知 `ld: duplicate -lobjc` 警告）。

## 十一、补充（2026-12-20 18:01）：脉冲点改静态标记（省电）

- 用户（耗电讨论）：「我的 mini map 一般都是正常都是隐藏的。另外，关于脉冲定位，你可以帮我找一个比较显眼的静态图片，这样不就能解决耗电问题了？」——先确认耗电点是脉冲（每 66ms 的 `InvalidateCmd`）而非面板本身；面板静态显示不耗电，脉冲代码包在 `if current && a.showPages` 里，面板隐藏时本就不执行。
- **关键澄清**：耗电来自 `panels.go:1204` 的 `gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(minimapPulse/30)})`——它主动请求下一帧，约 15fps 持续重绘。只要这行在，画静态图片也一样每 66ms 重绘。所以省电的正确开关是**删掉这行**，不是换图片；且现有标记本就是代码画的矢量图形（白环 + accent 核心 + 两层光晕），已够显眼，无需外部图片资源（项目也无 embed 图片资源，只有测试截图）。
- 改动（`internal/ui/panels.go` `thumbBody`，2 处）：
  - 删掉 `gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(minimapPulse / 30)})`；
  - `drawMinimapMarker(gtx, at, minimapPulseAt(gtx.Now))` → `drawMinimapMarker(gtx, at, 1)`（固定最亮，光晕 alpha 固定）。
  - 位置仍随 `ViewCenter()` 动态更新（面板每次唤出按当前视图中心画在新位置），标记的醒目度不变。
- 保留：`minimap_marker.go` 的 `minimapPulse` / `minimapPulseAt` 与 `minimap_marker_test.go` 的 `TestMinimapPulseAt` 不动（不再被生产代码调用，但保留测试与日后恢复动画的余地）。
- 效果：面板打开期间不再有 15fps 持续重绘，零额外帧；面板隐藏时行为与之前一致。
- 验证：`go test ./internal/ui/ -count=1` 全绿（仅已知 `ld: duplicate -lobjc` 警告）。
- 关联：这是动画/定时唤醒省电系列的一环，与方案 74（动画降帧）同源；72 号的 `paperDark` 缓存处理另一类每帧 O(n) 开销。
