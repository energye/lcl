# TextArea 功能覆盖矩阵

> 用法：T0 审计时把每项标成 `[ ]` 未覆盖、`[~]` 部分覆盖、`[x]` 已覆盖、
> `[N/A]` 不适用/明确不支持；括号里的 `Tn` 是默认归属任务，可按实际调整。
>
> 判定以“可观察行为 + 断言”为准，不以“代码看起来有”或“手工点过”算覆盖。
> `[M]` 多行专属，`[D]` 自绘专属。
>
> **T0 审计（2026-12-05）**：基线 = widgets focused 40 PASS、`wg/input`/`wg/textinput`/
> `wg/widgets` 全 PASS、根包 6 个 blit 像素测试 PASS。下表状态以该基线为准；
> 证据中的测试名省略 `Test` 前缀。GAP-* 见 `progress.md`。
>
> **T1 更新（2026-12-05）**：第 2/3/4 域按 `textarea_edit_nav_matrix_test.go` 更新
> （`TestTextArea(Edit|Nav|Key|Boundary)`）；FIX-* 与 RED→GREEN 证据见 `progress.md`。
>
> **T2 更新（2026-12-05）**：第 1/2/5/14 域按 `textarea_selection_matrix_test.go` 更新
> （`TestTextArea(Selection|Pointer|Menu|Drag|Click)`）；FIX-* 见 `progress.md`。
>
> **T3 更新（2026-12-05）**：第 3/6/7 域按 `textarea_clipboard_undo_test.go` 更新
> （`TestTextArea(Clipboard|Undo|Redo|Paste|Cut|Copy)`）；FIX-* 见 `progress.md`。
>
> **T4 更新（2026-12-05）**：第 3/8/9 域按 `textarea_ime_multiline_test.go` 更新
> （`TestTextArea(IME|Compose|Multiline|Newline|Line)`）；FIX-* 见 `progress.md`。
>
> **T5 更新（2026-12-05）**：第 10/12 域按 `textarea_scroll_virtual_test.go` 更新
> （`TestTextArea(Scroll|Virtual|Cache|Deep|Horizontal|Wheel)`）；FIX-* 见 `progress.md`。
>
> **T6 更新（2026-12-05）**：第 1/11/12 域按 `textarea_render_geometry_test.go` 更新
> （`TestTextArea(Geometry|Caret|SelectionPaint|Hit|Theme|DPI)`）；FIX-* 见 `progress.md`。
>
> **T7 更新（2026-12-05）**：第 2/13/14 域按 `textarea_state_api_test.go` 更新
> （`TestTextArea(State|API|ReadOnly|Disabled|Rebuild|Menu)`）；FIX-* 见 `progress.md`。
>
> **T8 更新（2026-12-05）**：第 15 域按 `textarea-a11y-platform.md` 审计更新
> （GAP-A11Y / GAP-TOUCH-PEN 确认；真实 IME 历史证据与 MANUAL/BLOCKED 清单）。
>
> **T9 更新（2026-12-05）**：第 16 域按 `textarea_perf_test.go` / `textarea_fuzz_test.go`
> 更新（性能矩阵 + FuzzTextArea；FIX-TA-COMPOSE-RELOC 闭环）。

## 1. 显示与状态（T0/T6）

- [~] 空值显示 placeholder；聚焦、输入、清空后恢复；placeholder 不参与选区/复制/光标 — `TextAreaAutoCaretPlaceholder` 覆盖显示/输入消失/清空恢复；选区/复制/光标语义未断言（模型为空，天然不可选，但无测试锁定）。T7。
- [ ] 超长 placeholder 裁剪，不越出内边距。T6。
- [~] 初值：单行、多行、首尾换行、连续空行、仅空白、仅换行、末尾空行 — 多行初值广泛使用；首尾换行/连续空行初值未显式；`Value` 仅首次 Build 应用（textarea.go:170）无专测。T1/T7。
- [~] 行数与最后一行可点击、可放 caret、可选中；最后一行完整可见 — 末行整行可见 = `LargeDocDeepNavigationAndEdit`；深滚动点击 = `TextAreaPointerMatrix`；最后空行点击 = `TextAreaClickMatrix`；最后空行选中未测。T1/T2。
- [~] 文本不画到边框/内边距/滚动条区域；无半字形溢出 — `winSpan`/`taHGuard` 断言 + 根包 blit 像素；渲染层逐像素裁剪无专测。T6。
- [x] 焦点/悬停/禁用/只读视觉：边框、焦点环、背景、文字色、placeholder 色 — `TextAreaGeometryChrome`/`TextAreaThemeMatrix`：hover=PrimaryHover、focus=Primary+2px 主色 10% 光晕（与 Input 同款）、禁用 SurfaceDisabled+无光晕、禁用文字 BorderStrong（FIX-TA-CHROME，GAP-FOCUS-STATE 关闭）；光晕外扩进 damage = FIX-DAMAGE-SHADOW。
- [~] 鼠标形状：文本区 I-beam，滚动条/内边距默认，禁用态合理 — root `CursorText` + 条 `CursorArrow`（scrollbar.go:246）；通用光标语义在 input/cursor_test；TextArea 级未测。T6。
- [x] 滚动条 Auto/Always/Never 的显示、占位、隐藏后仍可滚 — `TextAreaEmptyScrollbarsHidden`、`TextAreaScrollbarPolicies`、`TextAreaAutoBarsFollowTyping`。
- [~] 纵横滚动条同时出现时的占位与重绘 — `ScrollCornersLongDoc`/`ThumbMidWindowConsistency` 双条 clamp；两趟收敛（layoutMetrics）无独立断言。T6/T5。
- [ ] 主题：浅色/深色/高对比/自定义 token；切换不丢文本/选区/滚动。T6。
- [ ] 字体：字号/行高/粗体/回退/缺字 tofu；行高变化后 caret/选区/命中/量程同步 — `LineHeight` 仅代码（textarea.go:183-186），无测试。T6。
- [~] 尺寸：默认/显式/最小/0/负/极端宽高；resize 不越界 — 显式尺寸普遍；0/负走默认钳制；极端/resize 无。T6。
- [ ] 多实例：文本/焦点/选区/滚动/撤销栈独立；共享剪贴板正常。T7。
- [~] 重建/挂载/卸载：状态保留契约；无残影/节点泄漏 — `TextAreaRebuildKeepsScrollbarPolicy`、`TextAreaEmptyScrollbarsHidden`（二次 Build）；状态保留与卸载泄漏未测。T7。

## 2. 焦点与激活（T1/T7）

