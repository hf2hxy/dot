# 方案 60（远期）— 移植到 iPad / iOS 可行性评估

> 状态：📌 **远期规划 · 仅评估，未立项（2026-12-19 记录）**  
> 起因：用户问「接下来你帮我评估一下移植到 iPad 上的可行性」。这是对现状的**代码勘察 + 编译实测**，不含任何代码改动。  
> 结论一句话：**技术上可行，但属于"另一个量级"的子工程，不是给现有 app 加个构建目标就能上；工作量集中在平台适配层（构建标签 + UIKit 桥接 + 签名发布），建议先做两个最小 PoC 验证再决定是否立项。**  
> 关联：[00-平台限制与冲突审查](00-平台限制与冲突审查.md)（其中第 11–27 行已明确「Android ✅ / iPad ❌」，本文是其细化）、方案 22（Android 打包，可作为对照的"已完成移动移植"）。

---

## 一、现状：Gio 支持 iOS，dot! 自己不支持

| 层面            | 支持情况   | 证据                                                                                                                                                      |
| ------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Gio 引擎**    | ✅ 完整支持 | 仓库内 `third_party/gioui.org/app/` 有 `os_ios.go`、`os_ios.m`、`metal_ios.go`、`gl_ios.go`、`framework_ios.h`；上游 Gio 官方把 iOS/tvOS 列为支持平台                       |
| **打包工具**      | ✅ 自带   | `android_tab/gogio/iosbuild.go` 有 `buildIOS()`（第 34 行），可产 `.ipa` / `.app` / framework；走 `GOOS=ios`、`GOARCH=arm64`、Xcode `actool` 做图标，`minIOSVersion=10` |
| **dot! 业务代码** | ❌ 未适配  | 无 `ios/` 目录、无 iOS 打包脚本；README 徽章只有 macOS/Windows/Linux/Android；`internal/` 里几十处按平台用 `//go:build` 分流，没有一处为 `ios` 分支                                      |

一句话：底层 GUI 工具链现成，**要移植的是 dot! 自己的平台适配层**。

## 二、有利条件（降低工作量）

1. **核心是纯 Go，不依赖 C 库**：PDFium 走 WebAssembly + wazero（`internal/pdf/pdf.go:1-4`），不是动态库；WebRTC 用 pion；canvas / document / 字体 / 绘图全在 `internal/`。这些 iOS 上基本原样可用，不需要找 iOS 版 PDFium。
2. **Android 移植已经趟通"触屏版 dot!"这条路**：`android_tab/README.md:54-68` 已实现压感笔、手指/笔分工、双指缩放、两指撤销/三指重做、防掌托误触、长按菜单、私有存储、单窗口旋转、125% UI 放大。iPad 可大量复用这套设计，尤其 `touchUI` 抽象（`internal/ui/touch_tablet.go`）。
3. **有桌面预览手段**：`-tags tabletpreview` 可在 Mac 上调平板 UI（`android_tab/README.md:70-80`），不必一开始就用真机。

## 三、主要障碍（按确定性 / 风险排序）

### 障碍 1：`GOOS=ios` 下 `darwin` 标签成立，AppKit 代码会命中（确定性最高）

**实测**（用 `go/build.MatchFile` 按 `GOOS=ios, GOARCH=arm64, CGOEnabled=true` 判定）：

| 文件                                                                        | 构建标签                         | iOS 下是否命中 | 后果                                                                               |
| ------------------------------------------------------------------------- | ---------------------------- | --------- | -------------------------------------------------------------------------------- |
| `internal/ui/pickfiles_darwin.go`                                         | `darwin && cgo`              | ✅ 命中      | 引入 `#cgo LDFLAGS: -framework AppKit` 和 `NSOpenPanel`；iOS 没有 AppKit → **编译/链接失败** |
| `internal/menubar/menubar_darwin.go`、`callback_darwin.go`                 | `darwin && cgo`              | ✅ 命中      | 同上，AppKit `NSMenu` → 失败                                                          |
| `internal/input/native_darwin.go`、`gesture_darwin.go`                     | `darwin && cgo`              | ✅ 命中      | AppKit 压感笔监听 → 失败                                                                |
| `internal/clipboard/clipboard_darwin.go`、`internal/trash/trash_darwin.go` | `darwin && cgo`              | ✅ 命中      | AppKit `NSPasteboard` / `NSWorkspace` → 失败                                       |
| `internal/update/install_darwin.go`                                       | 无标签（按平台语义走 Darwin 更新器）       | ✅ 命中      | macOS 的 app 自替换逻辑，iOS 不适用                                                        |
| `internal/ui/touch_tablet.go`                                             | `android \|\| tabletpreview` | ❌ 不命中     | 见障碍 2                                                                            |
| `internal/ui/touch_other.go`                                              | `!android && !tabletpreview` | ✅ 命中      | `touchUI=false` → iPad 走**桌面 UI**（有菜单栏、快捷键提示、hover），没有平板的大按钮和长按菜单                |



