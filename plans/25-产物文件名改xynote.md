# 方案 25 — 第二层改名：产物文件名改 xynote

> 状态：✅ **已完成（2026-12-16）**：把各平台打包脚本的**产物文件名**由 `dot-*` / `dot.app` / `dot.exe` 改为 `xynote-*` / `xynote.app` / `xynote.exe`，桌面/手机 APK、Linux tar.gz 与安装脚本、Windows 资源元数据、本地文档路径同步更新。内部标识（Go 模块 `dot/...`、`cmd/dot`、数据目录 `…/dot`、`.dott`、bundle id `local.dot.app`、Android appid `app.dot.*`、RepoURL/NOTICE）**一律不动**。`go build ./...` 与测试全绿；macOS 打包实测产出 `xynote.app` + `xynote-macos-*.dmg`。详见文末「实际执行记录」。
>
> 前置：方案 24 已禁用自动更新。这正是做第二层改名的安全前提——原先「更新器按 `dot-*` 找包、改名会导致更新失败」的坑已随更新功能一起消失（详见方案 24）。
>
> 背景：用户 2026-12-16「第二层文件名也一起改成 xynote 写入方案 25」。承接方案 06 的三层划分：L1 显示名早已是 xynote，L2 技术标识默认不动，本方案做的是此前归在 L1 边界上、随产物一起发出的**文件名**那一层。
>
> 项目路径：`~/Developer/dot`

---

## 三层名字回顾（务必分清）

| 层 | 内容 | 本次 |
|---|---|---|
| ① 显示名 | 窗口标题、菜单、About 里显示的 `xynote` | 早在方案 06 完成 |
| ② **产物文件名**（本方案） | 安装包/可执行文件/磁盘上的文件名：`dot.app` `dot.exe` `dot-*.dmg` `dot-*.tar.gz` `dot-*.apk` | ✅ 本次全部改 `xynote.*` |
| ③ 内部标识 | Go 模块 `module dot` 与 import 路径、`cmd/dot` 目录、数据目录 `…/dot`、笔记本目录 `~/Documents/dot`、扩展名 `.dott`、bundle id `local.dot.app`、Android appid `app.dot.mobile/tablet`、`-X dot/internal/update.Version` 里的模块路径、`RepoURL`、NOTICE/LICENSE | ❌ 一律不动 |

为什么 ③ 不动：改数据目录/`.dott`/appid 会让老用户「找不到笔记」、无法覆盖安装、文件打不开；改 Go 模块名与 `-X` 路径会全库编译失败；改 RepoURL/NOTICE 会丢上游归属、违反 Apache 2.0。这些收益为零、代价极高。

---

## 改了哪些产物名

| 平台 | 旧名 | 新名 | 脚本 |
|---|---|---|---|
| macOS app 包 | `build/macos-*/dot.app` | `build/macos-*/xynote.app` | `scripts/package-macos.sh` |
| macOS 安装包 | `build/dot-macos-apple-silicon.dmg`、`dot-macos-intel.dmg` | `build/xynote-macos-apple-silicon.dmg`、`xynote-macos-intel.dmg` | 同上 |
| Windows x64 / ARM64 | `build/dot.exe`、`dot-arm64.exe` | `build/xynote.exe`、`xynote-arm64.exe` | `scripts/build-windows.sh` |
| Linux 压缩包 | `build/dot-linux-<arch>.tar.gz` | `build/xynote-linux-<arch>.tar.gz` | `scripts/build-linux.sh` |
| Linux 包内二进制 / 安装后命令 | `dot`、`~/.local/bin/dot` | `xynote`、`~/.local/bin/xynote` | `build-linux.sh`、`packaging/linux/install.sh` |
| Linux 桌面入口 | `packaging/linux/dot.desktop` | `packaging/linux/xynote.desktop`（`Exec=xynote`、`Icon=xynote`、`StartupWMClass=xynote`） | git mv + 编辑 |
| Android 手机 / 平板 | `dot-android-mobile.apk`、`dot-android-tab.apk` | `xynote-android-mobile.apk`、`xynote-android-tab.apk` | `android_mobile/build.sh`、`android_tab/build.sh` |
| Windows 文件属性 | `InternalName=dot`、`OriginalFilename=dot.exe` | `xynote`、`xynote.exe` | `tools/winres/main.go` |
| 本地文档路径 | 示例 `xattr … /Applications/dot.app` | `/Applications/xynote.app` | `README.md`、`docs/components/Download.tsx` |
| README 打包产物表 | `dot.app`/`dot.exe`/`dot-linux-*` | `xynote.*` | `README.md` |