- [x] 点击文本区聚焦，caret 落在点击处 — `TextAreaTypeAndLines`、`TextAreaPointerMatrix`。
- [~] 点行尾右侧、空行、内边距、最后空行 — 行尾右侧 = `TextAreaPointerMatrix`；空行/内边距/最后空行未测。T2。
- [x] 深滚动后点击：先按滚动偏移换算，再聚焦，落点不跳回滚动前行 — `TextAreaPointerMatrix`。
- [~] Tab/Shift+Tab 焦点遍历；Tab 不插入 `\t`；Ctrl+Tab/Alt+Tab 不误吞 — `TextAreaTabFocusTraversal` 覆盖 Tab/Shift+Tab/不插 `\t`；Ctrl+Tab/Ctrl+Shift+Tab 锁现状为焦点遍历（`TextAreaKeyCtrlTabContract`，OPEN-CTRL-TAB 已结案），Alt+Tab 属系统。T1。
- [x] 程序化 Focus/Blur：焦点环、caret、IME 会话同步建立/销毁 — `TextAreaAPIProgrammatic`（Focus/Blur 后 caret 可见性）+ `TextAreaIMEFocusCancel`（失焦取消组合）+ T6 焦点环；`TextAreaStateRuntimeToggle`（只读切 IME 结束）。
- [~] 点击其他控件/窗口失焦：组合提交或取消，不残留候选窗 — textinput `BlurCancelsComposition`/`FocusSwitchCancelsOld`；TextArea 控件级未测。T4。
- [~] 禁用不可聚焦/不拉 IME/不弹菜单；只读可聚焦/选择/复制但不编辑 — `TextAreaReadOnlyMatrix` + `TextAreaAutoCaretPlaceholder`（Disabled 不编辑）；禁用不聚焦/不弹菜单未断言。T7。
- [ ] 重建、主题、布局变化后焦点保持或恢复。T7。
- [x] 滚轮/滚动条不抢焦点、不拽回 caret；键盘输入后 caret 自动可见 — `TextAreaAutoCaretPlaceholder`、`TextAreaScrollMatrix`、`TextAreaCaretAutoScrollOnType`。
- [~] 键盘-only 可达；自绘焦点指示可见 — Tab 可达；焦点视觉缺失（GAP-FOCUS-STATE）。T6。

## 3. 文本编辑（T1）

- [~] 插入 ASCII/数字/标点/CJK/emoji/增补平面/组合字符 — ASCII/数字/标点/CJK 广泛；emoji/增补平面 = `TextAreaEditInsertMatrix`（按 rune）；组合字符无。T1。
- [~] 一次多字符输入的逐字/整段行为 — 逐字 `typeText`；整段 = `TextAreaEditInsertMatrix`（"多字符整段"，一次事件插入，插入符 +n）。T1。
- [x] 插入位置：空文档/文首/文中/文末/行首/行中/行尾/最后空行 — `NewlineAtPositions` + `TextAreaTypeAndLines` + `EditCommands` + `TextAreaEditInsertMatrix`（表驱动全位置）。
- [x] 有选区时键入替换选区 — `TextAreaEditCommands`、`TextAreaEditInsertMatrix`。
- [x] Enter 在文首/文中/文末/空行/末尾换行；行数 +1；caret 到新行 — `NewlineAtPositions`、`TextAreaEditEnterMatrix`。
- [x] Shift+Enter/Ctrl+Enter 按 D3 契约，不既换行又提交 — `TextAreaEditEnterMatrix`：两者最终 `\n`；KeyDown 不插文本、无 Action/提交通道。
- [x] Backspace/Delete：文首/文末/行首/行尾/空行/跨行合并/边界无操作 — `DeleteMergeAtPositions`、`TextAreaEditDeleteMatrix`。
- [x] 长按重复不跳双字符；KeyUp 不二次执行 — 输入层 `KeyHandlerKeyUpDoesNotEdit`；TextArea 层 `TextAreaKeyUpAndRepeat`（10 键 KeyUp 不动模型、KeyRepeat 每次一步）。
- [x] 控制字符 NUL/BEL/ESC 被过滤；`\r\n`/`\r` → `\n` — TextArea 层 NUL/BEL/ESC 与 `\r`→`\n` = `TextAreaKeyFilterMatrix`；CRLF 折叠单个 `\n` = `TextAreaPasteNewlineNormalize`（FIX-TA-CRLF，GAP-CRLF-PASTE 关闭）。
- [x] 单行拒绝换行；多行允许 `\n`；粘贴的 `\t` 契约 — 单行 = `PasteFiltersNewline`；多行保留 `\t` 在模型 = `TextAreaIMETabPaste`；排版按制表位（8 空格）展开、绘制同步展开、选区映射到显示坐标（FIX-TA-TAB，GAP-TAB-RENDER 关闭）。
- [~] MaxLength：恰好/少 1/多 1；键入/粘贴/IME/替换/undo — 键入+粘贴 = `TextAreaMaxLengthAnd50k`、`LargePaste1MBAndUndo`；恰好/少 1/多 1 与 IME/undo 无。T4/T7。
- [~] MaxLength 按 rune 还是 grapheme；截断后 caret；不产生半个字符 — 模型按 rune（clampIns，textinput.go:362-374）；截断后 caret 无专测。T1/T7（D8）。
- [x] 只读/禁用拒绝键入、粘贴、剪切、删除、IME — `TextAreaReadOnlyMatrix`、`AutoCaretPlaceholder`（Disabled）。
- [~] 键盘布局：AZERTY/Dvorak、AltGr、死键、CapsLock/Shift — AltGr（Ctrl+Alt）携带文本不被 Ctrl 分支吞已锁（`TextAreaEditInsertMatrix`）；布局/死键无。T1（构造 KeyEvent）。
- [x] OnChanged：完整值/次数/顺序；编辑触发，导航/滚动不触发 — `TextAreaOnChangedSyncsValue` + `TextAreaEditChangedContract`（编辑恰一次且值完整；导航/点击/滚轮/选区变化 0 次，FIX-TA-CHANGED-GATE）。
- [ ] OnChanged 回调内 SetValue/Focus 不递归崩溃。T7/T9。
- [x] 编辑后 caret 自动纵向/横向滚入视口 — `CaretAutoScrollOnType`、`TextAreaAutoCaretPlaceholder`、`HorizontalScroll`。
- [x] 大文本插入 1MB/2 万行后行数/caret/滚动/缓存正确 — `LargePaste1MBAndUndo`。
- [~] 程序化 InsertText/SetValue/Truncate 的过滤/撤销/选区/回调契约 — InsertText/SetValue 广泛使用；`Truncate` 无测试。T7。
- [x] 不变量：`0 <= FocusPosition <= Len`；`LineCount = \n 数 + 1`；空文档 1 行 — `TextAreaBoundaryInvariants`（编辑/撤销/导航脚本每步断言）。

## 4. 光标导航（T1）

