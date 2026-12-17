# 方案 35 — macOS 菜单栏显示名改小写「xynote」

> 状态：✅ **已完成（2026-12-17）**

## 背景

用户截图：macOS 顶部菜单栏应用名显示 **dot**（苹果图标旁边的 `dot`），要求改成自己的名字。第一版写成了 `XY note`；用户随后明确：**要小写、没有大写的 `xynote`**（与 App 内、窗口标题一致）。最终名字 = **`xynote`**。

## 原因

macOS 菜单栏里的应用名来自 app 包内 `Info.plist` 的 **`CFBundleName`**（Gio 没有单独的菜单栏名称设置）。

- 用户运行的 `/Applications/dot.app` 是 **12-14 的旧包**，其 `Info.plist` 里 `CFBundleName = dot!`、`CFBundleDisplayName = dot!`、版本 0.19.1
- 方案 25 之后打包脚本已经把这两个字段写成 `xynote`，但那是**之后重新打的包才有**——旧安装仍是 `dot!`
- 所以「菜单栏显示 dot」是旧 app 的 plist 残留，不是代码问题

## 改动

`scripts/package-macos.sh` 的 Info.plist（最终值）：

```xml
<key>CFBundleName</key><string>xynote</string>
<key>CFBundleDisplayName</key><string>xynote</string>
```

- `CFBundleExecutable` 仍是 `dot`（包内可执行文件名，不动）
- `CFBundleIdentifier` 仍是 `local.dot.app`（不动，维持数据/更新兼容）
- 别处：窗口标题 `app.Title(...)` 用的是 `name + " — xynote"`（同为小写），一致。

## 重新打包

```bash
export PATH="$HOME/Developer/go/bin:$PATH"
export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.5.sdk
VERSION=0.19.2 sh scripts/package-macos.sh
```

产物：`build/xynote-macos-apple-silicon.dmg`、`build/xynote-macos-intel.dmg`。

## 怎么生效

旧 app 要**换成新打的包**才会改菜单栏名：

1. 退出正在运行的 xynote
2. 打开新 DMG，把 `xynote` 拖到「应用程序」（覆盖旧的 `dot.app` 时选替换）
3. 重新打开，菜单栏应显示 **xynote**（全小写）

上一轮已在本机装过一版（`~/Applications/xynote.app`，当时 plist 是 `XY note`），本次重打后需要替换成新包。

## 验证

- 解包 DMG 内 app 的 `Info.plist`：`CFBundleName` = `xynote`、`CFBundleDisplayName` = `xynote`
