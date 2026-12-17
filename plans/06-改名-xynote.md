# 方案 06 — 项目改名：dot! → xynote

> ⚠️ **后续修订（2026-12-16）**：本方案当时因「更新器依赖」而保留的 `dot-*` 产物文件名，现由**方案 24**（禁用自动更新）与**方案 25**（产物文件名改 xynote）接手——更新器已整体禁用，`dot.app`/`dot.exe`/`dot-*.dmg` 等产物名已改为 `xynote.*`。下文涉及「保留 dot-* 文件名（更新器依赖）」的表述以方案 24/25 为准。L2/L3 内部标识（模块名/`cmd/dot`/数据目录/`.dott`/bundle id/appid/`RepoURL`/NOTICE）仍按本方案保持不动。
>
> 状态：✅ L1 已完成（2026-12-15）——只做品牌显示名改名 `dot!` → `xynote`；L2（模块名/`cmd/dot`/数据目录/`.dott`/bundle id/appid）与 L3（`RepoURL`/NOTICE/LICENSE）**未动**。
>
> **执行摘要**：Go 字符串字面量里用户可见的 `dot!` → `xynote`（app 窗口标题、menus 菜单/About/Hide/Quit/on GitHub、settingspage About/开机文案、palette、whatsnew、updates 14 处、live、panels、tour、hometour、recap、accountintro、profiles、avatar、signin 网页、update 错误文案、live/session note）；字标 `home_side.sideBrand`/`panels.titlePill` 改 `"xy"`(cText)+`"note"`(cAccent)；`cmd/dot/main.go` `app.Title("xynote")`；`dottfile.go` 报错文案；`xopp.go` creator `"xynote 0.3"`；打包 `package-macos.sh`（CFBundleName/DisplayName、卷名、下载说明）、`dot.desktop Name=xynote`、`install.sh`、`dot-mime.xml`、`tools/winres` ProductName/CompanyName/FileDescription、`.github/workflows/release.yml` 签名 `-n`。测试 `palette_test.go`、`tools/winres/main_test.go` 断言同步。**保留**：`dottfile` `inkMeta.App:"dot!"`（格式标识）、`local.dot.app` Identifier、`dot-*.dmg`/`dot.app` 文件名（更新器依赖）、Go 模块/`cmd/dot`/数据目录/`.dott`。全量 build/test 绿。
> 背景：用户 2026-12-15 19:08「我想改为 xynote，你帮我看下哪些地方需要改动」
> 项目路径：`~/Developer/dot`

---

## 结论先行：改名分三层，风险完全不同

| 层 | 改什么 | 风险 | 建议 |
|---|---|---|---|
| **L1 品牌显示名（必改）** | 窗口标题、菜单/About、字标、打包名、安装器名 | 低，纯文案 | ✅ 一定要改，用户能看到的都在这层 |
| **L2 技术标识（改动大、波及全库）** | Go 模块名 `module dot`、`cmd/dot` 目录、`app.dot.*` 包 id、`local.dot.app` bundle id、数据目录 `…/dot`、文件扩展 `.dott` | 高，容易牵连编译/数据/兼容 | ⚠️ **默认不动**，见下「为什么不建议动」 |
| **L3 上游指向（不能动）** | `RepoURL`、GitHub 链接、NOTICE 版权、`anikchand461/dot` | 改了会丢上游/丢许可 | ❌ 保持原样（Apache 2.0 要求保留版权与 NOTICE） |

**一句话建议**：**只做 L1（显示名）**——让软件各处看起来叫 xynote，但内部技术标识全部保留。这样零风险、不影响已有数据和编译。L2 若你真想改，单独做一轮并接受兼容代价（见文末）。

---

## L1：必改的「显示名」清单（具体到文件）