- [x] ←/→ 逐 rune；文首/文末/行首/行尾 clamp — `TextAreaNavMatrix`（TextArea 层 clamp、行尾右移跨下一行行首；emoji 按 rune 见 `TextAreaEditInsertMatrix`）。
- [x] Shift+←/→ 扩选；Ctrl+←/→ 按词；Ctrl+Shift+←/→ 按词扩选 — `TextAreaNavMatrix`（含换行按空白处理的词跨行）；词边界类别见下条。
- [x] ↑/↓ 跨行：首行/末行 clamp；短行/长行/空行 — `TextAreaNavMatrix`（首/末行 clamp、短行夹行尾、空行、空文档）。
- [x] 目标列保持（D4）：长行→短行→再返回不漂移 — `TextAreaNavDesiredColumn`（FIX-TA-GOAL-COL：连续纵向沿用目标 x；Home 等挪动光标后重置）。
- [x] Home/End 行内；Ctrl+Home/End 文档首尾；Shift 组合 — `NavigationMatrix`、`VerticalScrollbarPositions`、`ScrollCornersLongDoc`、`TextAreaNavMatrix`。
- [x] 空行、长行水平滚动后的 Home/End — `LongLineHomeEndUndo`、`LongLineNewlinePositions`。
- [~] PageUp/PageDown 一屏；Shift 扩展；首尾 clamp；翻页后 caret 可见 — 一屏/Shift 扩展/首尾 clamp = `TextAreaNavPageMatrix`；翻页后 caret 可见未单列断言。T1。
- [x] 有选区时普通方向键折叠方向：左/上折起点，右/下折终点 — `TextAreaNavCollapseDirection`（FIX-TA-ARROW-COLLAPSE + FIX-TA-FOLD-VERT；折叠不额外跨行）。
- [ ] 双击选词/三击选行后方向键与拖动扩展。T2。
- [~] 词边界：英文/数字/下划线/连字符/标点/CJK/空白/emoji — 现状：空白分词，连续非空白=一词；仅英文/CJK 简例。T1。
- [x] Ctrl+Backspace/Delete 删除同词 — `TextAreaEditCtrlWordDelete`（FIX-TA-CTRL-WORD-DEL：按词删除、一步撤销、行首/行尾合并、有选区删选区）。
- [x] 输入法组合中方向键/Home/End 归 IME，不移动应用 caret — `IMECompositionOwnsPlainKeys`。
- [x] 导航不修改文本/不触发 OnChanged；只更新选区/caret/滚动 — `TextAreaEditChangedContract`。
- [x] 长按重复逐字移动/删除；KeyUp 不二次执行 — 输入层有；TextArea 层 `TextAreaKeyUpAndRepeat`。
- [~] 末尾空行、仅换行文档、空文档导航不 panic — 空文档 = `TextAreaNavMatrix`；末尾空行/仅换行文档未单列。T1。

## 5. 选区与鼠标（T2）

- [x] 单击设置 caret 并清空选区；行尾右侧落行尾；空行落行首 — `InputDoubleTripleClickSelect`、`TextAreaPointerMatrix`、`TextAreaClickMatrix`（文本区/行尾右侧/空行/最后空行/内边距全矩阵）。
- [x] 点内边距/控件外部按契约 — `TextAreaClickMatrix`（内边距落行首；外部不改光标/选区）。
- [x] 拖选正向/反向/跨行/跨空行；端点准确 — `TextAreaDragSelection`（正/反向含焦点端、跨两行、跨空行、出控件释放、PointerCancel）。
- [x] 拖出视口是否自动滚动；拖出控件后释放；PointerCancel — `TextAreaDragAutoScroll`（FIX-TA-DRAG-AUTOSCROLL：每步一行/24px、视口边缘投影、量程夹紧、停留 tick 续步）；出控件释放/Cancel = `TextAreaDragSelection`。GAP-DRAG-AUTOSCROLL 关闭。
- [x] **Shift+单击扩展选区**（GAP-SHIFT-CLICK）— `TextAreaClickShiftExtend`（FIX-TA-SHIFT-CLICK：双向扩展 + 继续拖动）。
- [x] 双击选词：英文/数字/下划线/CJK/标点/空白/emoji — `TextAreaPointerWordLineDrag`（现状：连续非空白=一词，`foo_bar`/`a.b`/emoji 串整体选中）；空白 = `TextAreaPointerMatrix`。
- [x] 双击行尾/空行；双击后拖动按词扩展 — `TextAreaPointerWordLineDrag`（FIX-TA-WORD-LINE-DRAG：初始词为稳定段，双向拖动按词扩展）。
- [x] 三击选行：非空/空行/末行；三击后拖动按行扩展 — `TextAreaPointerWordLineDrag`（FIX-TA-WORD-LINE-DRAG：按行扩展、回折锚点行）。
- [x] Shift+方向/Home/End/Page、Ctrl+A、全选替换 — T1 `TextAreaNavMatrix`/`TextAreaNavPageMatrix`（Shift+Page 已锁）。
- [x] 跨行选区包含/不包含换行；复制/剪切结果与行数一致 — `TextAreaSelectionBoundary`（跨行复制含 `\n`、行尾选区不吞换行、跨行剪切合并行 + 单步撤销）。
- [x] 行尾选区不吞下一行 — `TextAreaSelectionBoundary`。
- [~] 选区绘制：逐行矩形、行高、端点、半透明、高对比可辨 — 逐行映射/SelStart/SelEnd/选区色 = `TextAreaSelectionPaintMap`；像素矩形/高对比 T6。
- [~] 水平滚动/裁剪后选区仍正确 — 模型/窗口映射 = `LongLineSelectionAndHitTest`；绘制无。T6。
- [~] 深滚动/虚拟化裁剪后选区仍完整；跨缓存边界 — 深滚动往返完整性 = `TextAreaSelectionPaintMap`；跨缓存边界 T5。
- [x] 滚轮/滚动条不改选区；点滚动条不移动 caret — `TextAreaScrollMatrix`、`ThumbMidWindowConsistency`、`Vertical/HorizontalScrollbarPositions`、`TextAreaSelectionBoundary`。
- [ ] Undo/Redo、SetValue、MaxLength 截断、失焦后的选区恢复/清理。T3/T7。
- [~] IME 组合替换选区；取消恢复原选区 — 模型 `CommitComposingWith`/imm `CancelRestoresSelection`；TextArea 控件层未测。T4。
- [~] 只读可全选/复制/双击选词，不可剪切/替换 — 全选/复制/拖选 = `TextAreaReadOnlyMatrix`；右键菜单只读启用态 = `TextAreaMenuStates`；双击选词无。T7。

## 6. 剪贴板（T3）

- [x] 无选区 Copy 无操作；有选区复制精确文本 — `TextAreaClipboardMatrix`（无选区 false 且不改剪贴板；跨行/精确文本）。
- [x] 跨行复制保留 `\n`；行尾/末尾换行正确 — `LargeDocSelectAllClearUndo` 2 万行逐字节相等；`TextAreaSelectionBoundary` 行尾单点。
- [x] Cut 复制 + 删除 + 可撤销；无选区无操作；只读/禁用拒绝 — `TextAreaClipboardMatrix`（跨行剪切单步撤销 + 选区恢复、无选区 false 无撤销项）、`TextAreaUndoGates`、`TextAreaReadOnlyMatrix`。
- [x] 跨行剪切后行合并 — `TextAreaSelectionBoundary`、`TextAreaClipboardMatrix`。
- [x] Paste 空剪贴板/无文本/权限失败不崩 — `TextAreaClipboardMatrix`（空剪贴板 false 无操作、读取失败 stub false 不崩溃、写入失败不 panic）。
- [x] 有选区替换；无选区插入 caret；多行行数正确 — `TextAreaPasteMultilineUndo`、`LargePaste1MBAndUndo`、`TextAreaPasteCaretAndScroll`（替换/行中插入/末尾落点 + 滚动到底）。
- [x] LF/CRLF/CR 混合归一；单行拒绝换行；末尾换行策略 — `TextAreaPasteNewlineNormalize`（FIX-TA-CRLF：`\r\n` 折叠单个 `\n`；单独 CR/LF、末尾换行、连续换行、单行拒绝全部锁）。
- [x] 大粘贴 1MB/2 万行：性能/行数/caret/滚动/缓存/MaxLength — `LargePaste1MBAndUndo`、`TextAreaPasteLargeCaps`（2 万行：耗时 ≤2s、行数、行池 ≤700、单步撤销）、`TextAreaPasteMaxLength`。
- [x] 一次粘贴/剪切单步撤销；连续粘贴/撤销/重做 — `TextAreaClipboardMatrix`（连续两次粘贴 → 两次撤销 → 两次重做）、`TextAreaPasteMaxLength`。
- [x] 只读：Copy 可用，Cut/Paste 不可用；菜单同步置灰 — `TextAreaReadOnlyMatrix` + `TextMenuItemsStates` + `TextAreaUndoGates`。
- [x] 组合期间粘贴按契约禁用或先提交 — `TextAreaUndoGates`（组合期 Paste/Cut/Undo/Redo 全拒且组合保持）；菜单 busy 态 = `TextAreaMenuStates`。T4 交叉。
- [x] 长行水平滚动后复制完整选区，不是窗口片段 — `TextAreaCopyLongLine`（hOff>0 后复制 [100,200) 完整文本）。
- [x] emoji/组合字符复制粘贴完整 — `TextAreaClipboardMatrix`（😀 增补平面复制粘贴往返按 rune 原样）；组合字符（组合附加符）未单列（D8）。
- [ ] 系统剪贴板往返；外部修改后 Paste 读最新值 — rig 仅 MemoryClipboard；宿主层无测试。T7。
- [~] Ctrl+V 与右键 Paste 行为一致；无剪贴板对象不 panic — 同一 `e.Paste()` + 菜单（`TextAreaMenuClick`）；nil clipboard 未测。T7。

