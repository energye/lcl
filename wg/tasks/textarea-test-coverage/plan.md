# TextArea 自绘多行输入测试全覆盖 · 交接计划

> 状态：NEW（只做测试与必要修复）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/textarea.go`
>
> 关联：`wg/input/textinput.go`、`wg/input/textkeys.go`、`wg/widgets/textmenu.go`、
> `wg/widgets/scrollbar.go`、`wg/examples/textarea/spec.json`
>
> 目标：把“能输入”提升为 **编辑模型、键鼠交互、IME、多行、滚动虚拟化、
> 自绘几何、DPI/主题、只读/禁用、右键菜单、无障碍、性能** 的全覆盖测试。

---

## 0. 新会话先读

新会话不需要重新读整份历史对话，按顺序读这些即可：

1. 本文件；
2. `wg/tasks/textarea-test-coverage/coverage-matrix.md`（逐项勾选矩阵）；
3. `wg/tasks/textarea-test-coverage/progress.md`（每轮追加进度）；
4. `wg/widgets/textarea.go`（控件行为/滚动/事件）；
5. `wg/input/textinput.go`、`wg/input/textkeys.go`（编辑模型/按键语义）；
6. `wg/widgets/textmenu.go`（右键菜单）；
7. 现有测试：`wg/widgets/textarea_*_test.go`、`wg/textarea_*_test.go`、
   `wg/input/*test.go`、`wg/textinput/*test.go`。

### 已确认的规格边界

- **不折行**：`TextArea` 目前不做软换行；长行按水平视口窗口排版 + 横向滚动。
  测试只验证“不折行 + 水平滚动”；如果产品要求软换行，单独立项，不要在本任务中偷偷改。
- **Tab 是焦点遍历**：Tab/Shift+Tab 不向文本插入 `\t`。粘贴进来的 `\t` 是否保留、
  如何测量/渲染，需要测试锁定。
- **Enter 语义**：多行模式 Enter 换行；Shift+Enter/Ctrl+Enter 按现有实现/产品契约，
  先确认再写断言，避免把提交和换行混在一起。
- **AutoSize 属于 `Input` 多行模式**，不是 `TextArea` 的固定高度语义；分别测试。
- **只读/禁用/右键菜单已存在**：只读可聚焦、选择、复制、全选，不拉 IME；
  禁用不聚焦、不编辑、不弹菜单。
- **真实 IME 是平台层能力**：单元测试主要用 fake session；真实 IMM/TSF/候选窗
  需要手工或带环境门控的集成测试，不能把 fake 测试当真实输入法验收。
- **当前编辑模型按 rune 计数/导航**：emoji ZWJ、组合附加符、RTL/bidi 是否按
  grapheme/视觉顺序处理，需要单独立规格；没有规格时只记录现状，不擅自承诺。

### 工程约束

- 先加测试，再改生产代码；只有用例暴露**明确的规格违背**才做最小修复。
- 不改公共 API，不引入第三方依赖，不重构无关代码。
- 新测试放在 `wg/widgets/textarea_*_test.go`，复用现有 `controlRig`/`mountTA` 等 helper。
- 测试必须确定性：不 sleep 等真实 IME，不依赖屏幕截图外部工具；像素测试用现有
  paint/blit oracle 或几何断言。
- 不提交 `.shots/`、日志、临时文件、`go test` 缓存产物。
- 每轮结束至少跑：
  - `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1`
  - `go test ./wg/input ./wg/textinput ./wg/widgets -count=1`
  - 收口轮：`go test ./wg/... -count=1`、`go vet ./wg/...`
- Windows PowerShell 下注意 UTF-8；命令输出乱码不影响代码，但写文件统一 UTF-8。
- 如果发现的是产品缺口而不是测试缺口：在 `progress.md` 记 `GAP-*`，拆成后续任务，
  不要用放宽断言的方式“修绿”。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 基线审计与规格冻结 | 无 | `coverage-matrix.md`、决策记录 |
| T1 | P0 | 编辑与导航矩阵 | T0 | `textarea_edit_nav_matrix_test.go` |
| T2 | P0 | 选区、鼠标、右键菜单 | T0/T1 helper | `textarea_selection_matrix_test.go` |
| T3 | P0 | 剪贴板、撤销/重做 | T0/T1 helper | `textarea_clipboard_undo_test.go` |
| T4 | P0 | IME 与多行语义 | T0/T3 helper | `textarea_ime_multiline_test.go` |
| T5 | P0 | 滚动、虚拟化、缓存边界 | T0/T1 helper | `textarea_scroll_virtual_test.go` |
| T6 | P1 | 自绘视觉、几何、DPI、主题 | T1/T5 | `textarea_render_geometry_test.go` |
| T7 | P1 | 只读/禁用、受控 API、生命周期 | T1/T2 | `textarea_state_api_test.go` |
| T8 | P1 | 无障碍、平台、真实 IME 清单 | T0 | `textarea-a11y-platform.md` + 手工记录 |
| T9 | P2 | 性能、压力、模糊、soak | T1/T3/T5 | `textarea_perf_test.go`、`textarea_fuzz_test.go` |
| T10 | P0 | 文档、门禁、任务收口 | 全部 | `progress.md`、最终报告 |

建议：**一次新会话只执行一个 Tn**。T1–T5 在 T0 完成后可并行；T6/T7 依赖 T1/T5 的
helper 与滚动几何；T8 可独立做审计；T9 最后做；T10 统一收口。

---

## 2. 任务详情

### T0 · 基线审计与规格冻结

**目标**：知道现在到底测了什么、缺什么、哪些是“不支持”而不是“没测”。

**步骤**

1. 跑现有 focused 测试，记录通过/失败/跳过；不要先改代码。
2. 列出 `wg/widgets/textarea_*_test.go`、`wg/textarea_*_test.go`、`wg/input/*test.go`
   的测试函数，映射到 `coverage-matrix.md`。
3. 读 `textarea.go` 的事件路径：`Build`、`paintLines`、`layoutMetrics`、
   `onFocus`、`onWheel`、`onPointer`、`onKey`、`navKey`、`pruneCache`。
4. 填 `coverage-matrix.md`：每项标 `已覆盖 / 部分 / 缺失 / N/A`，并写理由。
5. 冻结以下决策（写入 `progress.md` 的“决策”小节）：
   - `D1` 软换行：不支持，测试只锁定长行水平滚动。
   - `D2` Tab：焦点遍历，不插 `\t`；粘贴 tab 的显示契约。
   - `D3` Enter/Shift+Enter/Ctrl+Enter：以现有实现 + 产品意向为准。
   - `D4` 上下导航“目标列”是否必须记忆。
   - `D5` 不订阅 `OnChanged` 时 `Value` 是否必须同步。
   - `D6` Shift+单击、拖选自动滚动是否必须支持。
   - `D7` 无障碍等级：只做审计，还是本轮补 UIA/ATK。
   - `D8` RTL/bidi/grapheme：按 rune 现状还是按字素。
6. 把确认的缺口按 T1–T9 归档；无法确认的写 `OPEN-*`，不要猜。

**验收**

- `coverage-matrix.md` 每个域都有状态，没有空白项；
- 至少列出 10 个具体缺口（文件/行为/预期）；
- 不修改生产代码；
- 现有测试基线结果记录在 `progress.md`。

---

### T1 · 编辑与导航矩阵（P0）

**目标**：用表驱动测试锁死“文本编辑 + 光标导航”的边界行为。

**新增文件**：`wg/widgets/textarea_edit_nav_matrix_test.go`

**建议复用 helper**

- `newControlRig`、`r.click`、`r.drag`、`r.clickCount`、`r.disp.Key`
- `mountTA`、`mountAt`、`focusTA`、`typeEnter`、`maxHOff`、`maxScrollPx`
- `assertLineNodesSync`、`selectedText`、`manyLines`、`longLine`

**覆盖**

- 插入：空文档/文首/文中/文末/行首/行中/行尾/最后空行；有选区替换。
- Enter：文首/文中/文末/空行/末尾换行；Shift+Enter/Ctrl+Enter 按 D3。
- Backspace/Delete：文首/文末/行首/行尾/空行/跨行合并/无操作边界。
- 控制字符：NUL/BEL/ESC 过滤；`\r\n`/`\r` → `\n`；单行拒绝换行。
- 键盘布局：AltGr/死键至少用构造 `KeyEvent` 验证不被快捷键吞。
- 导航：←/→、Ctrl+←/→、Shift 扩选、Home/End、Ctrl+Home/End、Up/Down、
  PageUp/PageDown、Shift+Page、首尾 clamp、空行。
- 目标列：按 D4 断言“保持”或“明确不保持”。
- 选区折叠方向：左/上折起点，右/下折终点。
- KeyDown/KeyUp：KeyUp 不二次执行；长按重复不跳双字符。
- 导航/滚动不触发 OnChanged；编辑触发一次且值完整。
- 边界不变量：`0 <= FocusPosition <= Len`、`LineCount = \n 数 + 1`。

**验收**

- 新测试只依赖 `input`/`widgets` 现有契约，不 sleep；
- `go test ./wg/widgets -run 'TestTextArea(Edit|Nav|Key|Boundary)' -count=1` 绿；
- 每个失败若不是实现 bug，必须在 `progress.md` 写明规格依据；
- 不修改生产代码（除非确认 bug，另记 `FIX-*`）。

---

### T2 · 选区、鼠标、右键菜单（P0）

**目标**：把点击/拖选/双击/三击/Shift 扩展/右键菜单全部锁死。

**新增文件**：`wg/widgets/textarea_selection_matrix_test.go`

**覆盖**

- 单击：文本区/行尾右侧/空行/内边距/外部；caret 与选区折叠。
- 拖选：正向/反向/跨行/跨空行/拖出视口/拖出控件后释放/PointerCancel。
- **Shift+单击扩展**：若 D6 要求，当前 `onPointer` 未见 Shift 分支，需先测出 RED。
- **拖选自动滚动**：拖到上下边缘外是否滚动；没有实现则记 `GAP-DRAG-AUTOSCROLL`。
- 双击：英文/数字/下划线/CJK/标点/空白/emoji；双击行尾/空行。
- 三击：非空行/空行/末行；三击后拖动按行扩展。
- Shift+方向/Home/End/Page、Ctrl+A、全选替换。
- 跨行选区包含/不包含换行；复制/剪切结果与行数。
- 深滚动/虚拟化裁剪后选区仍完整；跨缓存边界。
- 滚轮/滚动条不改选区；点滚动条不移动 caret。
- 右键：选区内保留、选区外落 caret；菜单项启用态；只读/禁用/组合期；
  菜单锚点/贴边/关闭；点击项只执行一次。
- 选区绘制几何：逐行矩形、行高、端点、半透明；水平滚动/裁剪后正确。
- IME 组合替换选区、取消恢复原选区（可放到 T4 交叉验证）。

**验收**

- `go test ./wg/widgets -run 'TestTextArea(Selection|Pointer|Menu|Drag|Click)' -count=1` 绿；
- 右键菜单至少覆盖 4 项启用/禁用 + 只读 + 空剪贴板；
- 未实现的 Shift+单击/自动滚动必须有明确 `GAP-*` 记录，不能默默跳过。

---

### T3 · 剪贴板、撤销/重做（P0）

**目标**：锁死复制/剪切/粘贴、换行归一、单步撤销、栈边界。

**新增文件**：`wg/widgets/textarea_clipboard_undo_test.go`

**覆盖**

- Copy/Cut/Paste：无选区、有选区、跨行、空剪贴板、无文本、权限失败。
- 换行归一：LF/CRLF/CR 混合；单行拒绝换行；末尾换行保留策略。
- 粘贴替换选区、插入 caret、caret 在末尾、滚动到底。
- 大粘贴 1MB/2 万行、MaxLength 截断、缓存有界（可与 T5 交叉）。
- 一次粘贴/剪切单步撤销；连续粘贴/撤销/重做；redo 在新编辑后清空。
- Undo/Redo 恢复文本、行数、选区、caret、滚动可见性、滚动条量程。
- 程序化 `SetValue` 清空历史；只读切换后行为；组合期间 undo 按契约。
- Ctrl+Z/Ctrl+Y/Ctrl+Shift+Z；栈顶/栈底；64 上限（如实现如此）。
- OnChanged 在撤销/重做时触发且值完整。
- 只读：Copy 可用，Cut/Paste 不可用；右键菜单同步置灰。
- 长行水平滚动后复制完整选区，不能只复制窗口片段。

**验收**

- `go test ./wg/widgets -run 'TestTextArea(Clipboard|Undo|Redo|Paste|Cut|Copy)' -count=1` 绿；
- 大粘贴测试有明确上限（行数/节点数/耗时），不靠“看起来快”；
- 失败项记录 `GAP-*` 或 `FIX-*`。

---

### T4 · IME 与多行语义（P0）

**目标**：把组合/提交/取消、候选锚点、多行换行与行模型测清楚。

**新增文件**：`wg/widgets/textarea_ime_multiline_test.go`

**覆盖**

- 组合开始/更新/重复同串 no-op/提交/取消；组合串替换上次区间。
- 提交替换选区、caret 在结果后、一次撤销、OnChanged 一次。
- 取消恢复组合前文本/选区/滚动。
- 组合位置：文首/文中/文末/空行/最后一行/长行水平滚动后。
- 候选锚点：caret 随纵向/横向滚动；resize/DPI 变化；贴边不越界。
- 组合下划线/分段绘制；裁剪到视口；提交/取消消失。
- 组合期间 Enter/Tab/Esc/Backspace/方向键归 IME；Ctrl 快捷键归编辑器。
- 组合期间 Ctrl+C/V/X/A/Z 行为；不重复上屏、不卡死。
- MaxLength 组合中暂超、提交截断；不产生半个字符。
- 只读/禁用不拉 IME；失焦提交/取消按平台契约。
- 多行：Enter 换行、Shift+Enter/Ctrl+Enter 按 D3；空文档 1 行；
  末尾 `\n` 产生最后空行；连续空行；仅 `\n`；LineStart/LineEnd。
- 跨行选区/Cut/Paste/Undo；删除选区合并行。
- Tab 焦点遍历不插 `\t`；粘贴 tab 的测量/渲染/命中。
- 真实 IME 手工清单放 T8；本任务只做 fake session + 可自动化的模型断言。

**验收**

- `go test ./wg/widgets -run 'TestTextArea(IME|Compose|Multiline|Newline|Line)' -count=1` 绿；
- 至少覆盖“提交替换选区”“取消恢复”“组合期按键不抢”“MaxLength 截断”；
- 真实 IME 不做假绿；无法自动化的在 `progress.md` 标 `MANUAL-*`。

---

### T5 · 滚动、虚拟化、缓存边界（P0）

**目标**：锁死像素滚动、滚动条、长行窗口、深跳行映射、缓存上限。

**新增文件**：`wg/widgets/textarea_scroll_virtual_test.go`

**覆盖**

- 垂直滚轮：方向/步长/顶底 clamp/高精度 delta；无 overscroll。
- 水平滚轮/Shift+滚轮；`hOff` clamp；纵向滚动不改 `hOff`；滚动不移动 caret。
- 滚动条 Auto/Always/Never：无溢出/恰好/1px 溢出；占位与内边距；纵横两趟收敛。
- 滑块比例/最小长度/轨道内 clamp；拖动、点轨道翻页、拖出轨道；
  滚动条操作不改选区/焦点。
- 像素偏移：末行完整可见；`maxScrollPx = contentH - innerH`；整像素 blit。
- caret 自动滚入：键入/回车/导航/粘贴/IME；滚轮/滚动条不拽回。
- 增删行后量程/视口映射；顶部插入内容的锚定契约。
- 深跳：拖滑块、Ctrl+End、点击深行；可见行文本逐行正确。
- **缓存上限**：反复“底部→顶部→底部”跳转后 `CachedLines()` 仍有界；
  `pruneCache` 只裁视口上方远行，注意下方旧行是否残留。
- 长行窗口：只排可视前缀；End/Home/中段 caret 横向滚入；
  点击/选区按 `hOff`；guard 不露半字形。
- 纯滚动 blit 像素一致；无残影；滚动条不覆盖文本。
- 拖选到视口外自动滚动（与 T2 交叉）；resize/DPI 后量程收敛。
- 父容器/嵌套滚动归属。

**验收**

- `go test ./wg/widgets -run 'TestTextArea(Scroll|Virtual|Cache|Deep|Horizontal|Wheel)' -count=1` 绿；
- 增加 `CachedLines()` 上限断言（建议 ≤700，沿用现有测试口径）；
- 像素测试用现有 `TestTextAreaScrollBlitPixelEqual` 风格，不引入脆弱截图。

---

### T6 · 自绘视觉、几何、DPI、主题（P1）

**目标**：证明“画得对”而不只是“数据对”：caret、选区、组合下划线、裁剪、命中。

**新增文件**：`wg/widgets/textarea_render_geometry_test.go`

**覆盖**

- 背景/边框/圆角/内边距；焦点/悬停/禁用 token；文字不越界、不压条。
- caret：每个列位置、行首/行尾/空行/末尾；宽高/基线；失焦/禁用隐藏；
  水平滚动后位置正确。
- 选区：逐行矩形、行高、端点、半透明；跨行/空行；高对比可辨。
- 组合下划线/分段：区间、颜色、裁剪、行边界；提交/取消消失。
- 命中测试：局部/根坐标、滚动/`hOff`/DPI；字符中点、行尾右侧、空行、
  内边距、外部。
- 坐标不变量：caret/selection/IME 锚点/命中点四者一致。
- 裁剪：视口边缘、滚动条区域、内边距；不出现半字形/越界。
- 滚动条布局/占位/命中；Overlay 条不遮文本。
- 右键菜单锚点/贴边/DPI。
- DPI 100/125/150/200%；resize；主题切换；字体回退/缺字。
- 如已有 golden/paint oracle，优先扩展；没有则用几何/绘制指令断言，不新建
  重型截图基建。

**验收**

- `go test ./wg/widgets -run 'TestTextArea(Render|Geometry|DPI|Theme|Caret|SelectionPaint)' -count=1` 绿；
- 至少覆盖 3 个 DPI 档位 × 2 个主题；
- 像素容差写明（参考现有 blit 测试 ≤2/255）。

---

### T7 · 只读/禁用、受控 API、生命周期（P1）

**目标**：锁死状态切换、API 契约、重建/多实例，不把“能编辑”当唯一场景。

**新增文件**：`wg/widgets/textarea_state_api_test.go`

**覆盖**

- `Value` 初值/首次 Build/外部 SetValue/编辑后 Editor 为准；
  **不订阅 OnChanged 时 `Value` 是否同步**按 D5 写契约测试。
- OnChanged：完整值、次数/顺序、编辑/撤销/粘贴/IME 触发；导航/滚动不触发；
  回调内 SetValue/Focus 不递归。
- MaxLength：0/负数/超大；键入/粘贴/IME/undo；截断后 caret。
- ReadOnly/Disabled 运行时切换：焦点、IME、菜单、视觉、编辑；切换后清理。
- 程序化 Focus/Blur/SetSelection/SetValue/Clear/Scroll；越界 clamp。
- 多实例独立：文本/焦点/选区/滚动/撤销栈；共享剪贴板。
- 重建：Build 多次、挂载/卸载、主题/尺寸变化后状态保留契约。
- 右键菜单：只读/禁用/组合期/空剪贴板；点击项只执行一次；Esc/外部关闭。
- 错误路径：nil clipboard、无 IME、空/超长输入、无效 UTF-8。
- 事件顺序：change → submit → blur（若存在）。

**验收**

- `go test ./wg/widgets -run 'TestTextArea(State|API|ReadOnly|Disabled|Rebuild|Menu)' -count=1` 绿；
- `Value` 语义在测试名/注释中明确，不能靠猜；
- 菜单至少覆盖 4 项启用/禁用 + 只读 + 空剪贴板。

---

### T8 · 无障碍、平台、真实 IME（P1，可能 BLOCKED）

**目标**：自绘控件不能只有“视觉像输入框”，要确认平台可访问性与真实输入法行为。

**新增文件**：`wg/tasks/textarea-test-coverage/textarea-a11y-platform.md`

**审计**

- 搜索 `UIA`、`IAccessible`、`ATK`、`AT-SPI`、`AX`、`accessibility`、
  `role`、`value`、`selection` 等实现/测试。
- 确认 `TextArea` 是否向平台暴露：角色、名称、值、只读/禁用、caret/选区、
  文本变化事件、键盘操作。
- 若没有实现：记为 `GAP-A11Y`，不要在本任务里硬写无法运行的测试；
  给出最小接入点（控件节点、事件、平台桥）和后续任务建议。

**手工清单**

- Windows：UIA/IAccessible + Narrator/NVDA；微软拼音/五笔 IMM/TSF；
  候选窗随滚动/DPI/多 monitor；失焦提交/取消。
- macOS：NSTextInputClient + VoiceOver。
- Linux：IBus/Fcitx + ATK/AT-SPI。
- 高对比/强制颜色、200%/400% 缩放、减少动态。
- 触控/笔：长按选择、选择手柄、拖选/滚动（若产品支持）。

**验收**

- 审计结论明确：已支持/部分/缺失；
- 真实 IME 至少给出可复现步骤、环境、预期、实际、证据路径；
- 无法执行的平台标 `BLOCKED` 并写原因，不伪造通过。

---

### T9 · 性能、压力、模糊、soak（P2）

**目标**：防止“功能对但一用就卡/泄漏”。

**新增文件**：`wg/widgets/textarea_perf_test.go`、`wg/widgets/textarea_fuzz_test.go`

**覆盖**

- 按键延迟 p50/p95/p99；文本变长不出现 O(n) 退化。
- 10k/50k/1M 行、千万字符、16 万单行：挂载、滚动、深跳、编辑、全选、删除、撤销。
- 1MB/2 万行粘贴；连续回车；IME 快速提交；行池有界。
- 滚动 FPS/掉帧、blit 命中率、resize/DPI/主题切换耗时。
- 内存：行缓存/度量缓存/撤销栈；mount/unmount、反复重建无泄漏。
- 空闲 CPU：caret 闪烁不整页重绘。
- 事件风暴：按键重复、滚轮 burst、拖选、快速切换焦点/主题/尺寸。
- Fuzz：随机插入/删除/选区/滚动/IME/undo，校验文本/行数/选区/滚动/缓存不变量。
- 重入：OnChanged 内 SetValue/Focus/Dispose。
- 基准阈值：参考现有 `textarea-10k` 探针（逐键 P95≈1ms、行池峰值 334）设置回归线，
  不要用绝对机器相关数字卡死；以 baseline + 容差为准。

**验收**

- `go test ./wg/widgets -run '^$' -bench 'BenchmarkTextArea' -benchmem` 可跑；
- `go test ./wg/widgets -run=^$ -fuzz=FuzzTextArea -fuzztime=30s` 至少本地跑过一轮；
- 性能结果写入 `progress.md`，含机器/尺寸/文档规模；
- 缓存节点数、内存/耗时阈值明确。

---

### T10 · 文档、门禁、任务收口（P0）

**目标**：让这批测试能被后来人复用，而不是一次性脚本。

**步骤**

1. 更新 `coverage-matrix.md` 最终状态；把 `GAP-*`/`OPEN-*` 分类。
2. 更新 `progress.md`：每轮改了什么、测试命令、结果、剩余风险。
3. 如新增/变化了示例行为，更新 `wg/examples/textarea/spec.json`（只改有必要的验收）。
4. 跑 focused → 包级 → 全量：
   - `go test ./wg/widgets -count=1`
   - `go test ./wg/input ./wg/textinput ./wg/widgets -count=1`
   - `go test ./wg/... -count=1`
   - `go vet ./wg/...`
5. 如仓库门禁要求：`go run ./wg/cmd/wg-gate task verify --id textarea-test-coverage`，
   再按流程 `task close`；不跳过失败项。
6. 最终报告：新增测试数、覆盖域、失败/跳过、已知缺口、性能数字、手工待办。

**验收**

- 全量测试/vet 绿（或明确记录环境性 skip）；
- `coverage-matrix.md` 无空白状态；
- `progress.md` 可让下一个会话直接接着做；
- 任务状态按仓库流程推进，不伪造证据。

---

## 3. 新会话启动提示词（复制即用）

### 通用

```text
你在 E:\app\workspace\lcl 工作，Go module 是 github.com/energye/lcl。
请先读：
- wg/tasks/textarea-test-coverage/plan.md
- wg/tasks/textarea-test-coverage/coverage-matrix.md
- wg/tasks/textarea-test-coverage/progress.md
- wg/widgets/textarea.go、wg/input/textinput.go、wg/input/textkeys.go

本次只执行任务 T__（见 plan.md）。先跑基线测试，复用现有 helper，新增测试优先，
不要重构无关代码。若发现生产 bug，先加失败用例，再做最小修复，并在 progress.md
记录 FIX-*。完成后汇报：新增/修改文件、测试命令与结果、覆盖矩阵变化、GAP/OPEN。
```

### 按任务替换

- T0：`本次只执行 T0：审计现有测试并填 coverage-matrix.md，冻结 D1–D8，不改生产代码。`
- T1：`本次只执行 T1：编辑与导航矩阵，新增 textarea_edit_nav_matrix_test.go。`
- T2：`本次只执行 T2：选区/鼠标/右键菜单，新增 textarea_selection_matrix_test.go。`
- T3：`本次只执行 T3：剪贴板/撤销重做，新增 textarea_clipboard_undo_test.go。`
- T4：`本次只执行 T4：IME/多行，新增 textarea_ime_multiline_test.go；真实 IME 留给 T8。`
- T5：`本次只执行 T5：滚动/虚拟化/缓存边界，新增 textarea_scroll_virtual_test.go。`
- T6：`本次只执行 T6：自绘视觉/几何/DPI/主题，新增 textarea_render_geometry_test.go。`
- T7：`本次只执行 T7：只读/禁用/受控 API/生命周期，新增 textarea_state_api_test.go。`
- T8：`本次只执行 T8：无障碍/平台/真实 IME 审计，产出 textarea-a11y-platform.md；无法执行的标 BLOCKED。`
- T9：`本次只执行 T9：性能/压力/模糊，新增 textarea_perf_test.go 与 textarea_fuzz_test.go。`
- T10：`本次只执行 T10：更新文档、跑全量测试/vet、按流程收口。`

---

## 4. 现有测试覆盖地图（避免重复造轮子）

| 文件 | 已覆盖重点 |
|---|---|
| `wg/widgets/textarea_test.go` | 点击定位行、键入、行数、上下/Shift、双击选词、滚轮、10k 虚拟化、OnChanged、滚动条量程、深滚动行映射、水平滚动、IME 所有权、ACP 映射 |
| `wg/widgets/textarea_scenarios_test.go` | 编辑命令矩阵、导航矩阵、指针矩阵、滚动矩阵、placeholder/自动滚入、MaxLength/50k |
| `wg/widgets/textarea_position_matrix_test.go` | 换行/删除位置矩阵、长行换行位置、横纵滚动条位置、滑块中段、角点、replace/undo |
| `wg/widgets/textarea_large_text_test.go` | 16 万单行、1MB 粘贴/撤销、5 万行深位导航/编辑、3 万行删除/撤销、滑块最小长度 |
| `wg/textarea_longline_test.go` | 长行滚动/拖拽像素一致、横纵组合 |
| `wg/textarea_scroll_test.go` | 滚动 blit 像素一致、caret 编辑无残影、overlay 滚动 |
| `wg/widgets/textarea_scrollbars_test.go` | 空内容隐藏、策略、caret 自动滚、重建、厚度 |
| `wg/widgets/textarea_function_matrix_test.go` | 多行粘贴撤销、长行组合窗、Tab 焦点遍历、Auto 滚动条随键入 |
| `wg/widgets/textarea_longline_edit_test.go` | 长行 Enter/Home/End/粘贴/清空/分割/选区/命中/横滚/撤销 |
| `wg/input/*test.go`、`wg/textinput/*test.go` | 编辑器模型、组合、MaxLen、监听器、适配器、ACP |

**读现有测试时优先复用断言，不要复制 helper。** 新增 helper 统一放在新测试文件顶部，
命名 `ta*` 前缀，避免和现有 `mountTA`/`mountAt`/`focusTA` 冲突。

---

## 5. 已知缺口清单（T0 起逐项确认）

| ID | 缺口/风险 | 归属 |
|---|---|---|
| GAP-SHIFT-CLICK | `onPointer` 未见 Shift 分支，Shift+单击可能折叠选区 | T2 |
| GAP-DRAG-AUTOSCROLL | 拖选到视口外没有自动滚动计时/扩展 | T2/T5 |
| GAP-CACHE-JUMP | `pruneCache` 只裁视口上方远行，反复顶底跳可能暂时超上限 | T5 |
| GAP-VALUE-SYNC | `onLiteEdited` 仅在订阅 OnChanged 时同步 `Value` | T7 |
| GAP-DESIRED-COL | `navKey` 每次从当前行算列，未记忆目标列 | T1 |
| GAP-A11Y | 未发现 UIA/IAccessible/ATK 适配 | T8 |
| GAP-REAL-IME | 单测是 fake session，缺真实 IMM/TSF 矩阵 | T8 |
| GAP-MENU-TESTS | 右键菜单实现存在但测试覆盖少 | T2/T7 |
| GAP-RTL-GRAPHEME | 按 rune 导航/计数，RTL/emoji ZWJ/组合符未定义 | T0/T1 |
| GAP-TOUCH-PEN | 触摸/笔选择/滚动未覆盖 | T8 |
| GAP-FOCUS-VISUAL | 焦点环/caret 闪烁/减少动态未像素化 | T6 |

> 这些是“待确认/待补”，不是已确认 bug。T0 先定规格，再决定测试断言或拆修复任务。

---

## 6. 完成定义（DoD）

- `coverage-matrix.md` 所有域有状态，P0 全部有自动化或明确手工步骤；
- 新增测试可在干净环境重复通过，无随机失败、无真实 IME 依赖；
- P1 缺口有任务/文档，不以“暂不测试”收尾；
- `go test ./wg/...` 与 `go vet ./wg/...` 绿；
- 生产代码改动仅限确认 bug 的最小修复，并有回归用例；
- `progress.md` 能让下一个新会话在 5 分钟内接上；
- 任务按仓库 `wg-gate` 流程 verify/close，证据不伪造。

---

## 7. 一句话交接

> 先做 T0 填矩阵和冻结规格；然后按 T1→T5 补 P0 自动化，T6/T7 补视觉与状态，
> T8 做无障碍/真实 IME 审计，T9 做性能/模糊，T10 收口。每次新会话只做一个 Tn，
> 先跑基线、复用 helper、先测试后修复。
