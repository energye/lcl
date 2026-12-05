# textarea-test-coverage · 进度

> 新会话每轮在本文件顶部追加：日期、执行的 Tn、改动、命令、结果、GAP/OPEN。
> 不要删除历史记录；失败/跳过也要写。

## 2026-12-05 · T2（选区、鼠标、右键菜单）

- 改动：
  - 新增 `wg/widgets/textarea_selection_matrix_test.go`（9 个用例函数，事件注入、无 sleep）：
    单击落点矩阵、拖选（正反/跨行/跨空行/出控件释放/PointerCancel）、视口外自动滚动、
    Shift+单击扩展、双击按词/三击按行拖动、选区边界与跨行复制/剪切、选区绘制映射与
    深滚动完整性、右键菜单启用态/锚点/贴边、菜单点击一次/关闭。
  - 生产修复（先 RED 后修复）：
    - `FIX-TA-SHIFT-CLICK` textarea.go:1049-1054：普通单击带 Shift 时 `ExtendTo(off)`
      从锚点扩展（旧行为折叠到点击点）。GAP-SHIFT-CLICK 关闭。
    - `FIX-TA-WORD-LINE-DRAG` textarea.go:58-64、1132-1158、1195-1230：双击/三击拖选
      按词/按行扩展。按下时记录初始词/行 `dragSpan` 作为稳定端，双向拖动都保留初始段
      （反向拖不会丢词/丢行）；`taWordRangeAt` 与 `SelectWordAt` 同语义（连续非空白=一词，
      词不跨行）。
    - `FIX-TA-DRAG-AUTOSCROLL` textarea.go:1070-1193：拖选越出文本视口自动滚动。
      每步纵向一行/横向 24px，选区焦点投影到视口边缘（越界距离不放大跳变），到量程夹紧；
      `dragScrollTick` 是"指针停留"重复步进的统一入口（真实宿主由 time.AfterFunc 驱动，
      与 Carousel 定时器同模式；headless 无帧泵时只由移动事件驱动，保证确定性）。
      GAP-DRAG-AUTOSCROLL 关闭。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T2 验收 | `go test ./wg/widgets -run 'TestTextArea(Selection|Pointer|Menu|Drag|Click)' -count=1` | **PASS**（9 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6 |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据（修复前 → 修复后）：
  - Shift+单击：`Shift+单击扩选 {6 6}`（期望 [2,6)）→ GREEN。
  - 双击拖动：`双击拖动应按词扩展: "hello wo"`（期望 "hello world"）→ GREEN。
  - 自动滚动（受控实验：越界分支临时退回旧"只扩展"路径）：`一次越界移动应步进一行:
    scrollPx=41 lineH=21`——旧行为被插入符跟随放大到约两行 → GREEN（严格一步）。
  - 测试侧修正：SelectionBoundary 首版未先聚焦，键盘复制未路由（`跨行复制 ""`）；
    已补点击聚焦，非生产 bug。
- OPEN-MENU-RIG 关闭：`mountTAOverlay` 用真实 `overlay.Host`（带视口）挂 TextArea；
  已断言菜单锚点（PointAnchor=点击点）/BandPopup/Dismiss 标志/贴边不越视口、
  四项启用态（无选区/选区/剪贴板/只读/组合期）、选区内外右键光标语义、
  点击项只执行一次并关闭、禁用项不消费不关闭、外部点击与 Esc 关闭、禁用控件无菜单。
- 覆盖矩阵变化：第 5 域 13 项升级（单击/内边距外部/拖选/自动滚动/Shift+单击/双击类别/
  双击拖动/三击拖动/跨行复制剪切/行尾不吞行/深滚动完整性等）；第 14 域 6 项升级；
  第 1 域补"最后空行点击"。
