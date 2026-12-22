# 方案 76 — 图片与 PDF 护眼蒙层（暖灰 / 米黄双色可选，强度可调）

> 状态：✅ **已实现 · 2026-12-22**（分支 `feat/plan76-comfort`，基线 tag `pre-76`，3 个 commit：核心 / UI / 测试；见 §七 实现记录）
> 12-22 补 §六 回退策略：git 基线 pre-76 / 分支 feat/plan76-comfort、`comfortEnabled` 熔断开关、可选标记不迁移、改动按 A–G 分块可独立回退
> 触发：用户（20 Dec 22:46–23:13）连续追问「深色主题能否把白底黑字图片/PDF 反色」「哪种方案最省电」「MarginNote 怎么做」「能否对特定图片反色、要黑板色底」「灰色会不会比亮色省电」「护眼模式对 PDF 改动大吗」「护眼模式，蒙一层护眼颜色，参数可调」「暖灰和米黄都想试，都加选项」「页面设置 Note margin 拖出来的区域也要被护眼层覆盖」。
> 关联：`render.go:drawImage`（`imageOps` 缓存）、`pdfbg.go:drawPDFBackground`（`pdfEntry` 缓存）、`media.go` 选区浮动条（`CanCrop` 同类入口）、`document.Background.PDFMargin`、`RawElement.SetAttr`（`items.go`）、72 号（收藏笔墨色/`paperDark` 缓存）、74 号（省电口径）。

## 一、结论与范围

**护眼模式 = 在图片/PDF 之上叠一层半透明的护眼色（不反色、不改像素）。** 与「反色映射」相比：不用逐像素变换、不新增纹理、不翻倍内存、不碰 `renderPDF`/`shrinkPDFs`/`evictPDFs` 渲染缓存管线；稳态每帧只多一次半透明 fill（约等于零）。

- **图片**：逐张手动开关（选区浮动条按钮），标记写在 `<image>` 元素的 `inkComfort` 属性（`SetAttr`），存盘/重启/导出不受影响。
- **PDF**：整页覆盖（含 Note margin 拖出的留白区），不区分 PDF 来源（MarginNote 导出的同样生效——所有 PDF 都走 `drawPDFBackground` 同一路径）。开关放**页面设置**（PDF 页不是可选元素）。
- **颜色**：暖灰、米黄两个选项（用户要两个都试，体验后再砍），加全局强度滑块。
- **不含**：不做反色映射（纯 `255-x` 会把白底变成纯黑，且要逐像素/额外纹理）。

## 二、关键澄清（结论依据）

1. **护眼蒙层 ≠ 反色**。反色要把每个像素按亮度重映射（白底→黑板色、黑字→浅色），每张图/每页 PDF 遍历一遍像素并另存一份纹理，还要处理 PDF 的 DPI 切换 / 低清高清 / 淘汰重建；蒙层只是画完原图再盖一层色，**改动最小、最省电**。
2. **省电**：蒙层不增加帧、不排唤醒（无 `InvalidateCmd`），稳态零额外耗电；它是「观感/护眼」优化，**不是省电优化**（真正省电靠减重绘/减唤醒，见 74 号）。对 LCD 不省电，对 OLED 该区域略省，但这不是目标。
3. **PDF 反而更容易**：`drawPDFBackground`（`pdfbg.go:208-240`）末尾就是 `img.Add(ops); paint.PaintOp{}.Add(ops)`，只需在中间加一次 `paint.PaintOp` 半透明填充，**完全不碰缓存管线**（`renderPDF`/`shrinkPDFs`/`evictPDFs` 不动）。
4. **覆盖整页（含 Note margin）**：`p.Width = pdfW*(1+PDFMargin)`；PDF 正文只在中间 `pdfW`、左留白 `PDFLeftMargin(p.Width)`（`model.go:341-352`）。蒙层裁剪矩形必须用**整页矩形** `p.Width × p.Height`，而不是 PDF 正文区 `pdfW` —— 这样拖 Note margin 滑块拉出的左右留白区也被盖住，且随页宽伸缩自动覆盖。
5. **MarginNote 导出 PDF**：dot 不分来源，导入统一 `NewPDFDocument`（`model.go:358`）建 `Background{Type:"pdf"}` 页 → 统一 `drawPDFBackground`，所以护眼层天然覆盖。

## 三、实现要点

### 3.1 设置（`internal/settings/settings.go`）

