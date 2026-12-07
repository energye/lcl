# AutoComplete antd 对齐 · 进度记录

## 2026-12-07 · T0 规格冻结与现状基线

### 基线结果

- `go test ./wg/widgets -run "TestAntdAutoComplete|TestAutoComplete" -count=1 -v`
  - `TestAntdAutoCompleteFilter` PASS；AutoComplete 仅此 1 条语义测试。
- `go run ./wg/examples/auto-complete --audit`
  - EXIT=0，`pages=1 elements=0 failed=0`；spec 共 4 用例全 PASS。
  - 用例固化为旧语义（自造 contains 过滤 + 键入才开层），按新基准将重写。
- 生产代码零改动；本任务本轮仅新增计划/矩阵/进度与 task 登记。

### 基准实证（2026-12-07，5x.ant.design + rc-select 14.16.8 源码）

1. 点击输入框即开层并显示全部选项（无过滤）；开着再点不关。
2. 打开时无任何选项高亮（aria-activedescendant = `..._list_-1`）——
   combobox 的 `defaultActiveFirstOption` 缺省为 **false**（API 文档表
   写 true 与实现/实测不符，以实现为准）。
3. 首次按 ↑ 高亮**倒数第二项**（3 项列表 → "Downing Street"）；
   rc `getEnabledActiveIndex(activeIndex-1, -1)` 的官方 quirk，照抄。
4. Enter 无高亮 → 仅关闭浮层、不选中；关闭态 Enter → 只开层。
5. 过滤 `b` → 仅 "Burns Bay Road"；选中后输入框显示 **Value**、
   浮层关、焦点保留；再点开层按值收窄为 1 项且高亮该项。
6. 过滤为空（如 `zzz`）→ 浮层不显示（combobox notFoundContent 缺省
   null → `emptyListContent` 语义，对应官方 FAQ）。
7. 选项计算样式实测：min-height 32、padding 5px 12px、font 14、
   line-height 22、radius 4；浮层 padding 4、radius 8、
   boxShadowSecondary 三层阴影；暗色 active 底 rgba(255,255,255,.08)
   （= FillHover 暗色值）。

### 决策冻结（与 plan.md D1–D13 一致）

- D1 combobox 定位；D2 Options(label/value/disabled) 模型；D3 缺省
  不过滤 + FilterOption/Contains；D4 点击开层/空结果隐藏/开合回调；
  D5 键盘高亮（默认不高亮、↑ 倒数第二、Backfill 可开）；D6 回调分流
  （选中不触发 OnSearch；OnChanged 先于 OnSelect）；D7 antd select
  dropdown 视觉 token；D8 API 面（不支持项如实标注）；D9 Input
  OnPointerDown/OnClear 钩子；D10 官方 demo 形态示例；D11 引擎零改动；
  D12 §6A 性能；D13 文档同步。

### 下一步

- T1：Input 钩子 RED→GREEN（点击/清除外置信号）。

## 2026-12-07 · T1 Input 钩子（点击/清除外置信号）

### 实现

- `wg/widgets/input.go`：
  - `OnPointerDown func()`：本体左键按下（禁用/右键不触发）调用，非消费；
    给 AutoComplete「点击开层」提供感知通道（此前只有 OnChanged，点击不可见）。
  - `OnClear func()`：清除图标路径在 `OnChanged("")` 之前回调（onClear 分流）。
  - **同轮修复**：清除路径 OnChanged 双触发（SetValue 已驱动一次，旧代码
    又手动调一次）；清除后焦点回到输入框（antd onClear 行为）。

### RED → GREEN

- RED：`in.OnPointerDown undefined`、`in.OnClear undefined` 编译失败。
- GREEN：`TestInputOnPointerDownHook`（点击恰一次/禁用不触发）、
  `TestInputOnClearHookOrder`（clear → changed:""）；Input 既有测试全过。

## 2026-12-07 · T2/T3 AutoComplete combobox 重写