| # | 文件:行 | 现状 | 改为 |
|---|---|---|---|
| 1 | `internal/ui/app.go:904` | `name + " — dot!"` | `name + " — xynote"`（窗口标题） |
| 2 | `internal/ui/menus.go:269` | 菜单栏标题 `"dot!"`、`About dot!`、`Hide dot!`、`Quit dot!` | `"xynote"`、`About xynote`、`Hide xynote`、`Quit xynote` |
| 3 | `internal/ui/home_side.go:367` | 字标 `word("dot", cText), word("!", cAccent)` | 拆成 `word("xy", cText), word("note", cAccent)` 或整体 `word("xynote", cAccent)`（需看排版宽度） |
| 4 | `internal/ui/settingspage.go:442` | `"dot! " + update.Version` | `"xynote " + update.Version` |
| 5 | `internal/ui/settingspage.go:446` | `"dot! on GitHub"` | `"xynote on GitHub"`（链接 RepoURL 不动） |
| 6 | `internal/ui/palette.go:176,179` | `"dot! " + update.Version`、`"dot! on GitHub"` | `"xynote " …` |
| 7 | `internal/ui/whatsnew.go:149` | `"What's new in dot! "` | `"What's new in xynote "` |
| 8 | `internal/ui/updates.go:86,113,115,155,167,196,198,328-334` | 8 处 `"dot! " + v + …` 更新提示 | 全部 `"xynote " + …` |
| 9 | `internal/ui/recap.go:135` | `rcLabel(…, "dot!", …)` | `"xynote"` |
| 10 | `internal/ui/hometour.go:18` | 引导文案 `"dot! saves each notebook…"` | `"xynote saves each notebook…"` |
| 11 | `internal/ui/avatar.go:109,159` | 报错/提示里的 `dot!` | `xynote` |
| 12 | `internal/ui/settingspage.go:411` | `"When dot! opens."` | `"When xynote opens."` |
| 13 | `internal/ui/updates.go` 其它注释性文案（注释可不改） | 注释里的 dot! | 注释随意，可不改 |
| 14 | `scripts/package-macos.sh` | `CFBundleName/DisplayName`=`dot!`、`CFBundleIdentifier`=`local.dot.app`、dmg 名 `dot-…`、卷名 `dot!` | 前两个改 `xynote`；**Identifier 建议保留或改 `local.xynote.app`**（改了 macOS 会当成新 App，旧数据目录不同步——见 L2 说明） |
| 15 | `packaging/linux/dot.desktop` | `Name=dot!` | `Name=xynote`（`Exec=dot`/`Icon=dot`/文件名可保持） |
| 16 | `tools/winres/main.go:95-96` | `CompanyName/FileDescription/ProductName`=`dot!` | `xynote`；`OriginalFilename`=`dot.exe` 可保留或改 `xynote.exe` |
| 17 | `tools/icons/main.go:1,146` | 注释 `dot!` | 注释可不改 |
| 18 | `README.md`（33 处 `dot!`）、`docs/`（官网 61 文件） | 品牌文案 | 若要对外改名一并改；否则留说明「本项目基于 dot!」 |

### L1 补全：全库 `dot!` 共 249 处（含注释），其中**用户可见文案**还有这些文件（第一版清单漏了）

| 文件 | 可见文案 |
|---|---|
| `internal/ui/live.go:398,634,640,664,866` | `"Waking dot!'s server…"`、`"close dot!, the others carry on"`、`"In dot!, they choose Join room…"` 等 5 处 |
| `internal/ui/panels.go:1242,1410` | `"dot! opens with this page…"`、`"Get dot! " + rel.Version` |
| `internal/ui/tour.go:52` | `"Welcome to dot!"` 引导标题 |
| `internal/ui/accountintro.go:105` | `"Without an account dot! works fully offline…"` |
| `internal/ui/profiles.go:106` | `"… is already open in another dot! window"` |
| `internal/ui/recap.go:198` | 分享图上的 `"made with dot!"` 水印 |
| `internal/ui/home_view.go:493` | 小标签里的 dot! |
| `internal/ui/keys.go:306` | 注释（可不改） |
| `internal/ui/enterfx.go:25`、`internal/ui/split.go`、`internal/ui/shortcuts.go` 等 | **纯注释，可不改** |

> 说明：`internal/ui/menubar.go`、`internal/menubar/menubar_darwin.go` 里的 `dotMenuFill`/`dotMenuChosen` 是 **cgo 函数名，不是显示文案**，**不要改**。

### L2 补充：文件元数据里的 `dot!`（改不改要权衡）

| 位置 | 现状 | 说明 |
|---|---|---|
| `internal/document/xopp.go:29` | `const creator = "dot! 0.3"` | 写进 .xopp 的创建者标记。改了不影响读取，但 Xournal++ 等外部软件看到的是创建者名。**可改可不改**（改成 `"xynote 0.3"` 也安全） |
| `internal/document/dottfile.go:94` | `inkMeta{App: "dot!", …}` | `.dott` 文件内元数据。**建议保留**——这是文件格式标识，读取时可能用于判定来源；改名会使与旧版本/上游读写不一致 |
| `internal/document/dottfile.go:117,135` | 报错 `"not an dot! file"` | 校验错误文案，可改 `"not a xynote file"`（不影响逻辑） |
| `internal/update/install_*.go` 多处 | 更新报错/提示里的 dot! | 可改（属 L1 文案） |