- `ComfortColor string`：`"warmgrey"`（暖灰）/`"cream"`（米黄），默认暖灰；缺失按暖灰。
- `ComfortStrength float32`：0–1，默认如 0.35；0/缺失按默认。
- helper：`ComfortColorRGBA()` 返回对应底色（暖灰如 `#8a8680`、米黄如 `#e8dcc0` 一类，实现时微调）、`ComfortAlpha()` 做 clamp。

### 3.2 公共绘制助手（`internal/canvas/comfort76.go` 新建）

- `comfortFill(ops, r image.Rectangle, alpha float32)`：在 `r` 内填半透明护眼色（`paint.FillShape` + `clip.Rect`）。图片/PDF 共用。
- `comfortOn() / comfortAlpha() / comfortColor()` 从全局/设置读取（避免每帧重复解析字符串；可缓存到包级变量，设置变更时刷新）。

### 3.3 图片：`internal/canvas/render.go` `drawImage`

- 在 `imgOp.Add(ops); paint.PaintOp{}.Add(ops)` 之后（同一 `op.Affine` 缩放坐标系内），若 `e.AttrValue("inkComfort") == "1"` → `comfortFill(ops, image.Rect(0,0,b.Dx(),b.Dy()), alpha)`。裁剪到图片矩形。

### 3.4 PDF：`internal/canvas/pdfbg.go` `drawPDFBackground`

- 在 `img.Add(ops); paint.PaintOp{}.Add(ops)` 之后加一层，**但裁剪矩形用整页**（`p.Width × p.Height`，不是 `pdfW`）。注意 `defer op.Affine(...).Push(ops).Pop()` 把 PDF 画在 `pdfW` 坐标里——所以蒙层要么在该 affine 之前用整页坐标画，要么另推一个整页坐标系；实现时以「蒙层覆盖 `[0,p.Width]×[0,p.Height]`」为准。
- 开关：页面设置的「护眼蒙层」直接切 `p.Background` 上的标记（如 `Background` 存 `Raw` 属性或新字段 `Comfort bool`，存盘写回 xopp `Raw`）。

### 3.5 交互入口

- **图片**：`internal/canvas/media.go` 选区浮动条（`CanCrop()` 同类，仅选中单张 `<image>` 时显示）加「护眼蒙层」按钮；`internal/canvas` 加 `ToggleImageComfort() (*Splice)` 做 `SetAttr("inkComfort","1"/"")`，走 undo/redo（同 `Crop` 的 Splice 模式）。
- **PDF**：页面设置面板（57/61 的 `Setup`）里加「护眼蒙层」开关，改 `p.Background.Comfort` 并 `p.Touch()`。
- **颜色/强度**：设置页外观组加两个控件——颜色下拉（暖灰/米黄）、强度滑块（复用现有 `slider` 模式，`0.0–1.0`）。

### 3.6 省电与正确性约束

- 不引入 `InvalidateCmd` / 定时器 / 每帧遍历（颜色/强度读缓存值，不每帧解析）。
- 标记存元素/背景属性，导出与打印仍按原图（`export` 包不读 `inkComfort`）。
- 蒙层只影响屏幕绘制，不写像素、不生成新纹理，无额外内存。

## 四、验收

1. 选中单张图片 → 浮条出现「护眼蒙层」按钮 → 点开图片变护眼；再点关闭恢复；undo/redo 正确。
2. 页面设置里 PDF 页开「护眼蒙层」→ 整页（含 Note margin 拖出的左右留白）都被护眼色覆盖；拖 Note margin 滑块留白变化，蒙层跟随。
3. 设置页可在暖灰/米黄间切换，强度滑块实时生效；重启后保持。
4. MarginNote 导出的 PDF 同样被覆盖（不区分来源）。
5. 颜色切换只改护眼色，不动文档数据；导出/打印仍是原图。
6. `go build ./...` 通过；`go test ./internal/... -count=1` 全绿；新增测试覆盖 ToggleImageComfort 的 undo、蒙层矩形（整页 vs pdfW）、设置默认/clamp。

## 五、文件清单

- 改：`internal/settings/settings.go`、`internal/canvas/render.go`、`internal/canvas/pdfbg.go`、`internal/canvas/media.go`、`internal/ui/settingspage.go`、`internal/ui/panels.go`（页面设置开关）
- 新增：`internal/canvas/comfort76.go`、`internal/canvas/comfort76_test.go`
- 实现时先建独立分支（如 `feat/image-eye-comfort`）以便回退；不动 `renderPDF`/`shrinkPDFs`/`evictPDFs`。

## 六、回退策略（可回退设计，大改版 · 2026-12-22 补）