### 实现（wg/widgets/autocomplete.go 全量重写）

- 选项模型 `AutoCompleteOption{Label,Value,Disabled}` + `Options`；
  `NewAutoComplete([]string)` 合成 label=value；删除 `Suggestions`。
- 过滤：`FilterOption` nil=不过滤（antd combobox 缺省）；导出
  `AutoCompleteFilterContains`（antd filterOption=true：Value 大小写不敏感
  contains，官方 useFilterOptions 语义）。
- 开合：点击开层（开着不关）、键入开层、关闭态 ↑↓/Enter 只开层、
  Esc/外点/选中关闭；空结果且无 NotFoundContent 不显示浮层（逻辑开保持）；
  OnOpenChange 翻转回调 + IsOpen。
- 键盘：默认无高亮；↑↓ 环绕/跳禁用；↑ 无高亮起始=倒数第二（官方 quirk
  照抄，5x 实测复证）；有值时高亮 Value 前缀匹配项；Enter/Tab 有高亮选中、
  无高亮关层；Backfill 键盘回填（悬停不回填，关层复原）。
- 回调：OnChanged（值变才触发）先于 OnSelect；选中不触发 OnSearch；OnClear；
  OnOpenChange；清除链路不自动开层。
- 视觉：浮层 Surface+Radius.LG 8+padding 4+Elevation 阴影、无边框；
  行 32/5·12/14 字号/22 行高/圆角 4；active=FillHover；combobox 无选中态；
  禁用项 TextPlaceholder；列表 >256 用 Scroll + 高亮自动滚入。
- 重建再锚定：Build 时若逻辑开则重新 present 新输入框节点（旧节点
  脱离树后 placement 不再更新——overlay 已知边界）。

### 引擎取舍：overlay 新增 `DismissOutsideKeepAnchor`

真窗审计首轮复现「clear→click→↓↓Enter」失败：浮层开着时点击输入框，
overlay 把锚点点击判定为外部并**吞掉事件**——AutoComplete 收不到点击无法
保持/重开，键盘序列错位（↓↓Enter 落到第 0 项而非第 1 项）。
按成熟框架语义（antd combobox 触发区属于浮层交互域；Radix
DismissableLayer onInteractOutside 忽略 trigger）新增 **opt-in** 位：
锚点矩形内的 OutsideClick 不判定外部、不吞事件，交给锚点控件自己处理。
AutoComplete 采用；Select 族（触发即 toggle）留待各自对齐轮采用，既有
组件行为零变化（overlay 既有测试全过 + 新增 TestOutsideClickKeepAnchor）。

### RED → GREEN（功能用例）

- RED：旧 `filtered()` 返回 `[]string`、无 FilterOption/OnSearch/键盘字段，
  新用例编译失败；容器级用例在 KeepAnchor 前复现真窗失败（↓↓Enter 落空）。
- GREEN：`TestAutoCompleteClickOpenAndNoDefaultFilter`、
  `TestAutoCompleteFilterOptionContains`、`TestAutoCompleteEmptyResultHidesAndNotFound`、
  `TestAutoCompleteSelectCallbacksAndOrder`、`TestAutoCompleteKeyboardNavigation`、
  `TestAutoCompleteEnterWithoutActive`、`TestAutoCompleteBackfill`、
  `TestAutoCompleteAllowClear`、`TestAutoCompleteDisabled`、
  `TestAutoCompleteVisualGeometry`、`TestAutoCompleteListScroll`、
  `TestAutoCompleteContainerClickAndKeys`、`TestAutoCompleteContainerClearClickKeys`。

### 备注

- 点击产生的选区/光标变更也会走编辑回调（Input 编辑监听非文本级）——
  按 antd「onChange 只在文本变化触发」在组件侧以 `s == Value` 过滤。
- 文字空↔非空切换（清除/首字符）重建输入框同步清除图标可见性。