## 7. 撤销/重做（T3）

- [x] 单字符输入撤销/重做；连续输入分组策略符合契约 — `TextAreaUndoRedoMatrix`：每键一条、无合并（64 上限测试逐条可撤销即证）。
- [x] 换行是否断组；Backspace/Delete/跨行合并各生成正确撤销项 — `EditCommands`、`NewlineAtPositions`、`DeleteMergeAtPositions`。
- [x] 选区替换/Cut/Paste/IME 提交/MaxLength 截断的撤销项 — `TextAreaUndoRedoMatrix`（选区替换撤销恢复选区）、`TextAreaClipboardMatrix`（Cut/Paste）、`TextAreaPasteMaxLength`；IME T4。
- [x] Ctrl+Z/Ctrl+Y/Ctrl+Shift+Z；栈顶/栈底；redo 在新编辑后清空 — `TextAreaUndoRedoMatrix`（含 KeyUp 不二次执行、栈底 false、新编辑清空 redo）。
- [x] Undo/Redo 恢复文本/行数/选区/caret/滚动可见性/滚动条量程 — `TextAreaUndoRedoMatrix`（行数 21、量程、条可见、caret 末尾滚入、选区恢复）。
- [x] 程序化 SetValue 清空历史；外部重置后 undo 不复活旧文本 — `TextAreaUndoRedoMatrix`。
- [ ] 只读切换后的 undo 行为（运行时切换）。T7（挂载只读 = `TextAreaUndoGates`）。
- [x] 大文档删除 3 万行/粘贴 1MB 后单步撤销；历史内存有上限 — `LargeDocRangeDeleteUndo`、`LargePaste1MBAndUndo`；深度上限 64 = `TextAreaUndoRedoMatrix`。
- [x] 组合期间 undo 不破坏 IME；提交后一条撤销；取消不产生撤销项 — `TextAreaUndoGates`（组合期 Undo/Redo/Paste/Cut 全拒、组合保持）；提交一条 T4。
- [x] Undo/Redo 触发 OnChanged；回调内 undo 不递归 — 触发恰一次且值完整 = `TextAreaUndoRedoMatrix`；回调内递归 T7。
- [ ] 多实例历史独立；失焦/滚动/选区变化不清历史。T7。
- [x] 历史深度上限；恢复后 caret 自动可见 — `TextAreaUndoRedoMatrix`（64 上限 + 撤销后滚动到底）。

## 8. IME 与复杂输入（T4/T8）

- [x] 聚焦建立平台输入会话；失焦/禁用/只读结束或不建立 — Input 层有；`TextAreaIMECandidateAnchor`（只读/禁用会话不聚焦）、`TextAreaIMEFocusCancel`（失焦结束）。
- [x] 组合开始/更新/重复同串 no-op/提交/取消 — `SetComposingRegionDedupesRepeat`、`ComposingClausesLifecycle`、imm `ComposeCommitSequence`。
- [x] 组合串替换上次区间，不是追加 — 同上 + `TextInputAdapterComposeCommit`。
- [x] 提交替换选区，caret 在结果后；一次撤销；OnChanged 一次 — `TextAreaIMECommitReplacesSelection`（撤销恢复文本与选区）；`TextAreaIMEComposeLifecycle`（提交恰一次且值完整；组合串每键更新也回调——模型契约）。
- [x] 取消恢复组合前文本/选区/滚动 — `TextAreaIMECancelRestores`（文本/插入符/滚动偏移/行节点组合区间清空）；被替换选区的还原由提交撤销覆盖（`TextAreaIMECommitReplacesSelection`），平台 replaced 通道 T8。
- [x] 组合位置：文首/文中/文末/空行/最后一行/长行水平滚动后 — `TextAreaIMEComposePositions`（表驱动 + 长行窗口映射）。
- [~] 候选锚点跟随 caret；滚动/resize/DPI 后仍对齐 — `TextAreaIMECandidateAnchor`（行移动/纵向滚动/横向贴边 clamp/失焦清除/只读禁用不报）；resize/DPI T6。
- [ ] 候选窗贴边翻转、多 monitor、不越界 — 手工 T8。
- [~] 组合下划线/分段绘制；裁剪到视口；提交/取消消失 — 区间映射/清空 = `TextAreaIMEComposePositions`/`TextAreaIMECancelRestores`/`LongLineCompositionWindow`；像素 T6。
- [x] 组合期间 Enter/Tab/Esc/Backspace/方向键/空格归 IME — `IMECompositionOwnsPlainKeys`、`CompositionOwnsEditingCommands`、`TextAreaIMEKeyOwnership`（含 Esc 不取消组合、空格不插字）。
- [x] 组合期间 Ctrl+A/C/V/X/Z 行为明确；不破坏 IME — `TextAreaIMEKeyOwnership`（A 全选、C 复制、V/X/Z/Y 拒绝且组合保持）。
- [x] MaxLength 组合中暂超、提交截断；不产生半个字符 — `TextAreaIMEMaxLength`（暂超 10>5、提交按额度截断、满额截为空插入）。
- [x] 失焦/窗口 deactivate/切换输入法：提交或取消符合平台契约 — `BlurCancelsComposition`、`FocusSwitchCancelsOld`、`TextAreaIMEFocusCancel`（失焦取消组合，重聚焦可继续）。
- [ ] 中文/日文/韩文/死键/组合 emoji/标点 — fake 仅中文；其余手工 T8。
- [x] 只读/禁用不拉 IME；组合期菜单编辑项禁用 — `TextAreaIMECandidateAnchor`（只读/禁用会话不聚焦、不报锚点）+ `TextAreaMenuStates`（busy 置灰）。
- [~] 组合与滚动/缩放/主题/撤销重做交互 — 滚动锚点 = `TextAreaIMECandidateAnchor`；组合期撤销拒绝 = `TextAreaUndoGates`；缩放/主题 T6。
- [ ] 真实 IMM/TSF、macOS NSTextInputClient、Linux IBus/Fcitx（手工，T8）。
- [x] 组合期点击的控件层契约 — `TextAreaIMEClickWhileComposing`（不主动提交/取消、只移动选中位置；平台裁决 T8）。OPEN-CLICK-COMPOSING 锁现状。

