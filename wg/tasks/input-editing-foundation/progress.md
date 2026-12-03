# input-editing-foundation · 进度

## M1 编辑基础设施（2026-12-03，未提交）

范围：应用级快捷键表 + 编辑命令全集 + 系统剪贴板（L0 host 实现）。
归属遵守 L0–L5 分层：`input` 不触平台 API；`host` 只做 CF_UNICODETEXT 读写。

### 落地

- `wg/input/shortcut.go`：`Shortcut{Mods,Code}`、`Intent`、`ActionContext`、
  `IntentAction`（`Action` 名已被语义动作枚举占用）；`Dispatcher.AppShortcut/
  AppAction`；`matchShortcut` 只匹配按下沿无文本语义键。
- `wg/input/dispatch.go`：`Handler.Shortcut/Actions` 字段；`Dispatcher.Key`
  顺序 = 焦点 Key → 父链 Key → 父链 Shortcuts（命中即消费，Intent 按动态
  类型从命中节点向上找 Action，含应用级）→ 应用级 Shortcuts；新增
  `Dispatcher.Merge`（增量合并，不覆盖子组件回调）。
- `wg/ui/shortcut.go`：`ui.Shortcuts`/`ui.Actions` 包装组件（Build 子组件后
  把映射 Merge 到子根节点）。
- `wg/input/clipboard.go`：`Clipboard` 契约、`SetClipboard/DefaultClipboard`、
  `NewMemoryClipboard`（headless/测试）。
- `wg/host/clipboard_windows.go|_other.go`：CF_UNICODETEXT 读写（OpenClipboard
  重试、GMEM_MOVEABLE 写入、空文本清空）；`Container.Run` 注入
  `input.SetClipboard(host.NewClipboard())`。
- `wg/input/textinput.go`：
  - 重做栈：`Redo`，Undo⇄Redo 互推、新编辑清空 redo、64 上限；
  - 扩展选择锚 `anchor/focus`（`ExtendTo/ExtendCursor/ExtendWord/ExtendHome/
    ExtendEnd`，方向回折语义），全部编辑/组合/撤销路径同步锚点；
  - `Copy/Cut/Paste`（走剪贴板契约；单行过滤换行）；
  - `SelectWordAt`（CJK 连续非空白分词）/`SelectLineAt`（按 `\n`）；
  - `wordBoundary` 抽取，`TextKeyHandler` 复用。
- `wg/input/textkeys.go`：Shift+←/→/Home/End 扩选、Shift+Ctrl 按词扩选；
  Ctrl+C/X/V/Z/Y（Shift+Z 重做）；Ctrl+方向仍按词移动。
- `wg/widgets/input.go`：插入符列与滚动跟随改用 `FocusPosition()`——
  反向选择时插入符/IME 锚点画在焦点端（原先恒 `Selection.End` 会跳错端）。

### 单测

`go test ./wg/input ./wg/ui ./wg/host` 全绿：
`TestRedoStack`、`TestCopyCutPaste`、`TestPasteFiltersNewline`、
`TestSelectWordAndLine`、`TestExtendSelection`、`TestShiftExtendsSelection`、
`TestUndoRedoKeys`、`TestClipboardKeys`、`TestCtrlArrowStillWordMove`、
`TestSubtreeShortcutActions`、`TestLeafKeyBeatsShortcut`、
`TestAppShortcutFallback`、`TestIntentWithoutActionConsumed`、
`TestShortcutsWrapperMerges`、`TestClipboardRoundTrip`（非交互会话 skip）。

### 边界/待办（后续里程碑）

- 只读态与右键菜单 → M4（`Disabled` 已阻断编辑键；无 ReadOnly 字段）。
- 选区高亮/组合下划线渲染、单行选区交互 → M2。
- TextArea 虚拟化/滚动/跨行选择 → M3。
- 探针：`ime-backend-select` 的 covers 已扩到 clipboard/shortcut；提交轮
  需按 verify→门禁→close 收口。

### 收敛（同日）

- 删除未使用的 `TextEditor.undos` 字段；`procIsClipboardFormat` 正名为
  `procIsClipboardFormatAvailable`；`IntentAction` 注释与 `ui.Shortcuts`
  用法示例对齐实际类型名。无行为变化；build/vet/checkdeps/全量单测/交叉
  编译复跑全绿。

## M2 选区渲染接线 + 单行选区交互（2026-12-03，未提交）

- `text.Glyph.Cluster`：行内 rune 簇位（折行/合字取簇起点），供按 rune 区间
  取 x；`TestGlyphCluster`。
- `scene/paint.go:recordText`：消费 `TextSpec.SelStart/SelEnd/SelectionColor`
  （高亮录在文字前）与 `ComposingStart/ComposingEnd`（1px 下划线录在文字后）；
  行起点按 `Layout.Lines`×`Src` 并行对齐（折行无 `\n`、空行对应单个 `\n`）；
  `TestTextSelectionAndComposingPaint`（指令顺序/颜色/几何/空区间零填充）。
- 控件：Input 按下进拖选（捕获路径 Move→`ExtendTo`，方向回折跟焦点端）、
  双击选词（CJK 连续非空白）、三击选行、单击落点清选区；addon/count 结构
  不启用（`selEnabled`）；选区色 `Primary.WithAlpha(0x40)`（widgets 与
  canvas-editor）；`TestInputDragSelects`、`TestInputDoubleTripleClickSelect`。
- 探针：scroll-blit covers 增 `wg/scene/paint.go`。
- 任务：`input-editing-foundation` 已按流程 reopen（CLOSED→IMPLEMENTED），
  提交轮重新 verify→门禁→close。
- 边界：多行按行定位/跨行选区 → M3 TextArea；canvas-editor 交互沿用其自绘。
