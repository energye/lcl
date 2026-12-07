# AutoComplete antd 对齐（combobox 语义）· 组件开发计划

> 状态：NEW（基准语义已实证冻结，尚未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/autocomplete.go`
>
> 关联：`wg/widgets/input.go`（组合复用 + 键盘/焦点链）、
> `wg/widgets/mentions.go`（外置键钩子/高亮迁移先例）、
> `wg/widgets/select.go`（弹层/Scroll 组合先例）、
> `wg/examples/auto-complete/`、`wg/examples/internal/audit/spec.go`
> （`autocomplete-select` 模板）、`docs/wg-engine/antd-parity.md`、
> `docs/wg-engine/coverage-audit.md`、`docs/wg-engine/alignment-cards/`
>
> 基准：**antd 5.29.3** `components/auto-complete/*` +
> `components/select/{index,style/dropdown,style/token}.ts` +
> **rc-select 14.16.8**（`Select.tsx` / `BaseSelect/index.tsx` /
> `Selector/index.tsx` / `OptionList.tsx` / `hooks/useFilterOptions.ts`）
> + 5x.ant.design 真实页面行为实证（2026-12-07）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/autocomplete.go`（现状：字符串建议 + 硬编码 contains 过滤 +
   仅键入开层，无键盘/无高亮/无 onSearch）；
3. `wg/widgets/input.go`（OnKey 外置钩子、Pointer/Key/Focus 接线、
   AllowClear 清除图标路径、编辑器持久实例）；
4. `wg/widgets/mentions.go`（面板打开时 OnKey 拦截 ↑↓Enter、行高亮原地
   迁移 `SetBox/MarkNeedsPaint`、down 即执行——本组件同款手法）；
5. `wg/examples/internal/audit/spec.go` `tplAutocompleteSelect`（审计模板
   契约：键入过滤词→浮层出现→点第一行→回填）；
6. `docs/wg-engine/antd-parity.md` AutoComplete 行（现标「对齐」但语义
   实为自造）。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 组件定位**：AutoComplete = antd combobox（rc-select `mode=combobox`，
  经 `SECRET_COMBOBOX_MODE_DO_NOT_USE`）。可自由输入的文本框 + 建议浮层，
  不是「带过滤的 Select」。
- **D2 选项模型**：`AutoCompleteOption{Label, Value string; Disabled bool}`；
  `Options []AutoCompleteOption`（antd `options`）。显示 Label（空回退
  Value），提交 Value。`NewAutoComplete([]string)` 兼容生成 label=value
  选项；删除 `Suggestions []string` 字段（破坏性，示例/测试同步重写）。
- **D3 过滤语义**：`FilterOption func(input string, opt AutoCompleteOption) bool`；
  - `nil` = **不过滤**（antd combobox 缺省：rc-select
    `filterOption===undefined && mode==='combobox'` → false，选项原样展示；
    由使用方经 `OnSearch` 驱动选项——官方 basic demo 形态）；
  - `AutoCompleteFilterContains` = antd `filterOption=true` 的官方默认过滤
    （`useFilterOptions`：对 **Value** 做大小写不敏感 contains；
    空输入不过滤）；
  - 自定义函数 = antd `filterOption(inputValue, option)`。
  - 禁用项照常参与过滤与展示。
- **D4 开合语义**（5x 实测 + rc 源码）：
  - 点击输入框（mousedown）开层；**开着再点不关**（combobox 特例）；
  - 仅聚焦（Tab）不开层（`showAction` 默认空）；
  - 键入开层；↑↓/Enter 在关闭态按下**只开层不移动高亮**（React 批处理
    语义：同一事件内 mergedOpen 未更新，等价实现见 T3）；
  - Esc / 浮层外点击 / 选中项 关层；
  - 过滤结果为空且未设 `NotFoundContent` → **不显示浮层**（官方 FAQ：
    options 为空时不展示下拉，避免误导不可操作）；
  - `OnOpenChange(bool)` 在开/关翻转时回调；`IsOpen()` 随时可查。
  - **锚点点击不属于外部**：overlay 新增 opt-in 位
    `DismissOutsideKeepAnchor`（锚点矩形内 OutsideClick 不关闭、不吞事件，
    由锚点控件决定开合；antd combobox 触发区属浮层交互域，Radix
    DismissableLayer onInteractOutside 忽略 trigger 同款语义）。AutoComplete
    采用；Select 族（触发即 toggle）留待各自对齐轮采用。
- **D5 键盘与高亮**（rc OptionList + 5x 实测）：
  - `DefaultActiveFirstOption` 默认 **false**（combobox 缺省；API 文档表
    写 true 与源码/实测不符，以实现为准并在对齐卡注明）；
  - 打开/过滤变化时：无值 → 无高亮；**有当前值 → 高亮与值匹配项**
    （`String(value).startsWith(searchValue)` 官方 effect）；
  - ↑↓ 环绕移动，跳过禁用项（`getEnabledActiveIndex` 语义）；**↑ 从
    无高亮起始 = 倒数第二项**（官方 quirk：`(active-1-1+len)%len`，
    实测 3 项列表 ↑ 首跳 "Downing Street"）——照抄不自作修正；
  - Enter / Tab：有高亮 → 选中并关层（Tab 同样消费）；无高亮 → 直接关层
    （Enter 关闭态按下 → 只开层）；
  - Esc 由浮层宿主关闭（DismissEsc）；
  - `Backfill bool`（默认 false）：键盘移动高亮时输入框**临时显示**高亮项
    Value（鼠标悬停不 backfill），关层/Esc/继续输入时复原。
- **D6 回调分流**（antd 事件语义，含 FAQ）：
  - `OnChanged(value)`：输入文本变化 / 选中 / 清除；**值变才回调**
    （rc `triggerChange` 比较语义）；
  - `OnSearch(text)`：键入（及清除后的空串）；**点击/回车选中不触发**
    （官方 FAQ「点击选项时也不会触发 onSearch」）；
  - `OnSelect(value, option)`：选中总是触发；顺序 = OnChanged 先、
    OnSelect 后（rc triggerChange→triggerSelect）；
  - `OnClear()`：清除图标路径（rc onClear；同一清除链路 OnChanged("")+
    OnSearch("") 一并可达）；
  - `OnOpenChange(bool)`：开合翻转。
- **D7 视觉**（antd select dropdown token，5x 实测值）：
  - 浮层：底 `Surface`、圆角 `Radius.LG=8`、内距 4（paddingXXS）、
    阴影 `Elevation[1]`、**无边框**；宽度=输入框宽（popupMatchSelectWidth
    min-width 语义，长文本裁切）；
  - 选项行：高 32（minHeight=controlHeight）、内距 5/12、字号 14、
    行高 22、圆角 4（Radius.SM）；
  - active（键盘高亮与鼠标悬停同底）：`FillHover`（light rgba(0,0,0,.04)
    ≈#F5F5F5 / dark rgba(255,255,255,.08)，5x 实测暗色值一致）；
  - **无选中态**：combobox 的 `isSelected` 恒 false——无 ✓ 图标、无选中
    底色、无加粗（这是 antd 真实语义，不是缺失）；
  - 禁用项文字 `TextPlaceholder`（colorTextDisabled 实色等价）；
  - 空态行（设置了 NotFoundContent 时）：padding 5/12、
    `TextPlaceholder`；
  - 列表视口 ≤256（antd listHeight），超出用 `Scroll` 组合滚动、
    滚动条按需；高亮移动/开层按值定位时自动滚入可视区。
- **D8 API 面**：保留 `Value/Width/Placeholder/Disabled/OnChanged`；
  新增 `Options/FilterOption/OnSearch/OnSelect(value,option)/
  OnClear/OnOpenChange/DefaultActiveFirstOption/Backfill/AllowClear/
  NotFoundContent/Size/Variant/Status`（后三透传 Input）。
  **不支持（如实标注）**：children 自定义输入组件、popupRender、
  popupClassName、受控 open、virtual、getPopupContainer、onPopupScroll、
  onInputKeyDown、RTL。
- **D9 Input 最小扩展**（widget 级，不改引擎分发）：
  - `Input.OnPointerDown func()`：输入框本体 mousedown 路径的外置
    观察钩子（非消费，镜像既有 `OnKey` 钩子模式）——AutoComplete 用
    它实现「点击开层」（现行只有 OnChanged，无法感知点击）；
  - `Input.OnClear func()`：清除图标路径回调（在 `OnChanged("")` 前），
    用于 OnClear 语义分流。
- **D10 示例**（官方 demo 对应）：基本使用（OnSearch 驱动选项，官方
  basic）/ 不区分大小写（静态选项 + `AutoCompleteFilterContains`，官方
  non-case-sensitive）/ 键盘操作（↑↓ 高亮 + Enter 选中，示例内可见
  当前值）/ 禁用态。spec 段名=标题；保留 `autocomplete-select` 模板
  兼容（点第一行回填）。
- **D11 引擎零改动**：浮层用现有 overlay（BandPopup + NodeAnchor +
  BottomStart + Dismiss OutsideClick|Esc|AnchorGone）；高亮原地
  `SetBox/MarkNeedsPaint`；滚动用 `Scroll` 组合；不新增定时器/帧钩子。
- **D12 性能**：过滤 O(N)/次；键入到列表重绘 ≤16ms/键（06 §6A）；
  100 实例 mount/稳态/键入探针（gateprobe 标签）。
- **D13 文档**：parity AutoComplete 行重写（把「对齐」的真实边界写清）；
  coverage-audit 补证据；对齐卡 `autocomplete-combobox.md`；06 §6A
  既有行不改。

### 差异 → 任务映射（现状 vs antd）

| # | 差异 | 任务 |
|---|---|---|
| 1 | 默认强制 contains 过滤；antd 默认不过滤 | T2 |
| 2 | 无 OnSearch/OnSelect 参数/OnOpenChange/OnClear 分流 | T2 |
| 3 | 聚焦/点击不开层，仅键入可开 | T1/T2 |
| 4 | 无键盘高亮/↑↓/Enter/Tab/Backfill | T3 |
| 5 | 无选项对象模型（label/value/disabled） | T2 |
| 6 | 行高 30/最大 220/内距 11/无浮层内距圆角阴影 | T4 |
| 7 | 空结果仍开层（Walk：len==0 直接 return，但无 NotFoundContent 语义） | T2/T4 |
| 8 | 选中不触发 OnChanged、回调顺序无定义 | T2 |
| 9 | 示例自造（非官方 demo），spec 固化旧视觉 | T5 |
| 10 | parity 台账把自造语义标成「对齐」 | T6 |

### 工程约束

- 先 RED 后实现；每轮跑聚焦回归，T7 跑全量门禁。
- 禁止示例假交互：审计走真实点击/键入/按键路径。
- 不加新定时器；不引入第三方依赖；不改无关组件。
- 验收优先数值/几何证据（像素 oracle 除外不用截图判定）。
- 每轮把结果追加到 `wg/tasks/autocomplete-antd-parity/progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与任务基线 | 无 | `progress.md`、`coverage-matrix.md`、task spec 登记 |
| T1 | P0 | Input 钩子（OnPointerDown/OnClear） | T0 | `wg/widgets/input.go` + 单测 |
| T2 | P0 | AutoComplete 模型/过滤/开合/回调重写 | T1 | `wg/widgets/autocomplete.go` + 单测 |
| T3 | P0 | 键盘/高亮/backfill/滚入可视区 | T2 | 键盘测试 |
| T4 | P1 | 视觉对齐（浮层/行/空态/禁用） | T2 | 视觉几何测试 |
| T5 | P0 | 示例与 spec 重写（官方 demo 形态） | T2/T3/T4 | `wg/examples/auto-complete/` |
| T6 | P1 | 文档与台账同步 | T5 | parity、coverage、对齐卡 |
| T7 | P0 | §6A 性能探针 + 全量门禁 + 收口 | 全部 | diag 矩阵、全窗审计、四目标、task verify |

---

## 2. 任务详情

### T0 · 规格冻结与任务基线

**目标**：D1–D13 落 `progress.md`；盘点现状（单测/示例/spec/审计模板）；
不写生产代码。

**步骤**

1. 基线：`go test ./wg/widgets -run "TestAntdAutoComplete|TestAutoComplete" -count=1`；
   `go run ./wg/examples/auto-complete --audit` 记录 pages/elements/failed。
2. 建 `coverage-matrix.md`：功能/外观/示例/API 四域逐项标注
   （已覆盖/部分/缺失/错误/N/A）与归属任务。
3. task spec 登记（`wg-gate task new` 已建；specs 指
   `wg/examples/auto-complete/spec.json`）。

### T1 · Input 钩子

**RED**：AutoComplete 需要感知点击与清除，但 Input 当前只有
OnChanged/OnSubmit/OnKey——点击输入框没有外置信号（`controlBase.attach`
覆盖困境见 autocomplete.go Build 注释）。

**GREEN**：
- `OnPointerDown func()`：Pointer Down 分支（`ev.Down()` 后、focus/编辑器
  绑定前）调用；非消费。
- `OnClear func()`：清除图标 Pointer Down 路径，在 `OnChanged("")` 前调用。
- 单测：点击回调恰一次（按下/抬起各一针）；清除回调先于 OnChanged。

### T2 · AutoComplete 重写（combobox 核心）

**RED**（新语义用例逐条先红）：
- `FilterOption nil` 原样全量；`AutoCompleteFilterContains` 按 Value
  大小写不敏感 contains；自定义函数生效；禁用项保留。
- 点击输入框开层（无输入文本也显示全部选项）；开着再点不关。
- 过滤空结果且 NotFoundContent 空 → 不显示浮层；设置后显示空态行。
- 选中 → Value=选项 Value、OnChanged 先于 OnSelect、OnSearch 不触发、
  OnSelect 带 option；重复键入 → OnChanged+OnSearch 各一次。
- AllowClear：点清除 → OnChanged("")+OnSearch("")+OnClear、浮层状态一致。

**GREEN**：
- 结构：持久 `Input`（HitLabel 默认 "input" 不变——审计锚点契约）+
  overlay 浮层；`Open/Close` 状态机（logical open 与可见性分离：
  过滤空结果隐藏但不改变「逻辑开」，翻转才回调 OnOpenChange）。
- 过滤：`filteredOptions()` 按 D3；选项模型 `optionAt`。
- 回调分流按 D6；选中/清除用编辑器 SetValue 同步（光标末尾），保持
  焦点（不重建输入框实例）。
- OnClose 宿主回调复位 handle（沿用现行模式，防 Esc 后打不开）。

### T3 · 键盘/高亮/backfill

**GREEN**：
- `Input.OnKey` 拦截（面板打开时）：↑↓ 移动（环绕+跳禁用+官方 ↑ 起始
  quirk）、Enter/Tab 选中或关层、关闭态 ↑↓/Enter 只开层；不消费键入键。
- 打开/过滤变化时活动项归位（有值→匹配项，无值→-1；或用
  DefaultActiveFirstOption 时→首个可用项）。
- 行高亮原地迁移（active 行 FillHover、其余清底），`Scroll.ScrollTo`
  保证活动行可见；开层有值时定位到匹配行。
- `Backfill`：键盘移动时编辑器临时显示高亮项 Value（不改 Value、
  不触发 OnChanged）；关层/输入复原。
- 测试覆盖：↑↓ 环绕/禁用跳过/↑ 起始=倒数第二/Enter 选中/Tab 同/
  无高亮 Enter 关层/关闭态 Enter 只开层/Backfill 显示与复原。

### T4 · 视觉对齐

**GREEN**：
- 浮层：`Surface` 底 + `Radius.LG` + padding 4 + `ElevationAt(1)` 阴影、
  无边框；宽=输入框宽；列表视口 min(内容高,256) + `Scroll`。
- 行：32 高/5·12 内距/14 字号/22 行高/圆角 4；文字 x=4+12。
- 空态行与禁用项视觉按 D7。
- 测试：行高/浮层几何（宽=输入框宽、高度=min(n,8)*32+8）、
  高亮行像素=FILLHover 合成值、禁用项文字色=TextPlaceholder、
  无选中图标。

### T5 · 示例与 spec 重写

- 段 1「基本使用」：OnSearch 驱动 options（官方 basic：无输入无选项，
  键入后出现 3 条）；spec：`autocomplete-select`（键入过滤词→点第一行→
  回填）。
- 段 2「不区分大小写」：静态 3 选项 + AutoCompleteFilterContains；
  spec：键入 "b" → 只剩 Burns Bay Road（点第一行回填断言）+ 再次点击
  开层按值收窄（exists 选项行数 1）。
- 段 3「键盘操作」：静态选项；spec `key` 动作：focus → down → down →
  enter → 断言输入框回填与浮层关闭。
- 段 4「禁用态」：保留，disabled 不弹层不可聚焦。
- API 表 15+ 行与结构计数同步；README/demo 备注讲清「默认不过滤」。

### T6 · 文档与台账

- `antd-parity.md`：AutoComplete 行重写（combobox 语义全集+不支持项）；
  官方对照行改为「一致（含行高/浮层/键盘）」；旧「空占位」行与输入
  链路行保持有效核对。
- `coverage-audit.md`：AutoComplete 证据更新（审计失败数/单测名）。
- 新对齐卡 `alignment-cards/autocomplete-combobox.md`：D1–D13、
  rc 语义出处、5x 实测记录（默认不高亮/↑ 倒数第二/空结果隐藏/选中后
  按值收窄）。

### T7 · §6A 性能 + 全量门禁

- 探针 `autocomplete-perf-100`（gateprobe）：100 实例 mount/稳态帧/
  键入重绘单帧 P95；过滤 1000 项 ≤16ms。
- 门禁：`go build ./wg/...`、`go vet ./wg/...`、`checkdeps`、
  `go test -count=1 ./wg/...`、wg-diag 全矩阵、全窗真窗审计（窗口数=
  枚举数）、四目标编译；`wg-gate run` 全 PASS 后 `task verify`（探针
  实测）→ 收口；提交等用户授权。

---

## 3. 关键源码依据（antd 5.29.3 / rc-select 14.16.8）

| 语义 | 出处 |
|---|---|
| combobox 映射与 suffixIcon=null | `components/auto-complete/AutoComplete.tsx` |
| 缺省不过滤 | `rc-select Select.tsx` `mergedFilterOption`（undefined+combobox→false） |
| 默认过滤=按 Value 大小写不敏感 contains | `rc-select hooks/useFilterOptions.ts` + `utils/valueUtil.ts includes` |
| 默认不高亮 | `Select.tsx mergedDefaultActiveFirstOption = mode !== 'combobox'`；5x 实测 aria-activedescendant=-1 |
| ↑ 首跳倒数第二 | `OptionList.getEnabledActiveIndex(activeIndex-1,-1)`；5x 实测 |
| 开层按值定位 | `OptionList.tsx` `[open, searchValue]` effect（startsWith） |
| Enter/Tab 语义 | `OptionList.onKeyDown`（有高亮选中；无高亮 onSelectValue(undefined)→关层） |
| 关闭态按键只开层 | `BaseSelect.onInternalKeyDown` 的 mergedOpen 批处理；Selector isValidateOpenKey |
| 点击开关层 | `Selector.onMouseDown`（combobox 开着再点不关） |
| 空结果隐藏（FAQ 对应） | `select/index.tsx` combobox notFoundContent=null + `BaseSelect emptyListContent` |
| 回调分流 | `Select.onInternalSearch`（键入→triggerChange+onSearch；选中不 onSearch）、`useFilterOptions`、`triggerSelect` |
| 视觉 token | `select/style/token.ts`（optionHeight=32、padding 5/12、font 14、line 22、radius 4、active=controlItemBgHover、selectedBg=controlItemBgActive 但 combobox 不选中）+ `style/dropdown.ts`（padding 4、radius 8、boxShadowSecondary） |
| listHeight=256 / listItemHeight=32 | `select/index.tsx` |

## 4. 风险与回退

- 旧 `Suggestions []string` 删除是破坏性变更：仓库内唯一使用点为示例与
  parity 测试，同轮重写；文档 API 表同步。
- `Input.OnPointerDown` 钩子若与既有选择/拖选冲突：钩子非消费、只读，
  放在 Down 分支焦点处理之后，不影响拖选状态机。
- 浮层每键 close+show 可能造成真窗闪烁：仅当过滤结果或空态变化时重建；
  文本未变不重建；高亮迁移零重建。
- `↑` 倒数第二 quirk 照抄；若真窗验收观感不佳，作为已知官方行为记录，
  不自作修正（与 Affix D4 同原则）。
