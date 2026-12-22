# 方案 03 — PDF 导入后增加批注空间（MarginNote 式）

> 状态：✅ 已完成（2026-12-15）—— 仅部分 A（左右留白）；部分 B 仍暂缓。
> **12-23 修订（追加）**：**note margin 改为「只加在右侧、PDF 钉在页面左缘」**（用户：「PDF 上的字跟着 note margin 移动，希望字固定」）。`PDFLeftMargin` 恒 0 + 新增 `PDFRightMargin = pdfW*PDFMargin`；`pdfbg.drawPDFBackground` 去掉 left 偏移；`find/highlight` 字框不再右移；`pdf.Overlay` 新增 `RightMargin`（`stamp` 只加宽 MediaBox 右侧、不平移原页对象）；导出 `final.go` 传 `RightMargin`。详见 `plans/08-二次开发批次.md`「步骤 4 追加」。
>
> **执行摘要**：`Background.PDFMargin`（0–0.5，`NewPDFDocument` 默认 0.2）；`PDFNativeWidth/PDFLeftMargin` 助手；`drawPDFBackground` 按原尺寸居中绘制；`find.go`/`highlight.go` 字框换算带偏移；导出 `pdf.Overlay.LeftMargin` 让 `stamp` 加宽 MediaBox 并右移原页对象（`export/final.go` 赋值）；`panels.go` SIZE 区 PDF 页「Note margin」滑杆（0–50%，拖拽预览、松手一步撤销）；`xopp` 写/读 `inkPdfMargin`。测试：`document/pdfmargin_test.go`、`canvas/pdfmargin_test.go`、`ui/pdfmargin_test.go`、`ui/pdfmargin_shot_test.go`（DOT_SHOTS 截图）；原 `find_test`/`export_robustness_test` 两处 PDF 测试改为显式 margin=0。**未做**：`PageTemplate`（NEW NOTEBOOKS 默认页模板）里没加 `PDFMargin`——模板面对的是新笔记本的 solid 页，PDF 留白是 PDF 页自己的属性，导入时默认 20% 已覆盖；Android 双副本未同步（Mac 优先）。
> 目标：导入 PDF 后，在左右两侧留出可书写区；进阶：能在任意一行文字下方分割出书写空间。
> 项目路径：`~/Developer/dot`
> 用户原话：「导入 pdf 以后，能否增加左右两侧的书写面积，就像 marginote 一样，最好任意一行文字的下面也能分割出书写空间。」
>
> **✅ 用户已拍板（2026-12-15）：先做部分 A（左右留白），部分 B 暂不做。留白设最大值、范围内用户自己拉；导入后再设置（非导入中）。具体参数见「决策」段。**

---

## 可行性结论：左右留白完全可行；"任意行下分割"是另一个量级

### 现状机制（关键）

- PDF 导入：`app.go:148 insertPDFPages` → `document.NewPDFDocument(path, sizes)`（`model.go:320`），**一页 = PDF 一页**，页面 `Width/Height` 直接取 PDF 原生尺寸（`pdf.PageSizes`，`pdf.go:150`）。
- PDF 背景绘制：`pdfbg.go:235` 用 `p.Width/sz.X, p.Height/sz.Y` **把 PDF 拉伸铺满整页**。
- 书写命中：`canvas.go:691 pageAt` 判定 `0 <= X <= p.Width, 0 <= Y <= p.Height`，即**整页可写**，但 PDF 图盖满整页，所以视觉上"没地方写"。
- 页面尺寸改动入口已存在：`app.go:1436` 对 PDF 页有 "a PDF page keeps its size" 的保护，改尺寸逻辑集中在这里。

### 核心洞察

**不是"加宽页面"那么简单**——直接加宽 `p.Width` 会把 PDF 一起拉宽变形。正确做法是把 PDF 背景从"拉伸铺满"改成"按原始比例绘制在中间、两侧留空"，同时把页面逻辑宽度加大，让留白区成为可写区域。

好消息：`pdf.PageSizes` 已经能拿到每页原生宽高，留白所需的数据现成。

---

## 两部分拆解

### 部分 A：左右留白批注区（MarginNote 基础，可行，中等改动）

做法：给 PDF 页增加"留白"属性（左右各留多少），页面逻辑宽度 = PDF 宽 + 左留白 + 右留白，PDF 居中绘制，两侧留白是可写区域。

| 文件 | 改动 |
|---|---|
| `internal/document/model.go` | `Background`/`Page` 增加留白配置（如 `MarginLeft/MarginRight`，每页可存）；或用一个 `PdfLayout` 结构 |
| `internal/document/model.go:320 NewPDFDocument` | 造页时 `Width = pdfW + left + right`，记录 PDF 原始尺寸与偏移 |
| `internal/canvas/pdfbg.go:207 drawPDFBackground` | **核心**：改拉伸为"按原比例、居中偏移绘制"，X 方向加左侧留白偏移，不再用 `p.Width/sz.X` 拉伸 |
| `internal/canvas/canvas.go:691 pageAt` | 用加宽后的 `p.Width` 判定，两侧留白区自然可写 |
| `internal/ui/panels.go` 页面设置 | 加"批注留白"控件（无/窄/宽，或左右各输入 pt），导入时可选 |
| `internal/document/xopp.go` | 留白属性写进自定义属性，保证存/读不丢（Xournal++ 原生不认，需自定义 `ink*` 属性） |
| `internal/ui/exportdlg.go` | 导出 PDF 时，宽页要能正确容纳留白区（现按页尺寸导出，天然支持） |

- **优点**：改动集中（核心就 `pdfbg.go` 一处绘制逻辑），PDF 不变形，两侧可写可导出。
- **验收**：导入 PDF → 设留白 → PDF 居中不变形 → 左右写字 → 导出 PDF 留白与笔迹都在。