## 2026-12-07 · T5 示例与 spec 重写

- 5 个 demo：基本使用（onSearch 驱动，官方 basic）/ 不区分大小写
  （AutoCompleteFilterContains，官方 non-case-sensitive）/ 键盘操作 /
  可清除 / 禁用态；API 表 21 行。
- spec 全面重写：13 条用例，输入框锚点用 `index`（跨用例文本状态无关）；
  键盘段用真实 `key` 动作（↓↑Enter）；审计模板 `autocomplete-select`
  重定位保留 Index（同页多输入框时不再误抓相邻 demo）。

## 2026-12-07 · T3 补强：1000 项窗口化列表（rc-virtual-list 同款）

### 引擎能力（widget 级，通用）

- `Scroll.OnScroll func(offset float32)`：滚轮 / 拖条 / `ScrollTo` 统一漏斗后
  回调（`notifyScroll`）；虚拟列表在滚动时原地重排可视窗口。新增
  `TestScrollOnScrollHook`（ScrollTo 一次回调、同值不重复、滚轮路径）。

### AutoComplete

- 弹层列表 >8 行时只物化「可视区 + 2 行 overscan」，上下用等高占位块
  保持总高；滚动经 `OnScroll` 原地重建窗口（RemoveAll+重建 ≤12 行 +
  MarkNeedsLayout）；高亮滚入用 ScrollTo 驱动（窗口随偏移重排）。
- 效果：1000 项开层 ~46–60ms → **9–14ms**；1000 项过滤增长方向
  键入 P95 16–18ms → **9–13ms**（含引擎整屏重绘地板 ~10ms——纯 Input
  同口径实测一致，与组件无关）。
- `TestAutoCompleteVirtualWindow`：1000 项只物化 12 行、ScrollTo 后窗口
  首行 Item 0030、有值开层高亮 Item 0500 并滚入、Enter 选中。

### §6A 探针（gateprobe，注册 autocomplete-perf-100）

- 100 实例挂载首帧 ≈5–8ms（阈值 250ms）；
- 稳态空闲帧 P95 = 0ms（阈值 5ms）；
- 键入（长词收窄后连续退格，候选 1→10→100→1000 行增长方向）P95
  ≈9–13ms（阈值 16ms，八连跑稳定通过）；过滤后候选数回到 1000 断言
  有效（非空转）。
- 1000 项开层一次性 ≈9–14ms（含全窗首绘，记录项）。

## 2026-12-07 · T4/T6 视觉、文档与台账

- 视觉断言并入 `TestAutoCompleteVisualGeometry`（浮层/行/文字内距/
  禁用色/高亮底/无选中态/≤8 行无滚动）。
- `antd-parity.md`：AutoComplete 行按 combobox 语义重写；官方对照行
  改为「一致（过滤链/键盘/浮层 token）+ 清除图标常显近似」。
- `coverage-audit.md`：新增 AutoComplete 条目（5 demo/13 用例 failed=0、
  §6A 数字、对齐卡指针）。
- 新对齐卡 `alignment-cards/autocomplete-combobox.md`（语义表/5x 实测/
  API 直译/实现要点/边界）。
- 审计模板 `tplAutocompleteSelect`：回填重定位保留 `Index`（同页多输入框
  不再误抓相邻 demo 的输入框）。

## 2026-12-07 · T7 全量门禁与收口

- `task verify`：探针 autocomplete-perf-100 PASS（tree 48e26d0）。
- `wg-gate run`：**PASS**，tree=62e8a3aa，audits=110/110（含 auto-complete
  pages=5 failed=0）；build/四目标交叉/vet/checkdeps/全量 test/diag 全矩阵
  （contracts/selftest/layout/layers/schedtest/hit/gesturetest/inputtest/
  resizetest/overlaytest/idle/keyselftest/formtest/migrationtest/damage/
  render-matrix/golden/bench×4/headless）全 PASS。