- GAP/OPEN：关闭 GAP-SHIFT-CLICK、GAP-DRAG-AUTOSCROLL、OPEN-MENU-RIG；
  新增并闭环 FIX-TA-SHIFT-CLICK、FIX-TA-WORD-LINE-DRAG、FIX-TA-DRAG-AUTOSCROLL。
  仍开放：GAP-CACHE-JUMP（T5）、GAP-CRLF-PASTE（T3）、GAP-TAB-RENDER（T4）、
  菜单不抢焦点/关闭后焦点恢复（T2 未断言，T7）、双击选词只读（T7）、菜单 DPI（T6）。
- 下一步：T3（剪贴板、撤销/重做），先写 GAP-CRLF-PASTE 的 RED。

## 2026-12-05 · T1（编辑与导航矩阵）

- 改动：
  - 新增 `wg/widgets/textarea_edit_nav_matrix_test.go`（13 个用例函数，全部事件注入、
    无 sleep）：插入位置/选区替换/增补平面/AltGr、D3 Enter 矩阵、Backspace/Delete 边界、
    KeyUp+KeyRepeat、控制字符与 `\r`→`\n`、Ctrl+Tab 契约、导航矩阵、Page 矩阵、
    折叠方向、目标列、Ctrl+词删、OnChanged 契约、边界不变量。
  - 生产修复（先 RED 后修复，均附回归断言）：
    - `FIX-TA-EMPTY-SPAN` textarea.go:796-803：paintLines 窗口缓存跳过条件补
      `hasSpan` 存在性。空行窗口恰为 `{0,0}`，与 winSpan 缺失时的零值相同，
      "编辑后变空的行"会被误判已同步、节点残留旧文本（Enter 文首/空行用例 RED 实证）。
    - `FIX-TA-GOAL-COL` textarea.go:61-63、1107-1116：navKey 目标列记忆（D4）。
      连续 ↑/↓/Page 沿用上次目标 x；当前位置 ≠ 上次纵向落点（点击/编辑/水平导航
      挪过光标）时按当前列重取。GAP-DESIRED-COL 关闭。
    - `FIX-TA-FOLD-VERT` textarea.go:1117-1129：有选区普通 ↑/↓ 折叠——上折起点、
      下折终点，折叠本身不额外跨行。
    - `FIX-TA-ARROW-COLLAPSE` textkeys.go:161-185：有选区普通 ←/→ 只折叠——左折
      `sel.Start`、右折 `sel.End`（旧实现从 `sel.End±1` 走，右移会越过终点）。
      GAP-ARROW-COLLAPSE 关闭。
    - `FIX-TA-CTRL-WORD-DEL` textinput.go:899-934 + textkeys.go:105-119：
      `deleteWordSpan` 按词删除（词边界与 Ctrl+←/→ 同源；有选区只删选区；
      行首/行尾合并相邻换行；一次一条撤销项）。GAP-CTRL-BACKSPACE 关闭。
    - `FIX-TA-CHANGED-GATE` textarea.go:160-176：OnChanged 只对文本变更播报一次；
      纯选区变化（导航/点击/滚轮）只刷新视口不回调。旧实现 lite 钩子不区分
      textChanged，一次 PageDown 就会播报旧值。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T1 验收 | `go test ./wg/widgets -run 'TestTextArea(Edit|Nav|Key|Boundary)' -count=1` | **PASS**（6.4s，13 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS**（0.96s） |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | **PASS**（1.84s / 0.12s / 6.55s） |
  | 构建 | `go build ./wg/...` | OK |
  | 格式/静态 | `gofmt -l`（4 个改动文件）、`go vet ./wg/widgets ./wg/input` | 干净 |

- RED→GREEN 证据（修复前 → 修复后）：
  - Enter/文首、Enter/空行：`行 0 节点文本 "aa"，模型 ""`（空行窗口零值跳过重绘）→ GREEN。
  - 折叠：`左折点 4 sel={4 4}，期望 2/空` → GREEN。
  - 目标列：`短→长 行 2 列 4，期望 2/10` → GREEN。
  - Ctrl+退格：`"foo bar ba"，期望 "foo bar "` → GREEN。
  - OnChanged：导航/滚动触发 10 次（全部旧值）→ 0 次；编辑恰 1 次且值完整。
