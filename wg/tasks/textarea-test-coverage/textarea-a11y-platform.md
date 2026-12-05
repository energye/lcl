# TextArea 无障碍、平台与真实 IME 审计（T8）

> 日期：2026-12-05 · 范围：`wg/widgets/textarea.go`、`wg/input`、`wg/textinput`、
> `wg/host`、`wg/container.go`、`wg/scene`、`wg/ui`
>
> 方法：源码审计（命令与命中见 §2）+ 既有真机证据引用 + 本轮可自动化取证；
> 真实 IME / 跨平台 / 屏幕阅读器按 `MANUAL-*`、`BLOCKED` 记录，不伪造通过。
>
> 结论速览：**自绘 TextArea 在 OS 无障碍层完全不可见（GAP-A11Y 确认）**；
> **Windows 真实 IME（微软拼音 TSF / Win7 IMM）链路已有真机证据**（本轮未重跑，
> 配方保留）；**触控/笔未接宿主（GAP-TOUCH-PEN 确认）**；高对比/系统文本缩放/
> 减少动态未接系统偏好；macOS/Linux 无输入与无障碍后端（BLOCKED）。

---

## 1. 审计结论摘要

| 能力 | 结论 | 依据 |
|---|---|---|
| Windows UIA / MSAA（Narrator、NVDA） | **缺失（GAP-A11Y）** | 全仓无 `UIA/IAccessible/WM_GETOBJECT` 实现；场景树无 role/name 语义（§2.1、§3） |
| macOS VoiceOver / NSAccessibility | **缺失 + BLOCKED**（无后端） | 无 `NSAccessibility` 代码；输入后端仅 Windows（§2.4） |
| Linux ATK / AT-SPI | **缺失 + BLOCKED**（无后端） | 无 `ATK/AT-SPI` 代码 |
| 键盘-only 可达 | **部分支持** | Tab/Shift+Tab 焦点遍历、全键盘编辑/导航/选区/剪贴板（T1–T3）、焦点边框+光晕可见（T6）；无播报 |
| 高对比 / 强制颜色 | **缺失** | 无 `SPI_GETHIGHCONTRAST`/forced-colors 映射；主题只有 light/dark token |
| 系统文本缩放（TextScale） | **缺失** | `MediaQuery.TextScale` 恒 `1`（container.go:379-381） |
| 减少动态（ReduceMotion） | **基础设施有、系统未接线** | `ctx.Motion` 归零机制可用；宿主不读 `SPI_GETCLIENTAREAANIMATION`，仅测试/示例可设 |
| 触控 / 笔 | **缺失（GAP-TOUCH-PEN）** | `DeviceTouch/DevicePen` 已定义（event.go:109-118），宿主无 `WM_POINTER/WM_TOUCH` 转换；无长按选择/手柄/放大镜 |
| 真实 IME：微软拼音 TSF（Win10） | **链路已验证**（历史真机证据） | 组合窗/候选窗跟光标、上屏去重、组合期按键归属、编辑通知防卡死（§5.1） |
| 真实 IME：Win7 IMM | **MANUAL-BLOCKED**（无 Win7 环境） | 历史修复记录 `ime-win7-win10-fixes`；配方同 §5.2 |
| 候选窗随滚动 / 横向滚动 | **锚点已锁（fake/几何）**；真机仍 MANUAL | T4 `TextAreaIMECandidateAnchor`、T6 横向贴边 clamp；宿主逐帧同步锚点（container.go:879-897） |
| 候选窗 DPI / 多 monitor 贴边 | **MANUAL-BLOCKED** | 需多显示器/跨屏真机拖动 |
| 失焦提交 / 取消 | **fake 契约=取消**（T4/T7）；真实 TIP 行为 MANUAL | `Session.Blur` 取消组合；T8 真机复核建议见 §5 |
| 单窗口句柄模型 | **设计前提**：整窗单 HWND，自绘内容无子句柄 | docs/wg-engine/01-CHARTER.md:81、:149 |

---

## 2. 源码审计（命令与命中）

### 2.1 无障碍实现

```text
grep -rniE "uia|iaaccessib|accessib|msaa|at-spi|\batk\b|nsaccess|voiceover" --include=*.go wg
```

命中仅第三方排版表噪音（`third_party/go-text/.../ot_language_table.go` 的语言码）与
`diag` 的 `uiAnimWallClock` 测试名；**没有任何无障碍桥实现**。

