# 方案 22 — Android 打包环境搭建（手机 + 平板 APK）

> 状态：✅ **已完成（2026-12-16）**：本机实测后发现 SDK 的 platform-tools、platforms(34/35)、build-tools(34/35) 与 JDK 26 都已装好（只是 keg-only 未软链），**实际只需补装 NDK 27.2.12479018** + 生成签名密钥。已用 `VERSION=0.19.2` 打出手机 `dot-android-mobile.apk`(15M) 与平板 `dot-android-tab.apk`(17M)，apksigner 验证两包同证书（SHA-256 `3a7b12b0…`）、包名 `app.dot.mobile`/`app.dot.tablet`、versionCode 1902。密钥已备份到 `~/.dot-android-backup/2026-12-16/`。详见文末「实际执行记录」。
> 需求原话：「先把这个编译计划写入计划。」（承接前文：其他平台能否在这里打包 → Android 环境装起来复不复杂）
> 目标：在这台 Mac 上补齐环境，能用项目现成脚本打出 dot! 的 Android 安装包（手机 `dot-android-mobile.apk` + 平板 `dot-android-tab.apk`）。

---

## 一、背景与结论

dot! 的桌面端（macOS/Windows/Linux）打包脚本都已就绪，Android 也有现成打包脚本（`android_mobile/build.sh`、`android_tab/build.sh`），但脚本只负责"把代码变成 APK"，**不负责安装它依赖的工具**。这些工具需要一次性装好，之后每次打包直接跑脚本即可。

好消息：**最难、最容易卡住新手的一步已经装好了**——Android SDK 的命令行工具（sdkmanager）在的。剩下三样补齐即可。整体属于"照步骤走、半小时到一小时"的工作量（主要耗时是下载）。

### 为什么 dot! 要手动装这些，而 TIJING（瞄题）当初感觉不用装？

不是 TIJING 不需要，是它的工具链把这些藏起来了：

| | TIJING（瞄题 / MiaoTi） | dot! |
| --- | --- | --- |
| 语言 | Kotlin（安卓原生） | Go |
| 打包工具 | Android Studio / Gradle | gogio（一个偏手工的小工具） |
| 环境从哪来 | Android Studio 一站式自动下载管理 JDK 和 SDK，签名用自带调试钥匙 | 每样自己手动准备 |

TIJING 的 README 其实也写着构建前提是 `Node 22+ / JDK 21 / Android SDK 35`，只是 Android Studio 替用户把这些悄悄备齐了。dot! 不是标准安卓项目，用的是 gogio，它不管装环境，所以都得自己来。

---

## 二、当前环境实测（2026-12-16 在本机查询所得）

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| Android SDK 命令行工具 | ✅ 已装 | `~/Library/Android/sdk/cmdline-tools/latest/bin/sdkmanager` 存在 |
| `platforms/`（安卓系统版本） | ❌ 缺 | 目录为空/不存在 |
| `build-tools/`（打包工具） | ❌ 缺 | 目录为空/不存在 |
| `ndk/`（编译 Go 代码用） | ❌ 缺 | 目录不存在 |
| Java / JDK | ❌ 未找到 | TIJING 时的 JDK 21 已不在标准目录（`/Library/Java/JavaVirtualMachines`），需重装 |
| 签名密钥 | ❌ 无 | `~/.dot-android/` 不存在 |

> 结论：SDK 的"入口"有了，但"零件"没齐；Java 和签名密钥要从零准备。

---

## 三、执行步骤

### 步骤 1：安装 JDK（17 或 21 均可）

- 下载一个 JDK（如 Temurin / Azul Zulu 的 macOS 版本），双击安装包一路下一步。
- 安装后记下路径，供脚本使用的 `JAVA_HOME` 指向它。
- 验证：`java -version` 能输出版本号。
- 说明：Android 打包工具本身是 Java 写的，没有 Java 跑不起来。

### 步骤 2：用现成的 sdkmanager 补齐 SDK 组件

SDK 管理器已装好，跑一条命令即可下载所需组件（不用手工配置）：

