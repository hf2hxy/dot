# 方案 28 — 吸附默认关闭，按住 Option/Alt 临时开启

> 状态：✅ **已完成（2026-12-16）**：两套吸附（移动对齐 `snapMove` + 连线吸附 `snapTarget`）改为默认关闭，仅在按住修饰键（Mac 为 ⌥ Option、Win/Linux 为 Alt）时生效。核心是两个函数开头按 `c.snapHeld` 早退，所有调用点自动覆盖；`snapHeld` 在 press/drag/release 三个手势入口从 `e.Modifiers` 更新。保留已绑定箭头的"跟随图形"功能。快捷键面板加平台自适应说明一行。`go build ./...`、`go test ./...` 全绿。
>
> 需求原话：「我要默认关掉吸附，包括对齐吸附和连线吸附，但是可以做成开关，当我想吸附的时候通过快捷键来触发。」→「可以按着 ALT 然后临时吸附。可以加一行快捷说明。但是 Mac 系统应该是 option 吧？」
>
> 项目路径：`~/Developer/dot`

---

## 一、问题与背景

用户遇到两个"排斥/不一样"的现象，根因是两套独立的自动吸附：

1. **对齐吸附**（`design.go:498 snapMove`）：移动选中项时，把它的边/中心跟页面上其他项的边/中心对齐（容差 6pt，粉色参考线）。圆画出来后自带四个对齐位，在圆里移动线段会"跳着粘"。
2. **连线吸附**（`connect.go:135 snapTarget` + `aim`）：画直线/箭头或拖端点时，端点落在**封闭图形**（圆、函数图像底下那张带边框的纸）内部或边上（10px 内），就被 `aim()` 挪到轮廓外 4pt（`bindGap`）并指向图形中心——看起来像被"弹开/排斥"。用形状工具的直线/箭头才会触发。

两者原本都写死开启，没有开关。本方案改为**默认关闭，按住修饰键临时开启**——比 toggle 更贴合"拖拽那一瞬间"的使用场景，且不会忘关。

> 保留说明：已绑定箭头在**移动图形时跟随**（`findFollowers`，`connect.go`）不是"新建吸附"，是有用功能，**不关**。

## 二、实现（核心：一个字段 + 两处早退）

### 1. 修饰键状态字段

`internal/canvas/canvas.go` `Canvas` 结构体新增：

```go
// snapHeld: whether the snap modifier (Option on Mac, Alt elsewhere)
// is held for the current pointer event. Snapping is off by default
// and only active while this is true (plan 28).
snapHeld bool
```

### 2. 三个手势入口更新状态

`internal/canvas/tools.go` 的 `press()`、`drag()`、`release()` 开头各加一行：

```go
c.snapHeld = e.Modifiers.Contain(key.ModAlt) // plan 28: snapping only while held
```

`key.ModAlt` 在 Mac 上就是 Option（⌥），Win/Linux 上是 Alt；Gio 已做平台映射，代码无需区分。

### 3. 两个吸附核心函数早退

- `connect.go` `snapTarget()` 开头：
  ```go
  if !c.snapHeld { // plan 28: snapping is off unless the modifier is held
      return nil
  }
  ```
  返回 nil 后，`aim(..., nil, nil)` 会清掉 Bind，画出的线不吸附；拖端点时解绑。
- `design.go` `snapMove()` 开头：
  ```go
  if !c.snapHeld { // plan 28: snapping is off unless the modifier is held
      return mv, nil
  }
  ```
  返回原样位移、无参考线。

**为什么只改这两个函数就够**：所有吸附调用点都经过它们——
`snapTarget`：`press`(起笔)、`drag`(画形状)、`dragBend`(拖端点)、`dragConnect`/`finishConnect`(连线)；
`snapMove`：`drag` 的 `gMove` 分支。一处判断，全路径覆盖。

## 三、快捷说明（平台自适应）

`internal/ui/shortcuts.go` `sheetRows()` 的 "Mouse, pen & trackpad" 一节加一行：

```go
snapKey := "⌥ Option"
if runtime.GOOS != "darwin" { mod, snapKey = "Ctrl", "Alt" }
...
sheetRow{info: [2]string{"Hold " + snapKey, "Snap: align while moving, stick line ends to shapes"}},
```

Mac 显示 "Hold ⌥ Option …"，其他平台显示 "Hold Alt …"，复用已有的 `runtime.GOOS` 判断，用户不会看到找不到键的名字。

## 四、测试调整（锁住新行为）

- `internal/canvas/connect_test.go`：新增 `dragMod(frame, a, b, mods)` helper（原 `drag` 保留、内部调 `dragMod(...,0)`）。
  - `TestArrowToolSticksToBoxes` 改用 `dragMod(..., key.ModAlt)`——验证"按住 Option 时吸附仍工作"。
  - 新增 `TestArrowToolDoesNotStickWithoutModifier`——同样的拖拽不按 Option，断言 `Bind == 0`，锁住"默认不吸附、画切线不被弹开"。
- `internal/canvas/design_test.go`：
  - `TestMoveSnapsToOtherBox` 改用 `dragMod(..., key.ModAlt)`——验证"按住 Option 时对齐仍工作"。
  - 新增 `TestMoveDoesNotSnapWithoutModifier`——同样位移不按 Option，断言停在 201.5（未吸附的精确位置）。
- 已有的 `TestSproutedArrowFollowsMovedBox`（侧边手柄生成连线 + 移动图形箭头跟随）不受影响——Sprout 直接 `aim` 绑定、`findFollowers` 跟随，都不走 `snapTarget`，本方案保留。

## 五、平台与边界

- 核心逻辑在 `internal/canvas`，桌面 + Android 手机/平板共用，**全平台自动默认关吸附**。
- 手机/平板无物理键盘 → 无法按 Option/Alt → 吸附在移动设备上等于始终关闭。用户如需在触屏上吸附，需另做 UI 开关（本次不在范围）。
- 快捷说明只在桌面 `internal/ui`（手机快捷键面板本就不存在，无需同步）。
- **未改**：一笔成形（`SnapShapes`，画后停留变规整图形）、高亮吸附（`HighlightSnap`）——它们是另一类"吸附"，用户本次只要求移动对齐 + 连线吸附。
- Shift 键的既有用途（形状约束、旋转 15°、单向拉伸）全部保留，Option/Alt 与它不冲突。

## 六、验收

- `go build ./...` 通过；`go test ./...` 全绿。
- 手工（不按 Option）：在圆里拖线段 → 跳动对齐消失、指哪停哪；在 Shift+G 函数图像上画切线 → 端点不再被弹到纸框边缘。
- 手工（按住 Option）：移动时粉色对齐线出现、箭头端点能粘到封闭图形上——原吸附能力仍完整。
- 快捷键面板 "Mouse, pen & trackpad" 一节显示 "Hold ⌥ Option …"（Mac）/ "Hold Alt …"（其他）。