- `task close` → **CLOSED**；重暂存任务证据后 `check --tree
  75b39606` PASS（仅任务证据漂移，hook 允许）。
- 可提交状态：lcl 全部改动已暂存，等用户真窗验收与提交授权；docs 仓库
  （parity/coverage/对齐卡）工作区已改，随根仓库提交。

## 2026-12-07 · 收敛优化轮（reopen → 重验 → 重门禁）

### 代码收敛（行为不变，聚焦回归 + 真窗审计通过）

- 删 `visible` 死字段（只写不读；逻辑开即 `open`）。
- 行窗口装配统一为 `fillRows(start,end)`：present 窗口/短列表分支与
  `rebuildWindow` 共用（占位+物化+rowNodes 对齐），去掉三处重复拼装。
- **同集不重建**：过滤结果、主题、行宽都未变时（缺省不过滤下继续键入）
  只归位高亮、不 close+show 浮层（antd [open,searchValue] effect 语义）；
  新增 `TestAutoCompleteSameSetKeepsPopup`（句柄/行节点复用；
  contains 收敛时重建）。主题/宽度守卫防止换肤/改宽后不重绘。
- 清除图标可见性重建仅在 `AllowClear` 开启时触发（空↔非空切换）。
- `hide()` 统一清理 items/activeIdx（`Items()` 注释「未开层为空」兑现）。
- 修正测试注释（"a" 全含不收敛，用 "al"）。

### 复测

- `go test ./wg/widgets ./wg/overlay` 全绿（含 18 条 AutoComplete/Input/Scroll 用例）。
- `--audit` 三连跑 failed=0（droppedInput 为审计期间被屏蔽的真实平台输入
  计数，随机器使用波动，非组件信号）。
- 探针复测：mount 15ms / open1000 15ms / p95steady 0 / p95keys 8.6ms。

## 2026-12-07 · 反馈修复轮：浮层滚动跟随 + 官方 demo 补缺

### 问题 1：页面滚动时下拉浮层不跟随（用户真窗报障）

根因（引擎级，影响全部锚定浮层）：
- 浮层定位只在 Show/Relayout 时按锚点坐标计算；页面滚动走纯滚动/blit
  通道（`SetScrollOffset`，无布局脏），`ov.Relayout` 不触发 → 所有
  锚在滚动内容里的浮层停在旧位置。
- 叠加 AutoComplete 收敛轮引入的「同集早退」：重建换输入框节点后
  early-out 跳过了重锚，浮层锚在已脱离树的旧节点上（BoundsInRoot 冻结）。

修复（通用解，非逐组件补丁）：
- `overlay.Host.SyncAnchors()`：容器 FrameOnce 每帧（布局后、伤害前）
  对 NodeAnchor 浮层按锚点当前根坐标重新 Resolve + SetStackPositionPaint；
  锚点矩形未变零开销早退，自身不请求帧。纯滚动帧滚轮/拖条/ScrollTo
  均已 RequestFrame，故滚动当帧即跟随。
- `overlay.Host.RetargetAnchors(old,new)` + `controlBase.attach` 接线：
  控件重建换节点时把打开的浮层改锚到新节点（rc-trigger trigger 跟随
  语义）；此后日期/选择/级联等族重建后浮层不再冻结。
- AutoComplete「同集早退」加 `curAnchor` 守卫（重建必重锚；锚点不变时
  仍保持零重建）。
- 验证：`TestSyncAnchorsFollowsNodeMove`、`TestRetargetAnchors`、
  `TestAutoCompletePopupFollowsScroll`（容器真链路滚轮 60/位移 60）、
  `TestPopupRetargetAcrossRebuild`（Select 强制重建后改锚+跟随）。

### 问题 2：示例缺官方 demo 形态（带按钮/分组）