> 注：另一个编译实测 `CGO_ENABLED=0 GOOS=ios go build ./internal/...` 只报 Gio 自身 `internal/gl/util.go: undefined: Functions`，是因为关掉 cgo 后上面的 AppKit 文件被跳过；真实 iOS 构建是 `CGO_ENABLED=1`（gogio 走 cross-clang），必须以 cgo 开启为准。

**要做的**：给上面所有 `darwin && cgo` 文件加 `!ios`（例如改成 `darwin && !ios && cgo`），并为 iOS 提供对应实现——文件选择用 `UIDocumentPickerViewController`（UIKit 桥接，类似 `pickfiles_darwin.m` 的写法）、剪贴板用 UIKit `UIPasteboard`、垃圾桶在 iOS 没有对应概念可直接砍掉、自更新在 iOS 上要改成走 App Store（见障碍 3）。同时把 `touchUI` 的判定扩展到 ios（新增 `internal/ui/touch_ios.go` 或改 `touch_tablet.go` 标签），让 iPad 用平板 UI。

### 障碍 2：Apple Pencil 压感 / 倾斜在 Gio 的 iOS 后端没有现成支持

|   |   |   |   |   |
| - | - | - | - | - |

- 对 `third_party/gioui.org/app/*ios*` 搜索 `pressure|tilt|force|altitude|azimuth` → **无匹配**。
- 对比 Android：有专门的 `stylus_android.go` 上报笔的压感与倾斜，`internal/input/native_android.go` 读取进墨迹（`android_tab/README.md:58`）。
- 手写应用的核心卖点就是压感笔。iPad 上要么给 Gio 的 `os_ios.m` 打一个类似 Android 的补丁（从 `UIEvent` / `UITouch` 的 `force`、`altitudeAngle`、`azimuthAngle` 取值送到 Go），要么接受"iPad 上笔只当普通指针、无压感"——后者对产品定位是明显降级。**这是最需要 PoC 验证的技术点。**

### 障碍 3：签名与发布门槛远高于 Android

- `gogio -target ios -appid ...` 要求 bundle id 与 Xcode 中已 provision 的 id 匹配才能产签名 `.ipa`（Gio 官方安装文档明确）；需要 Apple Developer 账号（个人 99 美元/年）、Xcode、provisioning profile、开发/分发证书。
- 这台 Mac 只有 CommandLineTools（配了 `SDKROOT=MacOSX15.5.sdk`），**没有完整 Xcode**；计划 22 里"Android 环境已就绪"不适用于 iOS。
- App Store 审核会卡应用内自行下载/替换二进制：现有自更新机制（`internal/update/install_darwin.go` / `install_android.go` 的 APK 下载安装）在 iOS 必须禁用，改走 App Store 更新。
- 相比 Android 的 sideload（`adb install`），iOS 真机调试也需签名；模拟器可用 `-o xxx.app` + `simctl install` 绕过签名先跑起来。

### 障碍 4：沙盒存储与文件路径

- 项目大量用 `os.UserConfigDir()`（settings / profile / marks / stats）、`os.UserCacheDir()`（PDFium WASM 编译缓存、.dott 内嵌资源）、`os.UserHomeDir()`（`internal/update/install_clean.go`、`settings.go`）。iOS 沙盒里这些 API 返回值存在，但：
  - 没有"用户笔记文件夹"的概念——Android 版已改成 app 私有存储（`android_tab/README.md:63`），iOS 需照做；
  - `Library/Caches` 会被系统清理，PDFium 编译缓存要有可重建的兜底；
  - "在文件夹中显示"、命令行参数打开指定文件（`cmd/dot/main.go:57-67` 的 `paths` 逻辑）在 iOS 上无意义，要裁剪；
  - 文档选择/分享需走 iOS 的 Files app（同障碍 1 的 UIDocumentPicker）。