```bash
export ANDROID_HOME="$HOME/Library/Android/sdk"
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" \
  "platform-tools" "platforms;android-34" "build-tools;35.0.0" "ndk;27.2.12479018"
```

- 说明：
  - `platforms;android-34`：安卓系统接口（脚本 `-targetsdk 34` 需要）。
  - `build-tools;35.0.0`：打包工具。脚本注释明确要求 **35 或更新**，34 的 `d8` 会在 Java 21 编译的类上崩溃。
  - `ndk;27.2.12479018`：把 Go 代码编译成安卓能跑的机器码。
- 耗时取决于网速，下载量约几百 MB 到 1GB+。
- 脚本会自动探测：`ANDROID_HOME` 默认取 `~/Library/Android/sdk`；NDK 取 `$ANDROID_HOME/ndk` 下版本号最大的那个，所以上面的安装位置正好匹配。

### 步骤 3：生成签名密钥（⚠️ 必须备份）

Android 要求每个 APK 有签名；**后续更新必须用同一把钥匙签，否则系统不让装更新**（用户只能卸载重装，会丢笔记）。

```bash
mkdir -p ~/.dot-android
keytool -genkeypair -v -keystore ~/.dot-android/dot-release.jks \
  -alias dot -keyalg RSA -keysize 2048 -validity 10000
# 把密码单独存一份，脚本会读它；注意权限
printf '%s' '你的密码' > ~/.dot-android/keystore-password
chmod 600 ~/.dot-android/keystore-password ~/.dot-android/dot-release.jks
```

- 脚本查找规则：默认 `~/.dot-android/dot-release.jks`，密码取同目录的 `keystore-password`（或环境变量 `DOT_ANDROID_KEYSTORE_PASS`）。
- 没有密钥也能打，但脚本会用**一次性临时密钥**签名（日志会警告"can't be updated later"）——只能试玩，以后没法更新。
- **把 `.jks` 和密码文件各备份一份到安全的地方（如密码管理器）**。丢了就再也没法给已安装的用户推送更新。

### 步骤 4：打包

```bash
cd ~/Developer/dot
# 手机包（arm64，覆盖几乎所有手机）
./android_mobile/build.sh
# 平板包
./android_tab/build.sh
# 若还想兼顾 x86-64 模拟器：
# ARCH=arm64,amd64 ./android_mobile/build.sh
```

- 产物：
  - 手机：`android_mobile/build/dot-android-mobile.apk`
  - 平板：`android_tab/build/dot-android-tab.apk`
- 这两个是**不同的应用**（包名分别是 `app.dot.mobile` 和另一个），各自独立安装、独立更新。

### 步骤 5：验收

- [ ] 两条脚本都能跑完，生成对应 APK，日志显示用的是正式密钥（`signkey`），不是临时密钥。
- [ ] `adb install -r android_mobile/build/dot-android-mobile.apk` 能装上并打开（需手机开 USB 调试）。
- [ ] APK 版本号正确（脚本从 git tag 或 `VERSION` 取，格式 `版本.版本码`，如 `0.19.2…`）。
- [ ] 应用能连到服务器 `http://192.168.1.88:8080`（手机需与服务器同一局域网）。

---

## 四、注意事项 / 已知约束

1. **局域网要求**：所有平台都连同一个服务器 `192.168.1.88:8080`。装了 APK 的人必须能连到这个局域网，否则登录 / 创建房间会失败——和给 Intel Mac 那台的要求一样。
2. **"未知来源"安装**：Android 默认不允许装应用商店以外的 APK，对方安装时需在系统设置里允许一次"安装未知来源应用"（各手机叫法不同）。这是系统安全设置，不是缺工具。
3. **手机端界面是桌面版的拷贝**：`android_mobile/ui` 是 `internal/ui` 的副本（见其 README）。桌面端新增的功能（如方案 17 的面板尺寸可调）不会自动到手机上，需手动同步。这不影响打包，只影响功能一致性。
4. **签名密钥是长期资产**：务必备份；丢失 = 已安装用户无法更新。
5. **iOS 不在范围内**：项目没有 iOS 打包脚本；Gio 出 iOS 包需 Xcode + 开发者账号，本计划不涉及。