- `AutoCompleteOption.Group`：连续同名选项渲染 antd `-item-group` 组标题
  （32 高/12 字号/TextFaint/无交互/键盘导航跳过/窗口下标按显示行、
  ↑ quirk 分母含组行，与 rc flattenOptions 口径一致）；组随剩余子项显示。
- `AutoComplete.PopupWidth`（antd popupMatchSelectWidth 数值形态）：
  0=跟随输入框宽；小于输入框宽按输入框宽（min-width 语义）。
- 示例新增：
  - 「自定义选项」（官方 options）：onSearch 生成邮箱候选并回填；
  - 「查询模式 - 确定类目」（官方 certain-category）：3 组类目 +
    弹层宽 500 + 输入框后搜索按钮（Input.Search enterButton 组合等价；
    按钮按当前文本启用 contains 并重排已开浮层）。富 label（图标/链接）
    如实标注不支持。
- spec 增 2 段 4 用例（邮箱回填 / 分组×3+宽弹层 / 点类目回填 /
  faq+搜索按钮过滤）；段名=00标题；`--audit` `pages=8 failed=0`。

## 2026-12-07 · 反馈修复轮二：搜索按钮「拿来即用」+ 官方回焦行为

用户反馈：按钮不应自绘组合、大小要统一；官方点按钮后焦点回输入框。

- 撤销自绘 categorySearch 组合（白条+直线模拟内直角方案删除），
  示例改为**标准 `widgets.Button` 拿来即用**：`Size: Large`（与输入框
  同为 40 高）+ `Icon: search`（icon-only 即 40×40 正方形）。
- 修 AutoComplete 未同步内部 Input 高度：`NewInput` 的默认 32 会盖掉
  Size 度量——Build 置 `input.Height=0`，large/small 高度生效
  （审计 geometry 实测输入框与按钮均 40）。
- 新增 `AutoComplete.Focus()`（antd 方法 focus()）：焦点管理器 + 平台
  IME 绑定同步；示例按钮 OnClick 过滤后调用它，复刻官方「点搜索按钮
  焦点回输入框」行为（5x 实测：按钮 focus 后点击 → activeElement 回
  input）。单测 `TestAutoCompleteFocusMethod`（含禁用不夺焦）。
- 颜色口径：官方搜索按钮图标 colorTextDescription 是 Input.Search
  专属覆盖；标准 Button 图标为前景色（antd currentColor），hover 主色
  一致。如需浅灰图标需实现 Input.Search，本轮如实标注。
- Input large 圆角修正为 antd borderRadiusLG=8（原 6），单测
  `TestInputSizeRadiusTokens`（large 8/middle 6/small 4）。
- spec：确定类目用例增输入框/按钮高度（40）与按钮宽度（40）几何断言；
  审计 failed=0（pages=8）。

## 2026-12-07 · 尺寸归一：零值 Size 陷阱与页内标准高度

用户反馈：某些文本输入框高度变小、与带按钮的不一致。

- 根因：`ui.Size` 的零值 = **SizeSmall(24)**（Medium 不是零值）。此前把
  AutoComplete 内部 Input 高度置 0 交给 Size 度量后，所有未显式设 Size
  的实例落到 24px；同理标准 `widgets.Button` 字面量不给 Size 也是 24px
  （最初「按钮与输入框高度不一致」的真正原因）。
- 修复：`NewAutoComplete` 构造默认 `Size: ui.SizeMedium`（与 NewButton
  约定一致）；Build 用 `MetricsFor(Size).Height` 显式同步内部 Input 高
  （large 40 / medium 32 / small 24）。示例统一标准尺寸 32（含带按钮组；
  官方 certain-category 用 large，页内一致性优先，note 已注明）。
- 回归：`TestAutoCompleteSizeHeights`（24/32/40 + 缺省必须 32）；
  spec 几何断言改为输入框/按钮 32 高、按钮 32 宽；审计 failed=0。
- 说明：其余组件里 `Button{}` 字面量不设 Size 同样是 24，属既有枚举约定，
  不在本任务扩散。