```text
grep -rn "WM_GETOBJECT\|GetObject" --include=*.go wg      → 0 处
grep -rniE "role|accname|automation|Accessible" wg/scene wg/ui → 0 处
```

- `scene.HitSpec.Label` 明确是**自动化测试选择器**，不是语义角色（scene/node.go:297）。
- 设计文档把无障碍列为条件项：`docs/wg-engine/01-CHARTER.md:56`
  （"先建 SemanticsNode 树与 role/action 模型，M5 再接 UI Automation"）、
  `01-CHARTER.md:149`（M5 条件触发表）。
- 单 HWND 前提下 OS 只看到一个自绘窗口（`01-CHARTER.md:81`），**屏幕阅读器读不到
  TextArea 的任何内容**。

### 2.2 宿主输入/报告接线（未来桥的现成数据源）

| 数据源 | 位置 | 说明 |
|---|---|---|
| 编辑/选区变更 | `TextEditor.SetEditListener`（input/textinput.go）+ `textinput.EditListenerProvider` | TSF `OnTextChange/OnSelectionChange` 已消费；a11y 可复用同一通道 |
| 选区/组合只读快照 | `textinput.SelectionProvider`（大文档不物化） | caret/selection 播报的数据源 |
| 插入符节点 | `BuildContext.ReportCaret` → `container.setCaretNode`（container.go:430-435），530ms 闪烁（container.go:982） | 桥可据此发布 caret 位置与可见性 |
| IME 锚点 | `BuildContext.ReportIMECaret` → `container.setIMECaretAnchor`（container.go:886-897） | 已实现"消息线程帧外同步推"（候选窗不跳） |
| 焦点 | `input.FocusManager`（Tab 遍历、Programmatic Focus/Blur） | T1/T7 已锁 |
| 文本/行窗口 | `TextWindowProvider` / `ACPTextProvider`（ACP 行级索引） | 大文档无障碍取值的成熟形态已有 |

### 2.3 系统偏好（高对比/文本缩放/减少动态）

```text
grep -rniE "HIGHCONTRAST|SPI_GETHIGHCONTRAST|ForcedColors" wg → 0 处
grep -rn "ReduceMotion" wg/container.go                       → 0 处（仅 ui.MediaQuery 字段与测试/示例设置）
MediaQuery{DPI, Scale, TextScale: 1}                          → container.go:379-381（TextScale 恒 1）
```

### 2.4 平台后端范围

- 输入法后端只有 **Windows**：`wg/textinput/imm`（`imm_windows.go:84`，其它平台
  `imm_other.go:15` stub）与 `wg/textinput/tsf`（`method_windows.go:56`，
  `tsf_other.go:15` stub）。
- macOS（NSTextInputClient）与 Linux（IBus/Fcitx/XIM）**无实现**；VoiceOver/ATK
  自然也无从接入（BLOCKED）。

### 2.5 触控/笔

```text
grep -rniE "WM_TOUCH|WM_POINTER" wg/host wg/container.go → 0 处
```

`input.DeviceKind` 已有 `DeviceMouse/DeviceTouch/DevicePen`（event.go:109-118），
但 Windows 宿主不产生触摸/笔事件；`TextArea.onPointer` 也未区分设备（无长按选词、
无选择手柄/放大镜）。

---

## 3. TextArea 平台暴露矩阵

| 属性/事件 | 内部状态（已有） | 平台暴露 | 结论 |
|---|---|---|---|
| role = textbox/multiline | HitSpec.Label=`textarea`（测试标签） | 无 | 缺失 |
| 名称/描述 | `Placeholder` | 无 | 缺失 |
| 值（value） | `Editor().Value()`（视口按行取，ACP 窗口） | TSF TextStore `GetText`（**仅输入法通道**） | a11y 缺失 |
| 只读 / 禁用 | `ReadOnly` / `Disabled`（T7 运行时切换） | 无 | 缺失 |
| 插入符位置/可见 | `ReportCaret` / `ReportIMECaret`（含滚动/hOff/水平 clamp，T4/T6） | IME 锚点（候选窗） | a11y 缺失 |
| 选区 | `Editor().Selection()` / `SelectionProvider` | TSF `GetSelection` | a11y 缺失 |
| 文本变化事件 | `EditChange` → `OnTextChange/OnSelectionChange`（04 §B11 第 18 条） | TSF | a11y 缺失 |
| 输入/删除/粘贴/IME 播报 | — | 无 | 缺失 |
| 键盘操作 | 全部键盘可达（T1：编辑/导航；T2：选区；T3：剪贴板/撤销；T1 Ctrl+Tab=焦点遍历） | 无播报 | 部分 |
| 焦点 | FocusManager + 可见焦点环（T6） | OS 焦点在宿主窗 | 部分 |