---

## 五、命令速查

```bash
# 统一环境
cd ~/Developer/dot
export PATH="$HOME/Developer/go/bin:$PATH"
export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX15.5.sdk

# SDK 组件
export ANDROID_HOME="$HOME/Library/Android/sdk"
"$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" \
  "platform-tools" "platforms;android-34" "build-tools;35.0.0" "ndk;27.2.12479018"

# 签名密钥（务必备份 ~/.dot-android/ 整个目录）
keytool -genkeypair -v -keystore ~/.dot-android/dot-release.jks \
  -alias dot -keyalg RSA -keysize 2048 -validity 10000

# 打包
./android_mobile/build.sh     # → android_mobile/build/dot-android-mobile.apk
./android_tab/build.sh        # → android_tab/build/dot-android-tab.apk

# 安装到设备
adb install -r android_mobile/build/dot-android-mobile.apk
```

---

## 五、实际执行记录（2026-12-16）

### 与计划的出入：大部分环境其实已就绪

执行前实测发现，之前用目录 glob 查询时误判为"缺失"的组件，实际都在：

| 项目 | 计划预估 | 实测 | 处理 |
| --- | --- | --- | --- |
| JDK | 需重装 17/21 | **已装 JDK 26.0.1**（Homebrew keg-only，未软链到 `/usr/bin`，故 `java -version` 报找不到） | 无需安装；设 `JAVA_HOME=/opt/homebrew/Cellar/openjdk/26.0.1/libexec/openjdk.jdk/Contents/Home` 即可 |
| `platform-tools` | 缺 | ✅ 已在 | 不动 |
| `platforms` 34/35 | 缺 | ✅ 都在 | 不动 |
| `build-tools` 34/35 | 缺 | ✅ 都在（35 满足脚本要求） | 不动 |
| `ndk` | 缺 | ❌ 确实缺 | **装了 `ndk;27.2.12479018`**（约 1 分 40 秒） |
| 签名密钥 | 无 | 无 | **生成了正式密钥 + 备份** |

> 结论：真正需要动手的只有 NDK + 签名密钥两件事，比计划预估的轻松。

### 签名密钥

- 位置：`~/.dot-android/dot-release.jks`（2048-bit RSA，有效期 10000 天，别名 `dot`，DN `CN=xynote,…`）
- 密码：`~/.dot-android/keystore-password`（openssl 随机生成 32 字节，权限 600）
- **备份**：`~/.dot-android-backup/2026-12-16/`（两份文件，sha256 校验一致）
- 以后重新打包会自动用这把钥匙（脚本默认路径命中），**不要删除或轮换**。

### 打包结果（VERSION=0.19.2，仓库无 git tag 故显式指定）

| 产物 | 大小 | 包名 | versionCode / versionName |
| --- | --- | --- | --- |
| `android_mobile/build/dot-android-mobile.apk` | 15M | `app.dot.mobile` | 1902 / `0.19.2.1902` |
| `android_tab/build/dot-android-tab.apk` | 17M | `app.dot.tablet` | 1902 / `0.19.2.1902` |

- 两个包均 `arm64`；编译目标 Android 15 (API 35)。
- `apksigner verify --print-certs` 确认两包**同一签名证书**，SHA-256 `3a7b12b04165cfccf3efd8b851bfefbde89c7a320cdc83ad28aa33621504b791` → 正式密钥生效（非 throwaway），后续可正常覆盖更新。
- 构建日志中的 `Installer.java 使用过时 API` 只是 javac 注释，不影响产物。

### 待用户实机验证（本环境无 Android 设备）

- [ ] `adb install -r` 装上手机包并能打开。
- [ ] 手机与服务器 `192.168.1.88:8080` 同局域网时，登录 / 创建房间正常。
- [ ] 首次安装需在系统设置允许"安装未知来源应用"。