- OPEN-CTRL-TAB 结论：**锁现状**——Ctrl+Tab / Ctrl+Shift+Tab 与 Tab 一致做焦点遍历、
  不插 `\t`（`TestTextAreaKeyCtrlTabContract`）；标签页/文档切换属应用层快捷键，
  控件层不做特判。OPEN 关闭。
- 覆盖矩阵变化：第 2 域 Ctrl+Tab 锁现状；第 3 域升级 5 项（D3 Enter、KeyUp/Repeat、
  OnChanged 导航不触发、不变量、AltGr/emoji 说明）、第 4 域升级 7 项（clamp、词移、
  ↑↓、目标列、折叠、Ctrl+词删、导航不触发 OnChanged）；PageUp/Down 仍 `[~]`
  （caret 可见未断言）。
- GAP/OPEN：关闭 GAP-DESIRED-COL、GAP-ARROW-COLLAPSE、GAP-CTRL-BACKSPACE、
  OPEN-CTRL-TAB；修复中新发现 FIX-TA-EMPTY-SPAN、FIX-TA-CHANGED-GATE（均已闭环）。
  仍开放：GAP-CRLF-PASTE（T3）、GAP-TAB-RENDER（T4）、GAP-RTL-GRAPHEME（T8），
  及其余按原归属。
- 下一步：T2（选区/鼠标/右键菜单），先写 GAP-SHIFT-CLICK / GAP-DRAG-AUTOSCROLL 的 RED。

## 2026-12-05 · T0（基线审计与规格冻结）

- 改动：仅本任务目录（`coverage-matrix.md` 全部项已标状态；本文件）；未改生产代码，
  未触碰工作区其他未提交改动。
- 阅读：`textarea.go` 全文（Build/paintLines/layoutMetrics/onFocus/onWheel/onPointer/
  onKey/navKey/pruneCache）；`input/textinput.go`、`input/textkeys.go`、
  `widgets/textmenu.go`、`widgets/scrollbar.go`；现有 10 个 TextArea 相关测试文件 +
  `wg/input`、`wg/textinput` 测试清单；`examples/textarea/spec.json` 与 `main.go`；
  04 §B11（C28 换行语义）。

### 命令与结果

| 范围 | 命令 | 结果 |
|---|---|---|
| widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS 40/40**（1.04s）；含 ReadOnlyMatrix、LargeText/Position/Function 矩阵 |
| 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS（0.16s / 0.14s / 5.21s） |
| 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS 6/6**（2.43s，blit/ghost/overlay） |

日志：`.shots/textarea-test-coverage/t0-{focused,packages,pixel}.log`（不提交）。

### 审计输出

- 已覆盖：编辑命令/删除合并矩阵、Enter 位置矩阵、导航矩阵（同宽行）、双击/三击、
  深滚动点击映射、水平滚动/窗口化/长行编辑、纵横滚动条策略/量程/滑块几何、
  拖动轨道/翻页/clamp、blit 像素一致与残影、1MB 粘贴与撤销、5 万行深位编辑、
  16 万单行、只读拒绝矩阵、菜单项启用态、Tab 焦点遍历、MaxLength 键入/粘贴、
  IME 组合归属/提交/取消（模型与输入层）。
- 部分覆盖：选区端点/折叠方向、鼠标语义扩展、IME 位置矩阵/候选锚点、
  受控 API/多实例/生命周期、主题/DPI/视觉、右键菜单集成、缓存顶底跳、
  系统剪贴板、性能 p50/p99/内存。
- 缺失：Shift+单击、拖选自动滚动、目标列记忆、焦点/悬停视觉、选区绘制像素、
  组合下划线像素、DPI/主题矩阵、UIA/ATK、真实 IME 手工矩阵、触控/笔、fuzz/soak。