### 部分 B：任意一行文字下方分割书写空间（MarginNote 招牌功能，工程量大）

这部分**和部分 A 不是一回事**，难度高一档，需要如实说明：

- 它要求：识别 PDF 里的文字行位置 → 在某一行下方"撑开"一条空白带 → 下方内容整体下移 → 在空白带里写字 → 导出时保持这种重排。
- 依赖：PDF 文字坐标提取。项目已有 `internal/pdf/text.go`（`FPDFText_GetText` 能取文字，但**未必带逐行坐标**。需确认 `FPDFText_GetCharBox`/`GetRect` 是否可用）。
- 数据模型：一页 PDF 会被"切成"多段垂直块，块间插入可写空白——这是**页面内部的可变布局**，现有 `Page` 是"一张图 + 一层笔迹"的扁平模型，装不下这种结构。

| 文件 | 改动 |
|---|---|
| `internal/pdf/text.go` | 新增按行取文字框坐标（char box / rect），定位每行的 Y 区间 |
| `internal/document/model.go` | 引入"PDF 分段/留白块"数据结构（页内多个 PDF 片段 + 插入的空白段），是模型级扩展 |
| `internal/canvas/pdfbg.go` | 按分段绘制 PDF（只画各段、跳过留白带），而非整页一张图 |
| `internal/ui/` | 交互：点击某行下方 → 插入书写带；拖动调整带高度 |
| `internal/document/xopp.go` | 自定义存储分段结构，兼容 Xournal++（对方不认会降级为整页） |
| `internal/ui/exportdlg.go` | 导出按重排后的布局输出 |

- **优点**：真正做到 MarginNote 式"文字间批注"。
- **缺点**：改动深、风险高，且 Xournal++ 格式不兼容（分段结构对方打不开）。**建议在部分 A 稳定后、确有必要再做。**
- **验收**：导入 PDF → 点某行下方插入空白带 → 在带内写字 → 上下文字自动分开 → 导出 PDF 布局正确。

---

## 决策：先做部分 A（已定），部分 B 暂缓

用户 2026-12-15 拍板：**先做 A（左右留白），不做 B**。用一段时间确有必要再评估 B（它本质是一个 MarginNote 级核心功能，需确认 PDF 逐行坐标提取可行、且接受 xopp 兼容性下降）。

### 部分 A 的交互决策（已定）

| 项 | 决策 | 理由 |
|---|---|---|
| 最大值 | **两侧留白合计 ≤ PDF 原页宽的 100%**（A4 约 595pt，单侧约 298pt）；滑杆范围 0–100%，默认 20%（两侧各 10%） | 2026-12-16 由 50% 上限放宽到 100%，给批注留更大侧栏 |
| 设置时机 | **导入后设置，不在导入过程中设** | ①导入时用户还不知道要在哪写；②一次可能导入几十页，导入中弹设置很烦；③导入后可随时调、每页可不同 |
| 控件位置 | 页面设置面板 `panels.go` 的 **SIZE 区**（仅 PDF 页显示），用现成的 `a.slider` 组件；并配到"NEW NOTEBOOKS 默认页" | SIZE 区已有尺寸/∞ Unlimited 控件，语义一致；面板已有滑杆组件可直接复用 |
| 参数粒度 | 一个百分比滑杆（两侧对称）即可；如需左右不对称，后续再加两个独立值 | 先简单，覆盖主流需求 |

> 注：留白是"PDF 原页宽"的百分比，存在每页的 Page/Background 上；页面逻辑宽度 = PDF 宽 × (1 + 留白比例)，PDF 按原尺寸居中绘制，两侧百分比区域即书写区。

### 落到代码的具体点（部分 A）

| 文件 | 改动 |
|---|---|
| `internal/document/model.go` | `Background`/`Page` 增加 `PDFMargin`（0–1 的比例）；`NewPDFDocument` 造页时页面 `Width = pdfW*(1+margin)`，记下 pdfW 与偏移 |
| `internal/canvas/pdfbg.go:235 drawPDFBackground` | 核心：不再 `p.Width/sz.X` 拉伸，改为按 `pdfW` 原尺寸绘制 + 左侧 `pdfW*marginL` 偏移 |
| `internal/canvas/canvas.go:691 pageAt` | 用加宽后的 `p.Width` 判定，两侧留白自然可写 |
| `internal/ui/panels.go` SIZE 区（约 1195 行） | PDF 页加 `a.slider(…, "Margin", "20%")`，范围 0–100% |
| `internal/settings/settings.go` / `app.go` | 默认页模板加 `PDFMargin`，"NEW NOTEBOOKS" 可设默认留白 |
| `internal/document/xopp.go` | 存成自定义 `ink*` 属性（如 `inkPdfMargin`），保证 dot! 存/读不丢；Xournal++ 不认则忽略，PDF 原页仍显示 |
| `internal/ui/exportdlg.go` | 按加宽后的页尺寸导出，笔迹与留白都在 |

---

## 验收方式（零安装）

- 导入 PDF → 设留白 → 截图看 PDF 是否居中不变形、两侧是否可写。
- 在留白区写字 → 导出 PDF → 检查笔迹与留白都在、位置正确。
- `go test ./...` 全绿，尤其 `pdfbg_test.go`、`pdfuse_test.go`、`xopp_test.go`。
- 部分 B 若做：额外验证文字提取坐标准确、分段导出正确。

## 命令速查

```bash
cd ~/Developer/dot
export PATH="$HOME/Developer/go/bin:$PATH"
export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.5.sdk
go run ./cmd/dot
go test ./...
```
