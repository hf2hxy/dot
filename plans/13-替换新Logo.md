# 方案 13 — 替换新 Logo（双曲线，XY=k）

> 状态：✅ **已完成（2026-12-17，第二版）**：用户提供优化后的双曲线图案截图（白底 + 灰墨 + 两条白色双曲线三等分直径），源图存档 `plans/assets/logo-hyperbola-source-v2.png`，抠透明底后生成 `assets/logo.png`（1024×1024，黑 mark + 透明底，边缘平滑抗锯齿）；旧版备份为 `assets/logo-old2.png`。跑 `sh scripts/make-icons.sh` 重生 logo-mark/全部 icon/AppIcon.icns/dot.ico/docs logo；同步 `android_mobile/ui/assets/logo-mark.png` 与两端 `appicon.png`（新紫底圆角图标 512）。代码零改动。
> 需求：用户 2026-12-16 提供双曲线图案 logo（笔记名 XY note，XY=k 即双曲线），要求替换原来的「笔点」logo；2026-12-17 更新为优化版（两条双曲线、三等分直径、灰色调深了一点）。
> 新素材：用户截图 `截屏2026-12-16 23.52.00.png`（304×276，白底 + 灰圆 (96,96,96) + 两条白双曲线）。

## 一、现状：logo 是一条「源图 → 脚本生成全部」的链

| 环节 | 文件 | 说明 |
|---|---|---|
| 源图 | `assets/logo.png` | 450×450，**黑 mark + 透明底**；这是唯一的输入 |
| 生成器 | `tools/icons/main.go` | 读源图，用 `tint()` **按 alpha 染成单色**（颜色被丢弃） |
| 生成脚本 | `scripts/make-icons.sh` | `go run ./tools/icons` + 生成 macOS `AppIcon.icns` + 复制 README logo |
| App 内 mark | `internal/ui/assets/logo-mark.png` | 256px 白 mark（代码再按主题染黑/白） |
| 手机端 mark | `android_mobile/ui/assets/logo-mark.png` | 256px，**脚本不生成，历史手动副本** |
| App 图标 | `assets/icon-{16,32,48,64,128,256,512,1024}.png`、`assets/dot.ico`、`assets/AppIcon.icns` | 紫底圆角方块 + 白 mark |
| 文档 logo | `docs/public/images/logo.png` | 由脚本从 `icon-256.png` 复制 |

代码使用点（`logoMark` / `logoMarkOutlined`）——**都不用改**，都从同一 mark 读取：
- `internal/ui/logo.go`：`logoMark()`、`logoMarkOutlined()`，深色主题用白、浅色主题用 `logo.dark`（黑）
- `internal/ui/home_side.go`（侧栏品牌）、`internal/ui/panels.go`（标题栏）、`internal/ui/recap.go`（分享图水印）、`internal/ui/clicks.go`（点 logo 回主页）
- `android_mobile/ui/logo.go` 同上镜像

## 二、关键约束（必须先处理，否则替换失败）

`tools/icons/main.go` 的 `tint()` **只取 alpha 通道**，把所有不透明像素染成同一颜色。而新双曲线图是**双色**（灰圆 + 白双曲线）：

- 若原样当源图：白底不透明，`inkBounds` 会把整张图当 mark；tint 后黑圆和白缝线**都变成同一色**，缝线消失，且有一大块白底方块。
- 所以必须先预处理成**「单色剪影 + 透明底」**：保留灰圆（抠成黑 mark），**把白色双曲线转成透明**（曲线露出底色），白底也转透明。

这样处理后完全契合现有机制：App 内深色主题=白圆+透明缝，浅色主题=黑圆+透明缝；App 图标=紫底+白圆+紫色缝。代码零改动。

## 三、执行步骤（推荐方案：镂空缝线，复用现有链）

1. **预处理源图**（一次性）：
   - 把 `plans/assets/logo-basketball-source.png` 的白底与白色缝线转透明，只留黑色圆盘；黑白交界处做 fuzz/抗锯齿处理，避免白边。
   - 输出透明底 PNG，覆盖 `assets/logo.png`（原图先备份为 `assets/logo-old.png`）。
   - 这一步可用 ImageMagick 或一次性 Go 小工具（本机 pip 装库会被 SIGTERM，不用 Python 第三方库）。
2. **重新生成全部图标**：在项目根跑 `sh scripts/make-icons.sh`（需 `PATH` 含 Go、`iconutil` 可用则自动重建 `AppIcon.icns`）。
3. **同步手机端**：把新生成的 `internal/ui/assets/logo-mark.png` 复制成 `android_mobile/ui/assets/logo-mark.png`。
4. **不改动**：`internal/ui/logo.go`、`android_mobile/ui/logo.go`、各调用点——全部复用现有 `logoMark`。

## 四、备选方案（保留「黑圆 + 白缝」双色原貌）

如果希望缝线**始终为白色**（不镂空、不随主题变色），则现有 `tint()` 不够用，需改：
- `tools/icons/main.go`：新增双色合成路径（圆心一色、缝线另一色），App 图标单独处理；
- `internal/ui/logo.go` / `android_mobile/ui/logo.go`：新增 `logoTwoTone` 绘制，深浅主题各准备一份；
- 工作量中等，且要重新验证浅色主题下的可读性。
- 默认**不采用**，除非用户明确要白缝线。

## 五、注意点

- **图片非正方形**（1504×1568，比例 0.96）：生成器用 `inkBounds` 按实际墨迹裁剪，App 内 mark 不受影响；但 `AppIcon.icns` 用 `sips -z` 强制方形，会被轻微拉伸——如有需要先把源图补成正方形。
- **README / 官网 logo** 会随脚本自动更新（`icon-256.png` → `docs/public/images/logo.png`）。
- **明暗主题**：务必在深色和浅色主题下都截屏确认 mark 可见（现有 `logo.dark` 机制应自动生效）。
- **备份**：替换前备份 `assets/logo.png` 和各 mark，便于回退。

## 六、验收

1. `go build ./...` + `go test ./internal/... ./android_mobile/...` 绿。
2. 深色主题 + 浅色主题各截屏：侧栏品牌、标题栏、分享图水印都是新双曲线 mark 且清晰。
3. macOS App 图标、Windows `dot.ico`、Linux 各尺寸图标均为新 logo。
4. 手机端 mark 与桌面端一致。

## 七、命令速查

```bash
cd ~/Developer/dot
export PATH="$HOME/Developer/go/bin:$PATH"
# 1) 预处理源图（覆盖 assets/logo.png，原图先备份）
cp assets/logo.png assets/logo-old.png
# ... 把 plans/assets/logo-basketball-source.png 抠成透明底黑圆 → assets/logo.png
# 2) 全链条重新生成
sh scripts/make-icons.sh
# 3) 同步手机端
cp internal/ui/assets/logo-mark.png android_mobile/ui/assets/logo-mark.png
# 4) 验收
go build ./... && go test ./internal/... ./android_mobile/...
```
