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

## M3 万行 TextArea（2026-12-03，未提交）

- **M3a 存储/撤销内核**：`input.TextBuffer`（rune 间隙缓冲+行首索引，编辑增量
  维护；`TestTextBufferRandomized` 800 步交叉校验、行边界、10k 量级守卫）；
  `TextEditor` 整体迁到缓冲：`EditingValue.Text` 按需物化缓存、撤销改补丁式
  （`editEntry{start,delF,delB,insF}`；组合期不入栈、**提交=一条撤销项**，
  `TestSetComposingRegionDedupesRepeat` 按新语义更新）。
- **M3b TextArea**：行高统一、总高=行数×行高；只布局视口行（行池=可见+2）；
  纯滚动只做绘制位移（不取文本/不查排版）；行级 TextSpec 子区间画选区/组合
  下划线；点击/拖选跨行、双击选词、三击选行；Up/Down 列保持、PageUp/Down、
  Home/End 行内语义（Ctrl 文档首尾、Shift 扩选）；滚轮+Scrollbar（视口滚动
  不拽回光标）；MaxLength；IME 锚点/插入符沿用既有管线；`SetChangeLite`
  避免每键物化全文（GC 尖峰根因）。
- **M3c 样板/门禁**：`wg/examples/textarea`（spec 两节 4 case，selfcheck 与
  audit failed=0；满屏时演示区铺满视口）；README 登记（示例窗 109→110）；
  §6A 探针 `textarea-10k` **满屏 1900×1000×10000 行**：mount 19–22ms、
  逐键 P95≈1ms（avg 0.4–0.56ms）、稳态滚动 P95 3–10ms、中段跳转≈1ms、
  IME 组合 P95<1ms、行池峰值 334（上限 600），连跑 3 次 PASS。
  引擎配套：`scene.SetScrollPaintContent`/`ContentDirtyRects`（滚动内容
  自身绘制脏允许 blit 并按行并入条带）、`PureScrollDelta` 重写、容器 blit
  门禁去 needLayout 阻断、空 overlay 不再每帧 Relayout、Scrollbar 轨道
  标 ScrollBar；`TestProbeScrollFrame` 回归 P95≈1.0ms 不变。
  审计器配套：满屏高控件暴露 `ensureVisible` 只要求相交导致中心点击点
  在视口外（注入被丢弃），新增 `clickPointIntoView`（按实际注入点滚动，
  滚轮点避开目标子树防被 TextArea 吞掉）；textarea/input/ime/canvas-editor
  审计回归 failed=0。
- 边界：折行（wrap 虚拟化）未做；AutoSize 不适用大文本；全选一次性整
  视口重高亮 36–48ms（阈值 60ms，选区图层化列后续议题）；只读态归 M4。

## M3 真窗视觉缺陷修复（2026-12-04，未提交）

真窗最大化实测暴露四类问题，全部源码定位并修复（覆盖台账第 175 轮）：

1. **灰色块 = 被拉满的滚动条轨道**：`view`/轨道是 Stack 绝对定位子节点，
   默认被父内容区紧约束拉满 → `SetPositionKeepSize(true)`（轨道保持 8×
   innerH，视口保持 innerW×innerH；滚动 blit 也不再搬越界像素）。
2. **滚动条量程/可见性**：`Max` 传了内容总高（应=内容−视口）；短内容不
   隐藏；Build 时 Max=0 算出的滑块长度之后不再更新 → `UpdateExtent` 同步
   长度（仅比例变化走布局），无溢出隐藏轨道。
3. **插入符跨行残影**：引擎脏区只按节点**当前** bounds 收集，paint-only
   移动（SetOffsetPaint/SetStackPositionPaint/SetMarginPaint）与
   SetTextPaint 缩字不记旧位置 → `damageRects` 记旧 bounds 并入
   DirtyRect/ContentDirtyRects；blit 帧并入 `ScrollBarDirtyRect` 重画滑块。
