# AutoComplete 人工对比验收矩阵（T6 收口）

> 基准：antd 5.29.3 `components/auto-complete` + Select/rc-select 14.16.8
> 组合语义 + 5x.ant.design 实测（2026-12-07）。
>
> 状态：`已覆盖`（测试/审计能证明）、`部分`、`缺失`、`错误`（与官方不符）、
> `N/A`（wg 架构无此概念）。每项给出现有证据与归属任务。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 可自由输入文本（combobox） | 已覆盖 | Input 组合，键入即值 | — |
| F2 | 缺省不过滤（antd combobox 默认） | 已覆盖 | FilterOption nil 原样展示；TestAutoCompleteClickOpenAndNoDefaultFilter（键入 zzz 仍 3 项） | T2 |
| F3 | filterOption=true 缺省过滤（Value 大小写不敏感 contains） | 已覆盖 | AutoCompleteFilterContains；TestAutoCompleteFilterOptionContains（b→Burns）；审计小写/大写 b 用例 | T2 |
| F4 | 自定义 filterOption 函数 | 已覆盖 | 同测试（前缀过滤）；官方 demo 形态 | T2 |
| F5 | 点击输入框开层；开着再点不关 | 已覆盖 | Input.OnPointerDown；TestAutoCompleteClickOpenAndNoDefaultFilter；容器级集成测试 | T1/T2 |
| F6 | Esc/外点/选中关层 | 已覆盖 | Dismiss OutsideClick+Esc+KeepAnchor；Test...Backfill（Esc）/SelectCallbacks（选中） | T2 |
| F7 | 过滤空结果且无 NotFoundContent → 不显示浮层 | 已覆盖 | TestAutoCompleteEmptyResultHidesAndNotFound（逻辑开保持+删回复现）；官方 FAQ | T2 |
| F8 | 键盘 ↑↓ 环绕移动（跳禁用） | 已覆盖 | TestAutoCompleteKeyboardNavigation（环绕/禁用跳过） | T3 |
| F9 | ↑ 从无高亮 = 倒数第二（官方 quirk） | 已覆盖 | 同测试；5x 实测复证；审计「↑ 首跳倒数第二项并 Enter 选中」 | T3 |
| F10 | Enter/Tab 选中高亮；无高亮关层；关闭态 Enter 只开层 | 已覆盖 | Test...KeyboardNavigation/EnterWithoutActive；审计「↓↓Enter」「无高亮 Enter 仅关层」 | T3 |
| F11 | 打开/过滤时活动项归位（有值高亮匹配项） | 已覆盖 | 开层有值高亮 startsWith 匹配项；Test...VirtualWindow（Item 0500 高亮滚入） | T3 |
| F12 | 选中回填 Value、焦点保留、浮层关闭 | 已覆盖 | Test...SelectCallbacksAndOrder（focus=input） | T2 |
| F13 | backfill 键盘临时回填 | 已覆盖 | Test...Backfill（悬停不回填/Esc 复原/回填后 Enter） | T3 |
| F14 | onChange：键入/选中/清除，值变才回调 | 已覆盖 | Test...SelectCallbacksAndOrder（同值重选不回调）；AllowClear 序列 | T2 |
| F15 | onSearch：键入触发、选中不触发 | 已覆盖 | 同测试（回调序列无 search 项） | T2 |
| F16 | onSelect(value, option) 选中总是触发 | 已覆盖 | 回调序列 `select:值→Label` | T2 |
| F17 | onOpenChange 开合回调 | 已覆盖 | [true false true] 序列断言 | T2 |
| F18 | allowClear 清除（onClear/onChange/onSearch） | 已覆盖 | Test...AllowClear（clear→changed:""→search:""，不开层）；审计「点清除图标清空文本」 | T2 |
| F19 | 禁用态不可聚焦/不开层 | 已覆盖 | Test...Disabled；disabled-no-op 审计 | — |
| F20 | 选项 label/value 分离 + disabled | 已覆盖 | AutoCompleteOption；视觉测试（禁用行/灰字） | T2 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 浮层：Surface 底/圆角 8/内距 4/阴影/无边框 | 已覆盖 | Test...VisualGeometry（Box 断言）；5x 计算样式实测 | T4 |
| V2 | 选项行 32 高/5·12 内距/14 字号/22 行高/圆角 4 | 已覆盖 | 行 232×32、文字 x=12；字号/行高走 SizeBase token | T4 |
| V3 | active/hover 底 = FillHover（#F5F5F5 等效 / dark 白 8%） | 已覆盖 | 高亮行 Fill=FillHover、非高亮无底；hover→active 原地迁移 | T4 |
| V4 | 无选中态（无 ✓/无选中底色/无加粗） | 已覆盖 | combobox isSelected 恒 false：行无 selected 视觉；视觉测试 | T4 |
| V5 | 禁用项文字 TextPlaceholder | 已覆盖 | 视觉测试断言 | T2/T4 |
| V6 | 空态行（NotFoundContent）样式 | 已覆盖 | 空态行 32 高/padding 12/TextPlaceholder；EmptyResult 测试 | T2/T4 |
| V7 | 列表视口 ≤256 可滚动，高亮自动滚入；1000 项窗口化 | 已覆盖 | Scroll 256+overscan 窗口；Test...ListScroll（偏移 64）/VirtualWindow（12 行/滚动重排） | T3/T4 |
| V8 | 浮层宽=输入框宽 | 已覆盖 | col.Bounds().W=240 | — |
| V9 | 占位文字 TextPlaceholder / 聚焦环（Input 语义） | 已覆盖 | 审计 colorRatio + input-focus | — |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| E1 | 基本使用（OnSearch 驱动选项，官方 basic） | 已覆盖 | 键入「光」生成 3 条（审计 exists×3）；点第二条回填「光光」 | T5 |
| E2 | 不区分大小写（filterOption，官方 non-case-sensitive） | 已覆盖 | 审计小写 b/大写 B 过滤 + autocomplete-select 回填模板 | T5 |
| E3 | 键盘操作可见（↑↓Enter） | 已覆盖 | 审计 key 动作 3 用例（↓↓Enter/↑ quirk/无高亮 Enter） | T5 |
| E4 | 禁用态 | 已覆盖 | disabled-no-op | — |
| E5 | `--audit` 断言真实点击/键入/按键链路 | 已覆盖 | pages=5 failed=0（13 用例）；模板重定位保留 Index | T5 |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | options（label/value/disabled） | 已覆盖 | Options []AutoCompleteOption | T2 |
| A2 | filterOption（true/false/function） | 已覆盖 | nil/AutoCompleteFilterContains/自定义函数 | T2 |
| A3 | onSearch / onChange / onSelect(value,option) | 已覆盖 | 分流与顺序断言 | T2 |
| A4 | onOpenChange / onClear | 已覆盖 | 同上 | T2 |
| A5 | allowClear | 已覆盖 | 同上 | T2 |
| A6 | defaultActiveFirstOption / backfill | 已覆盖 | 默认 false（combobox）；Backfill 测试 | T3 |
| A7 | notFoundContent | 已覆盖 | NotFoundContent 字符串（空=隐藏浮层） | T2 |
| A8 | size/variant/status | 已覆盖 | 字段透传 Input（Input 已有对齐） | T2 |
| A9 | children 自定义输入 / popupRender / 受控 open / virtual=false / getPopupContainer / onPopupScroll / RTL | N/A | wg 无对应架构，如实标注不支持 | — |
| A10 | 虚拟滚动 | 已覆盖 | 1000 项窗口化（Scroll.OnScroll+占位，rc-virtual-list 同款）；不可关闭 | T3 |