- N/A：软折行、TextArea AutoSize/MaxLines/OnSubmit/密码、多渲染后端。
- OPEN：
  - `OPEN-CTRL-TAB`：Ctrl+Tab 当前按 Tab 走焦点遍历（textkeys.go:186-193 放行
    CodeTab）；成熟应用常为切换文档/标签。T1 锁现状或改契约需拍板。
  - `OPEN-CLICK-COMPOSING`：组合期点击不主动提交组合（onPointer 无 composing
    分支），是否依赖 TSF/IMM 平台裁决需 T4 验证。
  - `OPEN-MENU-RIG`：`controlRig` 无 Overlay，菜单打开/点击/关闭集成测试需扩展
    rig（参考 `widgets/feedback_test.go` 的 `overlayHost`）。

### 决策（冻结）

- **D1 软换行**：不支持；测试只锁定“长行水平滚动 + 窗口化排版”（textarea.go:28-30）。
- **D2 Tab**：焦点遍历、不插 `\t`（已测）；多行粘贴保留 `\t` 在模型，排版/命中契约
  由 T4 实测锁定；若现状为 tofu，记 `GAP-TAB-RENDER` 并按制表位/空格展开修复。
- **D3 Enter**：换行只走字符管线（C28，04 §B11）；Enter/Shift+Enter/Ctrl+Enter
  最终均落 `\n`（Ctrl+Enter 的 WM_CHAR=0x0A），无提交通道；KeyDown 不插文本。
- **D4 目标列**：**实现记忆**。T1 先写 RED（长行第 N 列 → 短行 → 再 ↓ 不漂移），
  再在 `navKey` 记录 desired-x；点击/编辑/水平导航/Home/End/PageUp/PageDown 重置。
- **D5 Value**：**失焦同步**。编辑中以 `Editor()` 为事实源；FocusOut 时
  `Value = editor.Value().Text`；订阅 OnChanged 时仍逐次同步。T7 写契约测试。
- **D6 鼠标**：**Shift+单击扩展 + 拖选视口外自动滚动都实现**。T2 先 RED，再补
  `onPointer` Shift 分支与边缘自动滚动（帧请求驱动），T5 交叉验证滚动几何。
- **D7 无障碍**：本轮**只审计**（T8 产出 `textarea-a11y-platform.md`），不接
  UIA/ATK；无实现证据记 `GAP-A11Y`。
- **D8 RTL/grapheme**：**按 rune 现状**锁定测试并记录 `GAP-RTL-GRAPHEME`；
  字素化单独立项，不在本任务偷改。

### 具体缺口（文件 / 行为 / 预期）

| ID | 位置 | 现状 | 预期 | 归属 |
|---|---|---|---|---|
| GAP-SHIFT-CLICK | textarea.go `onPointer`（961-1015） | 无 Shift 分支，Shift+单击折叠选区 | 从 anchor 扩展到点击点 | T2（D6 实现） |
| GAP-DRAG-AUTOSCROLL | textarea.go `onPointer` | PointerMove 只 ExtendTo，无视口外自动滚动 | 近边缘按帧滚动并扩展选区 | T2/T5（D6 实现） |
| GAP-DESIRED-COL | textarea.go `navKey`（1060-1117） | 每次由当前列 `colX` 重算 | 记忆目标 x，跨短行不漂移 | T1（D4 实现） |
| GAP-ARROW-COLLAPSE | textkeys.go `move`（155-168）+ textinput.go `MoveCursor`（572-581） | 有选区按 ← 落 `sel.End-1` | 左/上折起点，右/下折终点 | T1 |
| GAP-CTRL-BACKSPACE | textkeys.go `isEditingKey`（186-193） | Ctrl+Backspace/Delete 只删 1 rune | 按词删除 | T1 |
| GAP-WHEEL-HIPREC | textarea.go `onWheel`（944-951） | delta < 半行时强制 ±3 行 | 精确 delta 累积/平滑，不跳变 | T5 |
| GAP-CRLF-PASTE | textinput.go `filter`（834-855） | `\r\n` 各写一个 `\n` → 双换行 | CRLF 归一为单个 `\n` | T3 |
| GAP-VALUE-SYNC | textarea.go `onLiteEdited`（157-163） | 未订阅 OnChanged 时 Value 滞后 | 失焦同步（D5） | T7 |
| GAP-FOCUS-STATE | textarea.go Build（200-210） | 只有静态边框/底色，无 hover/focus 态 | 对齐 antd active（Input `statusBorder`+光晕） | T6/T7 |
| GAP-TAB-RENDER | wg/text 无 tab 处理 | 粘贴 `\t` 渲染未知（疑 tofu） | 制表位/空格展开，测量/命中一致 | T4 |
| GAP-CACHE-JUMP | textarea.go `pruneCache`（331-349） | 只裁 scrollLine 上方远行 | 顶底反复跳后缓存有界（≤700） | T5 |
| GAP-A11Y | 全仓无 UIA/IAccessible/ATK | 屏幕阅读器不可见 | T8 审计 + 后续立项 | T8 |
| GAP-REAL-IME | 单测仅 fake session | 真实 IMM/TSF 矩阵缺失 | T8 手工清单 + 证据 | T8 |
| GAP-MENU-TESTS | textmenu.go | 打开/点击/关闭无控件级测试 | overlay rig + 4 项启用态 + 只执行一次 | T2/T7 |
| GAP-RTL-GRAPHEME | rune 计数/导航 | emoji ZWJ/组合符未定义 | 现状锁定 + 单独立项（D8） | T1/T8 |
| GAP-TOUCH-PEN | 无 | 触摸/笔选择/滚动未覆盖 | T8 审计 | T8 |