### 刻意保留的 `dot` 字样

- **更新器安装代码** `internal/update/install_*.go`、`android_mobile/update/install_*.go` 里的 `dot.app`/`dot.exe`/`dot-linux-*` 文件名常量：方案 24 已让这些路径不可达，保留原样不影响运行；若将来恢复更新，需连同方案 24 的 `releasesURL` 一起重新对齐。
- **README / docs 的 GitHub 下载地址**：`REPO = https://github.com/anikchand461/dot`，其 release 资源实际叫 `dot-*`。xynote 尚未发布到 GitHub，把这些链接改成 `xynote-*` 会变成 404；按方案 06 的 L3 约定保留上游地址与链接。
- **源码/资源资产名**：`assets/dot.ico`、`android_mobile/java/app/dot/`、`-name "dot"`（Android 启动器标签）、java 包名 `app/dot` 等，均属 ③ 或打包内部路径，不动。
- **`scripts/build-linux-docker.sh`**：只是调用 `build-linux.sh`，无文件名硬编码，无需改。

---

## 验收

1. `go build ./...` 通过；`go test ./internal/...` 与更新/UI 包测试全绿。
2. `sh scripts/package-macos.sh` 实测产出：
   - `build/macos-apple-silicon/xynote.app`、`build/macos-intel/xynote.app`
   - `build/xynote-macos-apple-silicon.dmg`、`build/xynote-macos-intel.dmg`
   - app 包内 `Info.plist`：`CFBundleName/DisplayName=xynote`、`CFBundleIdentifier=local.dot.app`（保持）、`CFBundleExecutable=dot`（二进制名属 ③，保持）
3. Windows/Linux/Android 脚本改名的产物名与实际 `-o` 输出一致（本机未逐一实跑 Win/Linux/Android 打包，靠脚本核对）。
4. `git status` 确认 `packaging/linux/dot.desktop` 已重命名为 `xynote.desktop`。

---

## 实际执行记录（2026-12-16）

改动文件：

| 文件 | 改动 |
|---|---|
| `scripts/package-macos.sh` | app 目录 `dot.app`→`xynote.app`；DMG `dot-$name`→`xynote-$name`；注释同步 |
| `scripts/build-windows.sh` | `-o` 输出 `xynote.exe` / `xynote-arm64.exe`；注释同步 |
| `scripts/build-linux.sh` | 输出目录与 tar.gz `xynote-linux-*`；包内二进制 `xynote`；复制 `xynote.desktop` |
| `packaging/linux/dot.desktop` → `xynote.desktop` | `Exec/Icon/StartupWMClass` 由 `dot`→`xynote`（`Name` 早是 xynote） |
| `packaging/linux/install.sh` | 安装到 `~/.local/bin/xynote`、`xynote.desktop`、`xynote.png`，提示语同步 |
| `android_mobile/build.sh`、`android_tab/build.sh` | APK 输出名 `xynote-android-*.apk`，注释与 echo 同步 |
| `tools/winres/main.go` | `InternalName=xynote`、`OriginalFilename=xynote.exe` |
| `README.md`、`docs/components/Download.tsx` | 打包产物表与 `xattr` 示例路径改 xynote |

验证：`go build ./...` 通过；`go test ./internal/...` 全绿；`sh scripts/package-macos.sh` 实测产出 `xynote.app`（两个架构）与 `xynote-macos-*.dmg`（两个架构）。构建期仅有 `ld: ignoring duplicate libraries` 与「go.o 为 macOS 13 构建、链接目标 12.0」的无害告警，与改名无关（部署目标仍为 macOS 12+）。

注意：方案 22 里记录的旧产物名 `dot-android-mobile.apk`/`dot-android-tab.apk` 属于历史执行记录，保留不改；从现在起按本方案产出的包叫 `xynote-android-*.apk`。