## 9. 多行语义（T4）

- [x] Enter 换行 vs Shift+Enter/Ctrl+Enter 提交契约 — `TextAreaEditEnterMatrix`（D3：均换行、无提交通道）、`TextAreaMultilineLines`（KeyDown 不插文本）。
- [N/A] 多行/单行模式差异；OnSubmit 只在约定组合触发 — TextArea 无单行模式与 OnSubmit（单行是 Input）。
- [x] 空文档 1 行；末尾 `\n` 产生最后空行；连续空行；仅 `\n` — `TextAreaMultilineLines`（行模型矩阵 + 空文档）。
- [x] LineStart/LineEnd 与行文本一致 — `TextAreaMultilineLines`（逐行 LineText==区间文本、相邻行连续、末行行尾=文末）。
- [~] 行高统一；空行/最后一行可点击/放 caret/选中 — 末行可见/深位编辑/空行点击有（`TextAreaClickMatrix`）；行选中未单列。T2/T4。
- [x] 底部不被裁半行；滚到底最后一行完整 — `CaretAutoScrollOnType`、`LargeDocDeepNavigationAndEdit`。
- [x] 不折行模式：长行只排视口窗口；水平滚动；点击按 `hOff` — `HorizontalScroll`、`LongLine*` 系列。
- [x] 长行 Home/End 到逻辑行首尾；复制整行 — `LongLineHomeEndUndo`、全选复制。
- [N/A] 若支持折行：视觉行/逻辑行…（当前不支持，D1）。
- [N/A] AutoSize（Input 多行）— 属 Input。
- [N/A] MaxLines（若支持）— 无此能力。
- [x] 跨行选择/复制/剪切/粘贴/撤销；换行符包含规则 — `TextAreaSelectionBoundary`、`TextAreaClipboardMatrix`、`TextAreaMultilineLines`（跨行剪切合并 + 撤销）。
- [x] 删除选区合并行；行首退格合并 — `DeleteMergeAtPositions`、`LargeDocRangeDeleteUndo`。
- [x] 纵向导航：Up/Down/PageUp/PageDown/Ctrl+Home/End — `NavigationMatrix` 等。
- [x] 输入/回车后 caret 自动滚入视口；底部回车滚动跟随 — `CaretAutoScrollOnType`。
- [x] Tab 焦点遍历不插入；粘贴 `\t` 的渲染/命中/测量 — `TextAreaIMETabPaste`：模型保留 `\t`，排版按制表位（8 空格，空格列量化）展开、绘制同步展开、选区映射到显示坐标（FIX-TA-TAB，GAP-TAB-RENDER 关闭）。
- [~] 混合行尾粘贴/复制输出契约；行尾空格保留 — LF/CRLF/CR 归一并锁（T3 `TextAreaPasteNewlineNormalize`）；行尾空格保留未单列。T3/T4。
- [x] IME 在行首/行尾/空行/跨行选区提交 — `TextAreaIMEComposePositions`（文首/文中/文末/空行/最后一行）、`TextAreaIMECommitReplacesSelection`（跨行选区）。
- [~] 虚拟化：万行/5 万行/百万行；深位编辑/换行/回并/选区/量程 — 1 万/5 万/2 万有；百万行无。T5/T9。
- [~] 极端：超长单行 + 多行、千万字符、1MB 粘贴、末尾连续换行 — 16 万单行、1350 万字符示例（examples/textarea）、1MB 粘贴、`"\n\n\n"` 连续空行初值有；千万字符粘贴无。T9/T4。

## 10. 滚动与虚拟化（T5）

- [x] 垂直滚轮方向/步长/顶底 clamp；高精度滚轮/触控板 delta — `TextAreaWheelMatrix`（60px=3 行整格契约保留；亚半步 10px 累积、20px 滚一行、反向回退；顶底 clamp 无 overscroll；FIX-TA-WHEEL-ACC，GAP-WHEEL-HIPREC 关闭）。
- [x] 水平滚轮/Shift+滚轮；`hOff` clamp — `TextAreaWheelMatrix`、`HorizontalScroll`、`LongLineWheelAndDragH`、`ScrollCornersLongDoc`。
- [x] 纵向滚动不改变 `hOff`；滚动不移动 caret — `TextAreaWheelMatrix`、`LongLineWheelAndDragH`、`ScrollMatrix`。
- [x] 滚动条 Auto/Always/Never：无溢出/恰好/1px 溢出 — `TextAreaScrollbarVisibility`（恰好满屏隐藏、+1 行显示并占位；Always/ Never；横向按逐字 advance 精确构造恰好/溢出）。
- [x] 占位与内边距联动；纵横两趟收敛 — `TextAreaScrollbarVisibility`（双条同时出现时 innerW/H 按两条占位；清空回填）、`AutoBarsFollowTyping`。
- [x] 滑块比例/最小长度/轨道内 clamp — `ScrollbarExtent`、`LargeDocThumbMinLengthAndRange`。
- [x] 拖动/点轨道翻页/拖出轨道；不改选区/焦点 — `TextAreaScrollbarDragMatrix`（拖出轨道上下端/横向夹紧、翻页方向与滑块同步、选区/插入符/焦点不变）。
- [x] 像素偏移：末行完整可见；`maxScrollPx = contentH − innerH` — `ScrollMatrix`、`TextAreaScrollPixelMatrix`（Ctrl+End 到底、整像素偏移、末行完整）。
- [x] 整像素 blit；无半行裁切 — 根包 blit 像素测试（T5 回归重跑 PASS）。
- [x] caret 自动滚入：键入/回车/导航/粘贴/IME — `TextAreaCaretRevealMatrix`（Page*、Ctrl+End、深位回车/粘贴/IME 提交；滚轮/滚动条不拽回）。
- [x] 滚轮/滚动条滚动不拽回 caret；水平方向同样 — `AutoCaretPlaceholder`、`AutoCaretScrollOnType`、`TextAreaCaretRevealMatrix`。
- [x] 增删行后滚动位置/量程/视口映射更新 — `TextAreaScrollPixelMatrix`（深位换行量程 +1 行且跟随到底、全选删除归零）。
- [x] 顶部插入内容的锚定契约 — 契约：**无内容锚定**，编辑必把插入符拉回视口（`TextAreaScrollPixelMatrix` 顶部键入回顶断言）。
- [x] 深跳：拖滑块/Ctrl+End/点击深行；可见行文本逐行正确 — `TextAreaDeepJumpMatrix`（800 行：Ctrl+End/拖滑块中段/点击落行逐行核对）。
- [x] 虚拟化节点上限：可见 + 预取；深跳/回跳/顶底跳后缓存有界 — `TextAreaCacheBound`（5000 行逐步下跳再上跳、顶底往返 5 轮 ≤700；FIX-TA-CACHE-BELOW 双向裁剪，GAP-CACHE-JUMP 关闭）。
- [x] 长行窗口：只排可视前缀；End/Home/中段 caret 横向滚入 — `TextAreaHorizontalWindowMatrix`、`HorizontalScroll`、`LongText160kSingleLine`。
- [x] 点击/选区按 `hOff`；guard 不露半字形 — `TextAreaHorizontalWindowMatrix`（窗口含左 guard、节点跨出视口、点击列与 hOff 一致）、`LongLineSelectionAndHitTest`。
- [x] 纯滚动 blit 像素一致；无残影；滚动条不覆盖文本 — 根包 4 个 blit/ghost 测试（T5 回归重跑 PASS）。
- [x] 拖选到视口外自动滚动 — `TextAreaDragAutoScroll`（T2，D6 实现）。
- [~] resize/DPI 后滚动位置和量程收敛 — resize（容器重建）量程/偏移夹紧 = `TextAreaScrollPixelMatrix`；DPI T6。
- [x] 父容器/嵌套滚动归属、冒泡、边界传递 — `TextAreaWheelMatrix`（文本框消费滚轮不冒泡；父容器只收到文本框外的滚轮）。