---

## 4. 最小接入点建议（后续立项，不在本任务实现）

1. **语义树（引擎级，先于平台桥）**
   - 给 `scene.Node`（或旁挂表）增 `Role`（如 `textbox`/`multiline`）、`Name`、
     `Value`、`ReadOnly`、`Disabled`、`Focused`、`Selection`、`CaretRect`；
   - TextArea 在 Build/编辑回调里发布语义：role=textbox(multiline)、name=Placeholder、
     value 走 `TextWindowProvider`/ACP 窗口（大文档不物化）；
   - 变更源：`SetEditListener`、`SelectionProvider`、`ReportCaret`、`ReportIMECaret`、
     `FocusManager`（全部已有，无需新契约）。
2. **Windows 桥**
   - 宿主 HWND 处理 `WM_GETOBJECT`（Lresult=`UiaRootObjectId`）→
     `UiaReturnRawElementProvider`；
   - 实现 `ITextProvider/ITextProvider2`（RangeFromPoint/GetSelection/GetVisibleRanges），
     事件 `UiaRaiseTextEditTextChangedEvent` / `UIA_SelectionChangedEventId`；
   - 与 TSF TextStore 共用 ACP 行级索引与"平台编辑抑制回环"（已有）。
3. **系统偏好注入**
   - 宿主读 `SPI_GETHIGHCONTRAST`（forced colors）、系统文本缩放、
     `SPI_GETCLIENTAREAANIMATION`，注入 `ui.MediaQuery` 与主题 token；
   - 主题增 forced-colors 映射（现有 `Text/Background/Border*` token 可作种子）。
4. **触控/笔**
   - 宿主把 `WM_POINTER` 转 `PointerEvent{Device: DeviceTouch/DevicePen}`；
     TextArea 接长按选词/拖动（可复用 T2 的拖选+自动滚动）/选择手柄。
5. **macOS/Linux**：仅在平台后端立项时接 NSAccessibility / ATK；当前 BLOCKED。

---

## 5. 真实 IME 手工清单（MANUAL）

环境基线：Windows 10（10.0.19045）· 微软拼音（HKL 0x08040804，`ImmIsIME=1`）·
wg 真窗（`go run ./wg/examples/textarea`）· 进程内 SendInput（真实硬件键经
`TranslateMessage` 走 IME 转换，非 WM_CHAR 注入）· `TSF_FORCE_NATIVE` 定死后端 ·
外部驱动前校验目标前台。

### 5.1 已有机真机证据（本轮不重跑）

| 项 | 实测（历史） | 判定 | 证据 |
|---|---|---|---|
| 组合窗跟光标 | `MSCTFIME Composition` 屏幕 `(986,841)-(992,859)`，客户区原点 `(900,441)` ⇒ `(86,400)` 与 TextArea 锚点 `(86,400.5)` 重合 | ✅ | docs/wg-engine/05-API-ROADMAP.md §21.18.1 |
| 候选窗位置/接受 | `SoWB_Comp` 位于光标行下方；`ImmSetCandidateWindow` 返回 1，回读 `pos=(86,420)` | ✅ | 同上 |
| 上屏重复 | 透传后系统补发 WM_CHAR → 文本重复；已由 `CommitCharSuppressor` 吞掉 | ✅ 已修+回归 | `TestIMECommitCharsNotInsertedTwice`；§21.18.1 |
| 组合期按键归属 | 组合中普通键不派发（宿主路由层），Ctrl 快捷键归编辑器 | ✅ | `TestIMECompositionOwnsPlainKeys`；04-UI-INTERACTION.md:598 |
| 编辑通知（防 TSF 卡死） | 应用侧编辑推 `OnTextChange/OnSelectionChange`，Enter 换行后首组不再静默 | ✅ | `TestEditListenerNotifications`；coverage-audit.md:365 |
| CUAS 边界 | 微软拼音在 CUAS 路径不暴露真实组合串（返回单空格），canvas_ime 同行为；候选窗内显示拼音、上屏正确 | 已知边界 | §21.18.1 |

### 5.2 待执行的回放配方（MANUAL）