> 用户：「今天晚上做 76 号更新。你帮我做个方案，方便回退，因为这是个大改版。」
> 原则：**把 76 拆成可整块删掉的东西**——不改原有数据模型/渲染管线的行为，只加「可选标记 + 蒙层绘制 + 一个开关」，任何一层都能独立回退。

### 6.1 Git 基线（先做，再动手）

1. **先把 12-21 那批未提交改动提交成一个基线 commit**（V 两按、hold-drag 去吸附、缩略图定位、72/75/79/80 等 30 个文件），或至少打 tag：`git tag pre-76`——否则 76 的改动和它们混在一起，回退时没法只退 76。确认工作区干净后再开分支。
2. 开分支：`git switch -c feat/plan76-comfort`，76 的全部提交都在这个分支上（一条或几条 commit 都行，建议**按「新文件 / 小接线 / 设置 / UI」分 2–3 个 commit**，回退时可以部分退）。
3. 做完验收后 `git switch xynote-dev && git merge --no-ff feat/plan76-comfort`；**不要 squash**（保留分块 commit，回退粒度细）。
4. **整体回退**（三种）：
   - 合并前：`git switch xynote-dev`（分支原样留着）或 `git branch -D feat/plan76-comfort`；
   - 合并后：`git revert -m 1 <merge-commit>`（或 `git reset --hard pre-76` 若尚未推送）；
   - 只退一面（图片或 PDF）：见 6.4 清单逐块 revert。
5. 若在 `xynote-dev` 直接做（不建分支）：至少 `git tag pre-76`，回退 `git reset --hard pre-76`。

### 6.2 运行期熔断（一个开关关整套）

- `internal/canvas/comfort76.go` 顶部放**一个包级开关** `const comfortEnabled = true`（或 `var ComfortEnabled = true`）；`comfortOn()` 第一行 `if !comfortEnabled { return false }`。
- 关掉它 = 所有蒙层立即不画（图片、PDF 一起失效）；**不改数据**，已存的 `inkComfort`/页面标记还在但被忽略，重新打开即恢复。
- 回退「只想临时关掉」时：改这一个常量、重编；不想重编则用**隐藏设置项**：`settings.Comfort bool`（UI 不显示，默认 true，`json:",omitempty"` 缺省当 true）——`applySettings` 里 `comfortEnabled = s.Comfort`。两者选一：建议**先 const，真要热关再升级成隐藏设置**。
- 开关放在 `comfort76.go`（新文件），回退时删整个文件连带删掉开关。

### 6.3 数据层：可选标记，不迁移、老版本忽略

| 标记 | 位置 | 缺失/旧版行为 | 回退影响 |
|---|---|---|---|
| 图片 `inkComfort` | `<image>` 的 `RawElement` 属性（`SetAttr`/`AttrValue`，xopp 写 `<image ... inkComfort="1">`） | 缺省=无蒙层；旧 xopp 没有该属性时 `AttrValue` 返回 `""`，自然不上蒙层 | 删代码后属性只是个未知属性，Xournal++ 忽略、dot 读写保留；不坏文件 |
| PDF `inkComfort` | `<page>` 级属性（仿 `inkPdfMargin`：`xPage` 加字段、`Encode` 写 `inkComfort="1"`、`Load` 解析到 `Page.Comfort bool`） | 缺省=false | 同上，纯附加属性；**不要**塞进 `Background.Raw`（pdf 背景走 `<background>` 写回，Raw 不参与） |
| 设置 `ComfortColor` / `ComfortStrength` | `settings.Settings`，**加 `json:",omitempty"`**、缺省/越界按默认（暖灰 / 0.35） | 旧 settings.json 无字段 → `Load` 得零值 → helper 回默认 | 删字段后旧 json 多出的键被忽略；不破坏设置 |

- 别名不重命名任何既有字段；`Settings` 新字段一律不带 `omitempty` 以外的变化；`Background` 不动。
- **不做**任何一次性数据迁移（没有「把旧数据改写」），所以回退不需要反向迁移。

### 6.4 改动（按「可独立回退」分组，逐块可删）