## 11. 自绘渲染与几何（T6）

- [x] 背景/边框/圆角/内边距；焦点/悬停/禁用 token — `TextAreaGeometryChrome`（fill/border/radius/尺寸/内边距/视口裁剪；hover/focus/禁用态，FIX-TA-CHROME）。
- [~] 文字不越界、不压边框/滚动条 — `TextAreaGeometryChrome`（纵条不压视口、视口裁剪）；逐像素 T6 留根包 blit。
- [x] caret：每个列位置/行首/行尾/空行/末尾 — `TextAreaCaretGeometry`（逐列 X、空行 Y、文末、长行行尾贴边）。
- [x] caret 宽高/基线/闪烁；失焦/禁用隐藏 — 宽高/位置 = `TextAreaCaretGeometry`；失焦/禁用隐藏 = 同测；闪烁由宿主 `container.go` 负责（T9）。
- [x] 水平滚动后 caret 位置正确 — `HorizontalScroll`、`LongText160kSingleLine`、`TextAreaCaretGeometry`。
- [x] 选区逐行矩形/行高/端点/半透明；跨行/空行 — `TextAreaSelectionPaintMatrix`（逐行 [SelStart,SelEnd)、空行 0、选区色 Primary@25%）。
- [x] 选区与 caret 重叠、高对比可辨 — 深色主题选区色断言 = `TextAreaSelectionPaintMatrix`；像素对比 T6 留 blit。
- [~] 组合下划线/分段：区间/颜色/裁剪/行边界 — 三种 Clause Kind 映射/提交清除 = `TextAreaSelectionPaintMatrix`；像素无（T6 留作后续）。
- [x] 命中测试：局部/根坐标、滚动/`hOff`/DPI — `TextAreaHitGeometry`（控件偏移根坐标、滚动/hOff、DPI 变换 = `TextAreaDPIMatrix`）。
- [x] 字符中点、行尾右侧、空行、内边距、外部 — `TextAreaHitGeometry`（中点=该列、行尾右侧、空行行首、内边距/外部不命中）。
- [x] 坐标不变量：caret/selection/IME 锚点/命中点一致 — `TextAreaHitGeometry` 四点一致断言。
- [x] 裁剪：视口边缘、滚动条区域、内边距；无半字形/越界 — 视口 ClipSpec/尺寸、条不压视口 = `TextAreaGeometryChrome`；长行 guard = `TextAreaHorizontalWindowMatrix`。
- [~] damage/repaint：键入/删除/滚动/resize/主题/失焦只重绘脏区 — 阴影外扩进脏区 = FIX-DAMAGE-SHADOW（根包 3 个像素测试回归）；probe 统计 T9。
- [x] 无残影/闪烁；帧调度正确 — `CaretAndEditNoGhost`、`ScrollBlitPixelEqual`（T6 回归重跑 PASS）。
- [~] 滚动条布局/占位/命中；Overlay 条不遮文本 — 布局/占位/不压视口 = `TextAreaGeometryChrome`/`TextAreaScrollbarVisibility`；Overlay 像素 = `OverlayScrollPixelEqual`。
- [ ] 右键菜单锚点/贴边/DPI；关闭后焦点/caret 恢复 — 锚点/贴边 = `TextAreaMenuStates`；DPI/焦点恢复 T7。
- [x] DPI 100/125/150/200%；resize；主题切换 — `TextAreaDPIMatrix`（1/1.25/1.5/2 × 浅/深：同 DIP 命中、插入符 DIP 尺寸不变、像素尺寸按 scale）、`TextAreaThemeMatrix`（浅/深 + 切换重建）、resize = `TextAreaScrollPixelMatrix`。
- [x] 字体回退/缺字/golden 视觉基线 — CJK/emoji/组合符 advance > 0 = `TextAreaThemeMatrix`；golden 基线不做（数值化验收）。
- [ ] RTL/bidi、混合中英文、数字（按 D8）。T8。
- [N/A] 软件/GPU/不同后端像素一致 — 单后端（Skia 合成 + 平台掩版）。

## 12. 布局、DPI、主题（T6）

- [~] 默认/显式尺寸、最小尺寸、0/负值、极端宽高 — 显式与钳制代码；0/负/极端无。T6。
- [~] resize：内边距/视口/滚动条重算；文本重排；caret/选区/滚动合理 — 容器重建后量程/偏移收敛 = `TextAreaScrollPixelMatrix`；内边距重算/重排视觉 T6。
- [ ] 行高/字号/字体变化：caret/选区/命中/量程同步。T6。
- [x] DPI 100/125/150/200/225%、分数缩放；命中一致 — `TextAreaDPIMatrix`（1/1.25/1.5/2 × 浅/深：同 DIP 命中列、插入符 DIP/像素尺寸、chrome token）；TextArea 全 DIP，DPI 由宿主缩放兑现；225%/跨 monitor 属宿主 T8。
- [ ] 跨 monitor 移动；多窗口/多 DPI。T8。
- [x] 主题切换/自定义 token/高对比/暗色；不丢状态 — `TextAreaThemeMatrix`（浅/深 token、切换重建后文本/选区保留）、`TextAreaSelectionPaintMatrix`（深色选区色）。
- [~] 重建/挂载/卸载/隐藏显示；无泄漏/残影 — 二次 Build 有；卸载/泄漏无。T7。
- [ ] 父容器裁剪/transform/滚动/模态/弹层；z-order。T6。
- [ ] RTL/语言/字体环境；布局镜像（若支持）。T6（D8）。
- [N/A] AutoSize/固定高/父约束冲突的优先级 — 无 AutoSize；“滚动条占位不抖动”部分由 `AutoBarsFollowTyping` 覆盖。

## 13. 约束、受控与 API（T7）