### 覆盖矩阵变化

- `coverage-matrix.md` 全部 17 域逐项状态已填：`[x]`/`[~]`/`[ ]`/`[N/A]`，无空白项。

- 下一步：**T1**（编辑与导航矩阵）。新增 `wg/widgets/textarea_edit_nav_matrix_test.go`；
  生产修复仅 D4 + GAP-ARROW-COLLAPSE + GAP-CTRL-BACKSPACE，先 RED 后修复；
  OPEN-CTRL-TAB 在 T1 开工时给结论。

## 2026-12-05 · 立项与交接包

- 创建任务 `textarea-test-coverage`（state=NEW，component=TextArea）。
- 产出：
  - `plan.md`：上下文、规格边界、T0–T10 任务、验收、命令、启动提示词。
  - `coverage-matrix.md`：按 17 个域组织的逐项覆盖矩阵（T0 已完成填状态）。
  - `progress.md`：本文件。
- 任务来源：上一轮对话中整理的“自绘多行 TextArea 全功能测试覆盖”清单。
- 当前未执行任何生产代码改动。

### 交接包定稿

- 校正了计划中的实际测试路径：`wg/textarea_longline_test.go`、
  `wg/textarea_scroll_test.go` 在 `wg/` 根目录，不在 `wg/widgets/`。
- T8 产出文件名统一为 `wg/tasks/textarea-test-coverage/textarea-a11y-platform.md`。
- 现有测试补充了 `wg/textinput/*test.go`。
- 文档入口固定为：`plan.md` → `coverage-matrix.md` → `progress.md`；三者均在本目录。

### 当前工作区注意

工作区已有未提交/未跟踪改动（不要覆盖、不要回滚）：

- `wg/examples/internal/audit/spec.go`
- `wg/examples/textarea/spec.json`
- `wg/input/textinput.go`
- `wg/tasks/ledger.json`（本任务创建时更新）
- `wg/textarea_longline_test.go`
- `wg/widgets/scrollbar.go`
- `wg/widgets/textarea.go`
- 未跟踪：`wg/widgets/textarea_function_matrix_test.go`、
  `wg/widgets/textarea_large_text_test.go`、`wg/widgets/textarea_longline_edit_test.go`、
  `wg/widgets/textarea_position_matrix_test.go`
- 本任务目录：`wg/tasks/textarea-test-coverage/`

执行 Tn 前先 `git status --short`，确认没有把用户正在改的文件当成自己的改动。

## 模板：下一轮追加

```markdown
## YYYY-MM-DD · Tn

- 改动：
- 新增测试：
- 命令与结果：
- 覆盖矩阵变化：
- GAP/OPEN：
- 下一步：
```