| 块 | 文件 | 内容 | 回退方式 |
|---|---|---|---|
| **A 新文件（核心）** | `internal/canvas/comfort76.go`（新） | `comfortEnabled` 开关、`comfortFill(ops, r, alpha)`、`comfortOn/comfortAlpha/comfortColor`（读缓存值） | 删文件 + 去掉下面引用即整体关 |
| **B 绘制接线（最小心：各 1 处）** | `internal/canvas/render.go` `drawImage` 末尾（`paint.PaintOp{}` 后）加 `if comfortOn() && e.AttrValue("inkComfort")=="1" { comfortFill(...) }`；`internal/canvas/pdfbg.go` `drawPDFBackground` 在 `img.Add; PaintOp` **之后、`defer op.Affine(...)` 坐标系之外**加整页 `comfortFill(ops, image.Rect(0,0,p.Width,p.Height))` | 各 3–5 行，删掉即回到原样 | 逐块删；不动 `renderPDF/shrinkPDFs/evictPDFs` |
| **C 数据标记（页面级）** | `internal/document/model.go` `Page` 加 `Comfort bool`；`xopp.go` `xPage` 加 `Comfort string \`xml:"inkComfort,attr"\`` + `Encode` 写 + `Load` 读 | 纯附加字段 | 删字段后旧 `inkComfort` 属性被忽略（数据无损） |
| **D 交互：图片开关** | `internal/canvas/media.go` `ToggleImageComfort() (*Splice)`（仿 `ApplyCrop` 的 `document.Splice`，对 `el.Clone()` 做 `SetAttr("inkComfort","1")` / `DelAttr` 互切）；`internal/ui/panels.go` 选区浮条 `if a.cv.CanCrop()` 旁加一个 `if a.cv.CanComfort()` iconBtn；`internal/ui/clicks.go` 加 `a.selComfort.Clicked` 处理；`app.go` 加 `selComfort widget.Clickable` |  | 删按钮和 click 分支即可，图片标记仍被 B 忽略 |
| **E 交互：PDF 开关** | `internal/ui/panels.go` 页面设置 PDF 区（`Note margin` 滑块旁）加 `toggle(gtx, &a.pdfComfortB, "Eye comfort")`；`clicks.go` 同步 `p.Comfort` + `p.Touch()` + `saveSettings` |  | 删开关即回到「只靠 C 的边读边忽略」 |
| **F 设置页颜色/强度** | `internal/settings/settings.go` 两个字段 + `ComfortColorRGBA()/ComfortAlpha()`；`internal/ui/settingspage.go` Appearance 组加「护眼颜色」（暖灰/米黄 pick）+「护眼强度」滑块；`app.go` `comfortColorP/comfortStrengthF` + `applySettings/collectSettings` 接线 |  | 删两组 UI 即回默认色/强度 |
| **G 测试** | `internal/canvas/comfort76_test.go`（新）、`internal/ui` 若干 |  | 随块删 |

- 回退顺序建议：**先 6.2 开关关掉**（零风险即时生效）→ 再看是否整块删；完全回退就 `git revert` 分支的 commit。
- **不动**：`internal/export`（导出/打印仍按原图）、`renderPDF`/`shrinkPDFs`/`evictPDFs`、PDF 缓存管线、`RawElement`/`Page` 既有字段语义、任何持久化格式的已有键。

### 6.5 回归防线（防回退后残留）

- 新增测试只测 76 自己的东西（`comfortFill` 的 rect/alpha、`ToggleImageComfort` 的 undo、`xopp` 的 `inkComfort` 往返、设置默认/clamp）；**不改**既有测试的预期，回退 76 时既有测试照常绿。
- 新建 `internal/canvas/comfort76_test.go` 与被改文件分离，revert 时不会碰到无关断言。
- 验收后跑一遍 `go build ./... && go test ./internal/... -count=1`（仅已知 `ld: duplicate -lobjc` 告警）；回退后再跑一次确认全绿。

## 七、实现记录（2026-12-22）