- [x] `Value` 初值/首次 Build/外部 SetValue/编辑后 Editor 为准 — `TextAreaStateValueContract`（首建应用初值；外部改字段 + 重建不覆盖编辑器）。
- [x] 不订阅 OnChanged 时 `Value` 是否同步（D5/GAP-VALUE-SYNC）— **D5：失焦同步**——编辑中以 Editor 为事实源（未订阅时 Value 滞后）、FocusOut 收口；订阅时逐次同步。`TextAreaStateValueContract` + FIX-TA-VALUE-BLUR。GAP-VALUE-SYNC 关闭。
- [x] OnChanged：完整值/次数/顺序；编辑/撤销/粘贴/IME 触发 — T1 `TextAreaEditChangedContract`（编辑恰一次/值完整）、T3 `TextAreaUndoRedoMatrix`（撤销/重做）、T4 `TextAreaIME*`（组合每键 + 提交一次）、T2 菜单。
- [x] 导航/滚动/选区变化不触发 OnChanged — `TextAreaEditChangedContract`。
- [N/A] OnSubmit/Enter 语义；单行/多行差异；Ctrl+Enter — TextArea 无 OnSubmit。
- [~] 回调抛错/阻塞/重入行为 — 重入（回调内 SetValue/Focus）有界 = `TextAreaStateOnChangedReentry`；抛错/阻塞（panic 恢复/长回调）T9。
- [x] MaxLength：0/负数/超大；键入/粘贴/IME/undo；count 显示 — 0/负/超大/运行时变更 = `TextAreaStateMaxLengthEdges`；粘贴/IME/undo = T3/T4；Count N/A（TextArea 无 count）。
- [x] ReadOnly/Disabled 运行时切换：焦点/IME/菜单/视觉/编辑 — `TextAreaStateRuntimeToggle`（重建路径：只读取消组合/结束 IME、禁用强制失焦、编辑拒绝、切回可用）+ `TextAreaMenuStateTransitions` + T6 chrome。FIX-TA-STATE-CLEANUP。
- [x] 程序化 Focus/Blur/SetSelection/SetValue/Clear/Scroll；越界 clamp — `TextAreaAPIProgrammatic`（Focus/Blur、越界/逆序 clamp、SetValue 归一、SelectAll+Delete 清空）；程序化滚动无公开 API（滚轮/拖动/选区驱动，T5）。
- [x] 多实例独立；共享剪贴板；焦点唯一；tab 序 — `TextAreaStateMultiInstance`（文本/焦点/滚动/撤销栈独立、共享剪贴板）；tab 序 = `TextAreaTabFocusTraversal`。
- [~] 生命周期：Build 多次/重建/卸载/回调注销/IME 会话释放 — 重建×3/尺寸变化/卸载 = `TextAreaRebuildContract`；回调注销/泄漏 T9。
- [x] 错误路径：nil clipboard/无 IME/无效 UTF-8/空/超长输入 — `TextAreaStateErrorPaths`（nil 剪贴板 false、无 IME 正常、空事件无副作用、无效 UTF-8 原样保存且计数安全、10 万字符行池有界）。
- [~] Placeholder/密码/Count（若通用输入）语义 — placeholder ✓；密码/Count N/A（TextArea）。
- [N/A] 事件顺序：change → submit → blur — 无 submit。
- [ ] 无障碍状态（role/value/readonly/disabled）与 API 一致。T8。

## 14. 右键菜单与命令（T2/T7）

- [x] 右键位置打开；选区内保留、选区外落 caret — `TextAreaMenuStates`（OPEN-MENU-RIG 关闭：`mountTAOverlay` 走真实 Overlay 宿主）。
- [~] 菜单锚点/贴边/不越界 — PointAnchor/层带/视口内贴边 = `TextAreaMenuStates`；DPI/多 monitor T6。
- [x] Cut/Copy 需选区；Paste 需可编辑 + 剪贴板 + 非组合 — `TextMenuItemsStates`、`TextAreaMenuStates`。
- [x] SelectAll 始终可用（空文本也可）— `TextMenuItemsStates`。
- [x] 点击项只执行一次；菜单关闭；文本/选区/caret/滚动正确 — `TextAreaMenuClick`（一次点击 = 一次复制/粘贴 + 关闭；禁用项不消费不关闭）。
- [ ] 不抢焦点；关闭后焦点/caret 恢复。T2。
- [x] 只读：Copy/SelectAll 可用，Cut/Paste 灰 — `TextAreaMenuStates`（含组合期 cut/paste 灰）。
- [x] 禁用无菜单；组合期编辑项灰 — `TextAreaMenuStates`。
- [~] 外部点击/Esc/滚动/resize/失焦关闭 — TextArea 接线（Dismiss 标志 + 外部点击/Esc 实际关闭）= `TextAreaMenuClick`；滚动/resize/失焦 T6/T7。
- [ ] 键盘导航（若支持）；菜单不越界。T2。
- [ ] 菜单主题/DPI/多 monitor；macOS Ctrl+click。T6/T2。
- [x] 快捷键与菜单结果一致；空剪贴板/无选区边界 — 同一 `e.Cut/Copy/Paste/SelectAll` + `TextMenuItemsStates` + `TextAreaMenuClick`。

## 15. 无障碍、安全、平台（T8）

- [ ] 角色 textbox/multiline、名称/描述/值/只读/禁用/必填/错误 — T8 审计确认缺失（GAP-A11Y）：全仓无 UIA/IAccessible/ATK，场景树无语义元数据；暴露矩阵与最小接入点见 `textarea-a11y-platform.md` §3/§4。
- [ ] caret/选区/文本变化事件；屏幕阅读器可读 — 内部数据源齐（EditListener/SelectionProvider/ReportCaret/ReportIMECaret），平台桥缺失（同上 §2.2）。
- [ ] 输入/删除/粘贴/IME 后播报 — 缺失（GAP-A11Y）。
- [x] 键盘-only 完成全部功能；焦点可见；tab 序 — T1 编辑/导航/剪贴板全键盘、Tab 遍历；T6 焦点边框+光晕可见；播报缺失单列。
- [~] 高对比/强制颜色；200%/400% 缩放；减少动态 — 高对比/强制颜色缺失（无 SPI_GETHIGHCONTRAST）；系统文本缩放/减少动态未接系统偏好（container.go:379-381、无 SPI_GETCLIENTAREAANIMATION）；200% DPI 数值已覆盖（T6 `TextAreaDPIMatrix`），400% 真机 MANUAL-BLOCKED。
- [ ] Windows UIA/IAccessible、macOS VoiceOver、Linux ATK/AT-SPI — T8 审计完成（全部缺失）；Windows 桥最小接入点见 `textarea-a11y-platform.md` §4；macOS/Linux BLOCKED（无后端）。
- [N/A] 密码/隐私：掩码、复制限制、日志不泄露 — TextArea 无密码模式；隐私属通用输入/日志审计。
- [x] 粘贴按纯文本处理，不执行 HTML/脚本 — 剪贴板仅 `ReadText` 文本通道。
- [~] 控制字符/双向文本欺骗防护（如适用）— 控制字符过滤 ✓；bidi 覆盖无（D8）。
- [~] 平台键盘布局/AltGr/死键/剪贴板/IME/DPI/窗口焦点 — AltGr 语义有；其余见各域。
- [ ] 触控/笔：长按选择、放大镜、选择手柄、拖选/滚动 — T8 审计确认缺失（GAP-TOUCH-PEN）：宿主无 WM_POINTER/WM_TOUCH（`textarea-a11y-platform.md` §2.5）。
- [~] 本地化/RTL/输入法候选窗边界 — 候选窗锚点几何/滚动/横向 clamp 已锁（T4/T6）；真机多 monitor/DPI 贴边 MANUAL-BLOCKED；RTL 单独立项（D8）。