---

## L2：技术标识——默认不改，改了要知道代价

这些位置**不**影响用户看到的「xynote」，但若你要连"内部身份"一起换，按代价从高到低：

| 标识 | 位置 | 改了会怎样 |
|---|---|---|
| **数据目录** `…/dot`（设置/统计/贴纸/头像/缩略图） | `settings.go:143,151`、`stats.go:143`、`profile.go:85`、`marks.go:47`、`avatar.go:54`、`thumbcache.go:115`、`pictures.go:173` | **旧数据全部读不到**（要迁移/拷贝目录）；新建才是 `…/xynote`。**建议不改**，或改后用 `mv` 迁过去 |
| **笔记本文件夹** `~/Documents/dot` | `settings.go:232 DefaultDir` | 同上——已有笔记本不显示，要手动挪 |
| **文件扩展** `.dott` | `dottfile.go:40`、`packaging/linux/dot-mime.xml`、xopp 导出等 | **不兼容**：旧文件打不开，且 Xournal++ MIME 也得改。**强烈建议不动** |
| **Go 模块名** `module dot` 及全部 import `dot/internal/...` | `go.mod:1` + 全库 import | 全局搜索替换 + `go build` 验证；`-X dot/internal/update.Version` 也得跟着改；**容易漏、无用户可见收益，不建议** |
| **`cmd/dot` 目录** | `cmd/dot/`、`scripts/*.sh`、`tools/winres` 的 `-out cmd/dot` | 可改 `cmd/xynote`，但要同步所有引用；影响小但工作量中 |
| **macOS Bundle ID** `local.dot.app` | `package-macos.sh` | 改了 macOS 视为新应用（旧版偏好/文件关联另算）；可选 `local.xynote.app` |
| **Android appid** `app.dot.tablet` / `app.dot.mobile`、`-name "dot"`、java 包 `app/dot` | `android_tab/build.sh:72`、`android_mobile/build.sh:72` | 改了就是另一个 App（不能覆盖升级旧版）；手机端独立副本同理 |
| **Linux 可执行/图标名** `dot` | `packaging/linux/install.sh`、`dot.desktop` | 命令名 `dot` 改 `xynote` 要同步；可选 |

### 为什么不建议动 L2
- **数据/文件兼容**：`.dott` 扩展、`…/dot` 目录是用户已有笔记的命根子，改了等于换格式。
- **零用户可见收益**：用户看到的是 L1，看不出内部模块叫 dot 还是 xynote。
- **改错代价高**：Go 模块名 + import 全库牵连，漏一处就编译不过；Android appid 改了无法升级。

---

## L3：不能动（法律/上游）
- `internal/ui/logo.go:91 RepoURL = https://github.com/anikchand461/dot` — 指向上游源码，保留。
- `NOTICE` / `LICENSE` / 版权声明 — Apache 2.0 要求保留，**不得删除或改写**。
- `README.md` 里的上游安装链接、release 下载地址 — 保留。

---

## 推荐执行方案（只做 L1，最小风险）

1. 全局把**用户可见文案**里的 `dot!` → `xynote`（上表 1–11、14–16 的 `Name/DisplayName/ProductName` 等；`settingspage/palette/whatsnew/updates/hometour/avatar/recap/app/menus` 逐处改）。
2. 字标 `home_side.go:367` 的 `dot` + `!` 拆词改 `xy` + `note`（或整体）。
3. `package-macos.sh` 的 `CFBundleName/DisplayName` → `xynote`；dmg 卷名 → `xynote`；Bundle Identifier **建议保留 `local.dot.app`**（或改 `local.xynote.app`，需接受系统视为新 App）。
4. `packaging/linux/dot.desktop` 的 `Name=dot!` → `Name=xynote`。
5. `tools/winres/main.go` 的 `CompanyName/FileDescription/ProductName` → `xynote`。
6. 不动 L2/L3。
7. **验收**：`go build ./...` + `go test ./...` 全绿；`go run ./cmd/dot` 看窗口标题/菜单/设置页/字标都是「xynote」。

---

## 若用户坚持要 L2（内部也全改）

单独做一轮，顺序：数据目录改名 + 迁移脚本 → `.dott` 扩展（**不要**，除非接受不兼容）→ Go 模块名全局替换 → `cmd/dot` → Bundle ID / appid。**每一项都要单独回归**，且 `.dott`/appid 两项不建议做（破坏兼容）。