4. **滚过 70+ 行文本切半**：除视口被拉满外，软件路径填充在裁剪求交后
   `int(Max)+1` 越出半开裁剪 1px，增量重绘每帧往裁剪外沿叠 AA（静态圆角
   边框逐帧变深）→ floor/ceil 半开像素区间（`TestFillPathRespectsHalfOpenClip`）。
   另加 `damageBleed`（脏矩形外扩 1px）保证 AA 边界完整覆盖。
5. **样板越界**：`examples/textarea` 宽度按舞台内宽声明（版心−64），
   避免被布局钳制后控件内部（按 Width 绝对定位）越界。

回归（新增门禁）：
- `TestTextAreaScrollBlitPixelEqual`：万行+聚焦，40 下/10 回/跳转再滚，
  每帧与"关 blit 全量重画"逐像素对照，单通道容差 ≤2/255（AA 边界取整）。
- `TestTextAreaCaretAndEditNoGhost`：跨行光标、键入/退格、Shift 选区后
  与整屏重绘 oracle 对照，无残影。
- `TestTextAreaScrollbarExtent`、`TestTextAreaDeepScrollLines`（深滚动/跳转
  后可见行逐行文本=文档对应行）、`TestFillPathRespectsHalfOpenClip`。
- `TestTextAreaOverlayScrollPixelEqual`：跨行选区与 IME 组合下划线随滚动
  blit 搬运，逐帧与全量重绘一致。

## M3 全场景矩阵（2026-12-04，未提交）

控件级场景矩阵（新增 `textarea_scenarios_test.go`）：
- 编辑命令：跨行退格合并/Delete、撤销重做（补丁撤销跨行合并）、全选+键入
  替换、选区替换、剪切/粘贴，每步校验行缓存节点与模型同步。
- 导航：顶部 Up 不动、Down 列保持、PageUp/PageDown、Ctrl+Home/End、
  行内 Home/End、Shift+End 扩展（anchor 不动）。
- 指针：双击选词（英文/CJK 连续串/空白）、三击选行、点击超宽行尾落行尾、
  深滚动（90 行后）点击第 3 屏行 = 文档 top+2 行且文本逐行正确。
- 滚动：顶部/底部 clamp、方向翻转、拖动滑块到中段、轨道翻页、滚动条
  操作不改编辑器光标/选区。
- 编辑渲染：编辑自动把光标滚入视口、滚轮不拽回光标、键入后滚回、
  placeholder 显示/消失/恢复、Disabled 不响应。
- MaxLength（键入/粘贴截断保留前 N 字）、5 万行挂载 <800ms、底部跳转
  键入 10 字 <300ms、行池 ≤700。

矩阵抓出并修复的真实缺陷：
1. **深滚动后点击落错行**：TextArea 先聚焦再换算落点，FocusIn 的 refresh
   会先把视口拽回旧光标行 → 落点先于聚焦、按当前 scrollLine 换算。
2. **末行不可达**：底部钳制 `total−rowsVisible`（rowsVisible=ceil+1 预取，
   多算一行）→ 按像素量程 `ceil((内容高−视口)/行高)`。
3. **MaxLength 截断重置光标**：溢出用 `SetValue` 截断把光标拉回行首，
   继续键入变倒序（"abcdefgh"→"hgabc"）→ `TextEditor.Truncate` 截尾并
   保留光标/选区。

真实窗审计扩展（examples/internal/audit）：
- 动作：`click.count`（双击/三击）、`drag`（跨行拖选）、`wheelAt`
  （控件内滚轮注入；固定注入点在满屏 TextArea 外会滚到页面）。
- 断言：`innerScroll`（目标子树内滚动视口偏移变化——text 断言会被
  行缓存节点误导，无法证明"滚进去了"）。
- `wg/examples/textarea` spec 增至 7 case（跨行键入、全选替换、双击选词、
  拖选替换、万行键入、滚轮 innerScroll、翻页 innerScroll），真窗
  `--audit` failed=0。

## M4 密码/只读/右键菜单/InputType/组合分段（2026-12-04，未提交）

- **密码**：`Input.Password` 视图层掩码（模型真实文本，rune 数 `•`，
  光标/选区同列）；`VisibilityToggle` 眼睛切换明文（仍 `InputPassword`，
  IME 保持禁用）；IMM/TSF 敏感语义沿用。