1. `go run ./wg/examples/textarea`（或 gates 审计窗），点击 TextArea 聚焦；
2. 进程内 SendInput 依次发 `n i h a o`（真实扫描码），观察：组合串逐键更新、
   候选窗贴光标行下方、无重复上屏；
3. 滚轮/横向滚动后继续键入：候选窗随锚点移动（宿主同步推锚点，container.go:886）；
4. 鼠标点击文本另一行（组合中）：记录平台是否先提交/取消（OPEN-CLICK-COMPOSING
   的平台侧行为，见 progress T4）；
5. 切窗失焦：记录 TIP 提交或取消（当前应用侧契约=取消，T4/T7）；
6. 证据：`.shots/` 下逐键日志（`store_set`/`comp_start`/候选窗矩形）与墙钟时间。

**本轮状态：MANUAL-NOT-RERUN**（未在 T8 重跑真机；上述历史证据仍有效，回放配方保留）。

### 5.3 Win7 IMM / 五笔（MANUAL-BLOCKED）

- 无 Win7 环境；历史修复见 `ime-win7-win10-fixes` 任务记录。
- 五笔类 TIP 未测；预期同 IMM/TSF 契约，但**不得视为已验证**。

---

## 6. 高对比/缩放/动效/触控清单（MANUAL / BLOCKED）

| 项 | 预期（当前实现） | 实际/状态 |
|---|---|---|
| Windows 高对比模式（左Alt+左Shift+PrtScn） | 无 forced-colors 映射，界面颜色不跟随系统 | 缺失（代码审计）· 真机 BLOCKED（未接线，复核无意义） |
| Narrator / NVDA 朗读 TextArea | 读不到（无 UIA/IAccessible） | BLOCKED（GAP-A11Y） |
| VoiceOver / ATK | 无后端 | BLOCKED（非 Windows） |
| 200% DPI | DIP 不变、像素按 scale 放大；命中/caret 已数值锁定（T6 `TextAreaDPIMatrix` 至 200%） | 数值已覆盖；真机 200% 建议随 T10 门禁窗口复核 |
| 400% 缩放 | 同上，布局不变 | MANUAL-BLOCKED（无真机环境项） |
| 系统文本缩放（125%/150%） | `TextScale` 恒 1，不跟随 | 缺失（container.go:379-381） |
| 减少动态（系统"显示动画"关闭） | ReduceMotion 不跟随系统（仅 ctx 可设） | 缺失（无 SPI_GETCLIENTAREAANIMATION） |
| 触控长按选择/选择手柄/放大镜 | 无（宿主不产 Touch/Pen 事件） | 缺失（GAP-TOUCH-PEN） |
| 笔拖选/滚动 | 无 | 缺失 |
| RTL/bidi 朗读与视觉顺序 | 按 rune 处理（D8），无 bidi | 缺失/单独立项 |

---

## 7. GAP / MANUAL 索引与后续任务建议

- **GAP-A11Y（确认）**：无 UIA/IAccessible/ATK/VoiceOver；TextArea 平台暴露矩阵全缺失
  （§3）；最小接入点见 §4。建议后续任务 `a11y-semantics`（语义树 + Windows UIA 桥），
  排期按 01-CHARTER M5 条件项。
- **GAP-TOUCH-PEN（确认）**：宿主无 WM_POINTER/WM_TOUCH 转换；建议后续任务
  `touch-pen-input`（宿主设备事件 + TextArea 长按选择/手柄/放大镜）。
- **GAP-REAL-IME（部分关闭）**：TSF（Win10 微软拼音）已有真机证据链（§5.1）；
  剩余矩阵 MANUAL：Win7 IMM/五笔（BLOCKED-ENV）、DPI/多 monitor 候选贴边
  （BLOCKED-ENV）、组合期点击的平台侧提交/取消、真实失焦提交/取消。
- **缺失的系统偏好**：高对比、系统文本缩放、减少动态——建议并入 a11y 任务
  （MediaQuery/主题注入）。
- MANUAL 汇总：`MANUAL-NOT-RERUN`（§5.1 回放）、`MANUAL-BLOCKED`（Win7/多 monitor/
  400%）、`BLOCKED`（Narrator/NVDA/VoiceOver/ATK/高对比真机）。

> 本审计**未修改任何生产代码**；不新增无法运行的测试；真实 IME 未重跑，
> 不把历史证据计为本轮通过。