- **Git**：基线 commit `47a26f9`（12-21 批次）+ tag `pre-76`；分支 `feat/plan76-comfort` 上 3 个 commit：`facb93f` 核心、`715de02` UI、`1173133` 测试（另有一个文档 commit 收尾）。回退：`git revert -m 1 <merge>` 或 `git reset --hard pre-76`。
- **核心（`internal/canvas/comfort76.go`）**：`const comfortEnabled = true` 熔断；`ComfortAttr = "inkComfort"`；`comfortOn/comfortAlpha/comfortFill(ops,x0,y0,x1,y1)`（用 `fillBox` pt 坐标）；`imageVeil(ops,w,h)`（图片像素坐标，在 `drawImage` 的 affine 内）；`comfortPage(ops,p)`（整页 `0..p.Width × 0..p.Height`）；`CanComfort/ImageComfort/ToggleImageComfort`（`Splice` + `SetAttr`/`DelAttr`）；`TogglePageComfort/PageComfort`（走 `document.SetFormat` 一步 undo）。
- **屏幕专属（偏离 §3.3/3.4 的一处）**：蒙层**不在** `drawImage`/`drawPDFBackground` 里无条件画（那样 export PNG/`DrawPage` 也会带）；改为 `drawItem`/`drawItems` 多带一个 `veil *Canvas` 参数——屏幕路径（`syncPage → recordChunk`、`selection.draw`）传 `c`，`DrawPageLOD`/`DrawItem`（export、模板、贴纸）传 `nil`。PDF 蒙层画在 `syncPage` 录 `pc.bg` 的末尾（`DrawBackgroundUnder` 之后），并把 `p.Comfort/comfortAlpha/ComfortColor` 拼进 `bgKey` 的 key 里保证切换会重录。导出 PDF（`export/pdf.go` 自绘）与 PNG 均不带蒙层。
- **数据**：`Page.Comfort bool`（`model.go`，`Clone` 带；`history.go` `PageFormat.Comfort` 走 `SetFormat`）；`xopp.go` `xPage.Comfort xml:"inkComfort,attr"`、读出 `Comfort: xp.Comfort=="1"`、写出 `if p.Comfort { writeAttr(b,"inkComfort","1") }`；图片用 `<image inkComfort="1">`（`RawElement` 属性，xopp 原有 `writeAttrs` 路径自动往返）。
- **设置**：`settings.Settings.ComfortColor`（`"warmgrey"`/`"cream"`，`omitempty`）、`ComfortStrength float32`（`omitempty`，缺省/越界=0.35）；`ComfortColorName()/ComfortStrengthFrac()/ComfortColorRGBA()`（暖灰 `#8A8680`，米黄 `#E8DCC0`）。`Canvas.ComfortColor/ComfortStrength` 由 `applySettings→applyComfort()` 推入。
- **UI**：选区浮条 `CanComfort()` 时显示 `gComfort`（`icons.ActionVisibility`）按钮（active=当前图片有蒙层）→ `ToggleImageComfort`；页面设置 PDF 区（Note margin 下）`pdfComfortB`「Eye comfort veil」开关 → `TogglePageComfort`；设置页 Appearance 组「Eye comfort colour」pick +「Eye comfort strength」滑块（`comfortStrengthF`，`max(0.01, min(1, v))`）。
- **测试**：`internal/canvas/comfort76_test.go`（ToggleImageComfort undo/redo、comfortFill 强度 0 不画、整页矩形含 Note margin、TogglePageComfort undo/非 PDF 不动）；`internal/settings/comfort76_test.go`（默认/clamp/颜色）；`internal/document/comfort76_test.go`（`inkComfort` 往返 + `Clone`、`<image inkComfort>` 往返）。既有测试零改动。
- **验证**：`go build ./...` 通过；`go test ./internal/... -count=1` 全绿（含 ui 49s；仅已知 `ld: duplicate -lobjc` 告警）。

### 续（22 Dec 23:40 — 强度滑杆 = 开关）

- **用户**：「页面开关虽然关掉了，strength 滑动条要留着，而且滑杆要有效：滑到 0 = 不开护眼；往右滑 = 开护眼，按比例增加」。
- **语义**：PDF 护眼不再看 `doc.ComfortPDF` / `p.Comfort` 标记，只看 `Canvas.ComfortStrength`——`0` 不画，`>0` 画全页（含 Note margin）并按强度缩透明度。`comfortOn()` = `comfortEnabled && ComfortStrength > 0`；`pageComfortOn(p)` 改为 `p.Background.Type=="pdf" && c.comfortOn()`。旧文件里的 `inkComfort` 标记仍原样往返（不丢数据），只是不再决定显隐。
- **设置**：`ComfortStrengthFrac()` 0 现在是合法值（0..1 原样返回，越界才回退 0.35）；`Default()` 显式带 `ComfortStrength: ComfortDefaultStrength(0.35)`，所以旧 settings.json（无键）仍是 0.35，而滑块拖到 0 后写出的 `0` 保持为关。滑块拖动改为 `max(0, min(1, v))`（去掉 0.01 下限）。
- **删除**：`Canvas.ToggleDocComfort()`（已无 UI 调用）；`document.SetDocComfort`、`Document.ComfortPDF`、`Page.Comfort` 数据字段保留（xopp 往返测试仍覆盖，无 UI 入口）。
- **测试**：`canvas/comfort76_test.go` 改为新语义（强度 >0 即画、0 不画、强度变动即换 cache key、滑到 0 同帧关）；`settings/comfort76_test.go` 补「0 保持 0」；新增 `ui/comfort_slider_test.go`（0 关 / 0.5 开 / 回 0 关）。`go test ./internal/...` 全绿。