- **只读**：`TextEditor.ReadOnly` 模型级守卫（键入/删除/剪切/粘贴/
  撤销重做/IME 组合全拒），控件传导；只读不绑 IME/不报候选锚点；
  选择/复制/全选/导航保留；Input+TextArea。
- **右键菜单**：`textContextMenu`（PointAnchor 定位、外点/Esc 关闭、
  hover 行底）四项按选区/可编辑/剪贴板事实启用；右键先按落点更新光标
  （不破坏选区内点击）；两控件共用。
- **InputType**：`Input.Type`（Search/Number/URL/Email/Telephone）+
  Password/Multiline 优先推导 → `TextInput.Focus`；`textinput` 新增
  URL/Email/Telephone 常量。
- **组合分段 + 周边文本**：`CompositionClause{Input/Converted/Target}`
  贯通 契约→编辑器（绝对区间、重送去重、提交清理）→渲染（细/粗/双线，
  跨行裁剪）；`SurroundingTextProvider` ±100 rune 窗口。TSF display
  attributes 上报与联想查询登记 04 §B7.4 #14/#15 边界。
- 场景/门禁：`input_m4_test.go` 5 组矩阵 + scene/input 单测；input 窗
  spec 增至 12 pages（密码掩码/眼睛/只读/右键/菜单剪切），`--audit`
  failed=0；textarea `--audit` failed=0。
- 边界：菜单项暂无键盘导航/快捷键标注（浮层 Tab 可达性后续）；TSF 分段
  上报与联想查询未接（不阻塞）。

## M4 真窗缺陷修复（2026-12-04，未提交）

1. **输入法组合期卡死**：组合未上屏时按 Enter，应用层把它当换行——本地清
   组合串插文本，而 IMM/TSF 仍处组合状态，候选窗卡死、按键/点选全无效，
   改窗口大小触发重同步才恢复。修复：组合期**普通键归输入法**
   （TextKeyHandler + Input/TextArea 前置门；Ctrl/Alt 组合仍归编辑层）。
   测试：`TestIMECompositionOwnsPlainKeys`（组合保持、提交后 Enter 正常）。
2. **长行渲染/性能**：每行数千~上万字符时，超宽行 bounds 与多个滚动脏矩形
   笛卡尔积导致同段文本被反复回放（拖滑块 107ms/帧）。修复：可视前缀排版
   （倍增+二分测量；模型/导航按整行、行尾插入符钉右缘）、textdraw 轴对齐
   字形二分区间回放、内容脏矩形合并并裁视口、位移≥视口时放弃 blit。
   修后：万字符行滚轮≈2ms、拖滑块≈7ms；满屏探针 longWheelP95≈4ms、
   慢拖 P95≈12ms、甩滑块一次性 max≈39ms（80ms 边界）。
3. **TSF 大文档交互全失效**：TSF store 每次 GetText/选区/替换都把全文
   `[]rune`+UTF-16 物化（1350 万字符 demo 直接卡死 UI 线程；IMM 对照正常）。
   修复：新增 Selection/TextWindow/ACP 可选能力，TextBuffer 行级 ACP 索引
   增量维护（随机化交叉校验）；TSF 全部文本读取窗口化；重参 trace 先查
   traceEnabled。修后默认 TSF 下 `textarea --audit` failed=0（pages=9）。
4. **数据与门禁**：demo2 改 3000 行 × 每行约 4500 字（≈1350 万字符）；
   §6A 探针新增长行阶段（滚轮/慢拖/甩滑块）；新增永久测试
   `TestTextAreaLongLineScrollPixelEqual`、`...ThumbDragPixelEqual`、
   `TestTextAreaVisiblePrefix`、`TestTextBufferACPIndex`；README 同步。
- 边界：无水平滚动（超宽行只排版可视前缀）；甩滑块每事件≥一屏时为整视口
  重画（一次性大帧）；输入法卡死修复需在真机（Win10/Win7 输入法）复测。