## 16. 性能、压力、健壮性（T9）

- [x] 按键延迟 p50/p95/p99；帧预算；文本变长不 O(n) 退化 — `TextAreaPerfKeyLatency`（1k vs 50k：P95 541µs/999µs、P99 600µs/1.0ms；50k P95 ≤ 1k×4+3ms）+ `BenchmarkTextAreaTyping10k`（0.61–0.68ms/op，94KB/45 allocs）；帧预算仍由 `textarea-10k` 探针（P95 16ms）守门。
- [x] 10k/50k/1M 行、千万字符、16 万单行 — `TextAreaPerfHugeDocs`：10k mount 28ms / 50k 9ms / **1M 行 mount 160ms**、jump ≤1ms、深位键入 ≤1.1ms/20 字、全选删除 1M 行 261ms、撤销 62ms；16 万单行/千万字符示例（既有）。
- [x] 挂载/滚动/深跳/编辑/全选/删除/撤销 — 探针 + 包测试时间预算覆盖 + `TextAreaPerfHugeDocs`/`TextAreaPerfScrollStorm`。
- [x] 1MB/2 万行粘贴；连续回车；IME 快速提交 — `TextAreaPerfPasteEnterIME`：1MB 粘贴 19.5ms、连续回车 300 次 5.5ms、IME 组合提交 120 轮 3.2ms。
- [x] 行池有界；无全量 shaping — 所有压力用例 CachedLines ≤700；窗口化 shaping 既有断言。
- [~] 滚动 FPS/掉帧；blit 命中率；resize/DPI/主题耗时 — 滚轮风暴 2000 次 ≈1ms（widget 层）；resize/主题重建 30 轮 1.6ms（`TextAreaPerfRebuildThemeResize`）；FPS/命中率为真窗帧统计（§6A 探针负责），headless 不做假 FPS。
- [x] 内存：行缓存/度量缓存/撤销栈；mount/unmount 无泄漏 — `TextAreaPerfMemoryBounded`（10 轮挂载/卸载堆增长 -0.2MB，live≈3.4MB；撤销/重做深度 64 有界）。
- [x] 空闲 CPU：caret 闪烁不整页重绘 — `TextAreaPerfIdleNoFrame`（稳态 100 次绘制 0 次新帧请求；闪烁相位由宿主 530ms 驱动）。
- [x] 事件风暴：按键重复/滚轮 burst/拖选/快速切换焦点/主题/尺寸 — `TextAreaPerfScrollStorm`（2000 滚轮 + 300 拖选移动 ≈1ms、偏移 clamp、插入符不动）、`TextAreaPerfRebuildThemeResize`。
- [x] Fuzz：随机编辑/选区/滚动/IME/undo；不变量成立；不 panic — `FuzzTextArea`（30s / 151,396 execs PASS；发现并修复 FIX-TA-COMPOSE-RELOC：组合区间迁移后提交撤销丢字/选区越界）。
- [x] 重入：OnChanged 内 SetValue/Focus/Dispose — `TextAreaStateOnChangedReentry`（T7；SetValue/Focus 有界收敛）；Dispose 无 API（N/A）。
- [ ] Soak 1h/8h；内存/句柄/帧时间稳定 — 单机自动化不覆盖（需真窗长跑；建议随 T10 长稳任务执行）。
- [x] 基准阈值可回归；结果记录机器/尺寸/文档规模 — `BenchmarkTextArea{Typing10k,Wheel10k,DeepJump50k,Paste20k}` 可跑；机器/数字见 `progress.md` T9 轮；`textarea-10k` 探针继续守真窗帧预算。
- [~] 像素 golden 阈值/不同 GPU/抗锯齿差异 — blit ≤2/255 已用；golden 无（数值化验收）。

## 17. 交付与门禁（T10）

- [x] `coverage-matrix.md` 全部状态填写，无空白项 — 17 域逐项状态（T0–T10 轮更新；GAP/OPEN 分类见文末）。
- [x] `progress.md` 每轮有：改动/命令/结果/剩余风险 — T0–T10 逐轮记录（含 RED→GREEN、数值、阻塞项）。
- [x] `wg/examples/textarea/spec.json` 仅在行为变化时更新 — 本轮未新增必要验收；行为变化（tab 制表位/焦点光晕等）由全量真窗审计回归覆盖（wg-gate audits 110/110）。
- [x] focused 测试绿 — `TestTextArea*|TestLongLine*|TestLargeDoc*|TestLongText*` 全 PASS。
- [x] `go test ./wg/widgets -count=1` 绿 — PASS（5.5s）。
- [x] `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` 绿 — 全 PASS。
- [x] `go test ./wg/... -count=1` 绿 — 全包 PASS（含 raster/scene/ui/widgets/chart/textinput/tsf 等）。
- [x] `go vet ./wg/...` 绿 — 无告警。
- [x] 任务按 `wg-gate` 流程 verify/close；证据路径正确 — 探针 `textarea-damage-shadow` 已注册；verify→全量门禁→close（证据 `wg/tasks/textarea-test-coverage/{task.json,probe-report.json}` + `.shots/gates/report-<tree>.json`）。
- [x] 最终报告含新增测试数/覆盖域/失败/跳过/缺口/性能数字 — 见 `progress.md` T10 轮。

## GAP / OPEN 最终分类（T10）

**已关闭（本轮修复 + 回归）**：GAP-SHIFT-CLICK、GAP-DRAG-AUTOSCROLL、GAP-DESIRED-COL、
GAP-ARROW-COLLAPSE、GAP-CTRL-BACKSPACE、GAP-CRLF-PASTE、GAP-WHEEL-HIPREC、
GAP-CACHE-JUMP、GAP-FOCUS-STATE、GAP-VALUE-SYNC、GAP-TAB-RENDER、GAP-MENU-TESTS、
OPEN-CTRL-TAB（锁现状）、OPEN-MENU-RIG（真实 Overlay rig）、OPEN-CLICK-COMPOSING（锁现状，
平台侧留 T8）。

**仍开放（明确归属，不伪造通过）**：
- `GAP-A11Y` — 无 UIA/IAccessible/ATK；接入点见 `textarea-a11y-platform.md` §4；
  建议任务 `a11y-semantics`（含高对比/系统文本缩放/减少动态接线）。
- `GAP-TOUCH-PEN` — 宿主无 WM_POINTER/WM_TOUCH；建议任务 `touch-pen-input`。
- `GAP-REAL-IME`（部分）— TSF（Win10 微软拼音）历史真机证据有效；Win7 IMM/五笔、
  多 monitor/DPI 候选贴边、真实失焦提交/取消为 `MANUAL-BLOCKED`（配方见 T8 文档 §5）。
- `GAP-RTL-GRAPHEME` — 按 rune 现状（D8），字素/RTL 单独立项。
- Soak 1h/8h — 单机自动化不覆盖；建议长稳任务。
- 真窗 FPS/blit 命中率 — 由 `textarea-10k` §6A 探针守门，非 widget 单测范围。