### 障碍 5：局域网房间依赖与 iOS 后台限制

- 所有平台连 `http://192.168.1.88:8080`（[22 号](22-Android打包环境搭建.md)「注意事项」第 1 条），iOS 设备需同局域网；pion WebRTC 在 iOS 上可用，但 iOS 对后台网络、mDNS、VoIP 类长连接有更严的限制，切后台后的房间存活要实测。
- App Store 提交时应用需要说明局域网权限用途。

### 障碍 6：GPU 渲染栈的既有风险会带过来

- 58 号遗留的 `drawLayers` opacity 图层越界崩溃根因尚未定位，`filterLayers` 只是兜底；iOS 用 Metal 后端（`app/metal_ios.go`），同样的 frameFX 交叉淡入 + 菜单 popfx 并发场景需要在 iOS 上重测。
- 项目对 Gio 有私有补丁（图片光标 `dot_cursor_macos.go` 明确 `darwin && !ios`，即 iOS 本来就不支持；还有 58 号加的 `filterLayers`）。iOS 构建用的是同一份 fork，补丁会跟着编译，但要确认没有 macOS-only 的补丁在 iOS 下触发。

## 四、建议的落地路径（先验证再立项）

**PoC 1（环境关）：** Gio hello-world 用 `gogio -target ios -appid <你的 bundle id>` 产 `.app`，`xcrun simctl install booted` 装进模拟器跑起来。目的：验证 Xcode 环境 + gogio 的 iOS 构建链在这台 Mac 上通不通。这一步成本最低、能最快证伪环境问题。

**PoC 2（技术关，最关键）：** 给 Gio 的 `os_ios.m` 打一个最小补丁，从 `UITouch` 取 `force` / `altitudeAngle` / `azimuthAngle` 经 `os_ios.go` 传到 Go，写一个只画压感线宽的测试页。目的：确认 Apple Pencil 压感能否达到 Android 平板的水准。**这一关不过，产品价值要重新评估。**

**PoC 3（编译关）：** 把障碍 1 的 `darwin && cgo` 文件加 `!ios`，补 iOS 对应实现，跑 `GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go build ./internal/... ./cmd/...` 看是否还有别的 AppKit 残留（`grep -rl 'AppKit' internal/` 逐个核对）。

**立项评估：** PoC 1/2 都过了再讨论：UI 层是复用 `internal/ui` + 扩展 `touchUI` 到 ios（像 Android 平板那样共用，推荐），还是像手机端那样做独立 UI 副本（`android_mobile/README.md:9-18`，维护成本翻倍，不推荐）。发布流程单独立项：开发者账号、签名、provisioning、App Store 审核材料。

## 五、工作量与风险量级

- **纯技术验证（PoC 1 + PoC 2 + PoC 3）**：约 1–2 周，主要不确定在 Xcode/gogio 工具链和 Pencil 压感。
- **达到 Android 平板版同等体验**：约 4–8 周，大头是障碍 1 的平台适配层（逐个补 UIKit 实现）+ 障碍 4 的存储改造 + 真机调试。
- **App Store 上架**：另加 1–2 周（含审核等待）；若只做内部分发（TestFlight）可略短。
- **风险点**：Gio 的 iOS 后端维护活跃度低于 Android/桌面（上游社区规模小），私有补丁叠加后升级成本高；58 号 GPU 崩溃根因未定位，跨平台会放大排查难度。

## 六、一句话建议

底层可移植性没问题（纯 Go 核心 + Gio 的 iOS 后端现成），**工作量和风险集中在 dot! 自己的平台适配层**。不要直接立大项目，先用 PoC 1（工具链）和 PoC 2（Pencil 压感）做门禁，两点都过再按 4–8 周的子项目推进；并把自更新、原生菜单栏、"在文件夹中显示"这些桌面/Android 专属特性在 iOS 上明确放弃。
