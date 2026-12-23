# Dropdown antd 对齐（现有实现收口 + 全量 API）· 组件开发计划

> 状态：进行中（T0 已冻结基线；实现与验证按 T 推进）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/dropdown.go`（新增 `dropdown_button.go`：Dropdown.Button）
>
> 关联：`wg/widgets/menu.go`（MenuItem 数据模型）、`wg/overlay/{host.go,place.go}`、
> `wg/widgets/control.go`（焦点/点击链路）、`wg/theme/theme.go`（PrimaryBg/PrimaryBgHover/TextDisabled）、
> `wg/examples/dropdown/{main.go,spec.json,spec.dark.json}`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/dropdown.md`（新）
>
> 基准：**antd 5.29.3** `components/dropdown/{dropdown.tsx,dropdown-button.tsx,
> index.zh-CN.md,style/index.ts,style/status.ts,demo/*}` +
> `rc-dropdown@4.2.1`（`es/Dropdown.js`、`es/placements.js`、`es/Overlay.js`、`es/hooks/useAccessibility.js`）+
> `components/_util/placements.ts` + `components/style/{placementArrow.ts,roundedArrow.ts}` +
> `components/menu/style`（经 Dropdown style 引用）。数值以本地 UMD（antd@5.29.3 + React18 + dayjs +
> reset.css，file://，`.cache/antd-dropdown/umd/measure.html`，无头 Edge `--dump-dom`，2026-12-22）实测。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/dropdown.go`（现状：仅 hover 触发 + 固定 BottomStart + 单层 Items 行 32/gap2；
   Close() 因 `hide(nil)` 解引用 ctx 实际不可用）；
3. `wg/widgets/menu.go` 的 `MenuItem`（共享结构：Key/Label/Icon/Children/Group）与
   `attachKeyboard`（纵向菜单键盘先例）；
4. `wg/overlay/{host.go,place.go}`（Entry/Resolve/DismissOutsideKeepAnchor/PointAnchor/PlacementPoint）；
5. `wg/widgets/control.go`（controlBase.attach / tapHandlerPressed / RetargetAnchors）；
6. `docs/wg-engine/alignment-cards/descriptions.md` 与 `drawer.md`（逐项 API 对照卡样板）；
7. `wg/examples/dropdown/`（旧 1 卡 2 用例，均为旧 hover 语义）。

### 官方 UMD 实测基线（antd 5.29.3，light；关键数值）

`getDesignToken`：

| token | light | dark |
|---|---|---|
| colorBgElevated | `#ffffff` | `#1f1f1f` |
| colorText | `rgba(0,0,0,.88)` | `rgba(255,255,255,.85)` |
| colorTextDisabled (**= colorTextQuaternary**) | `rgba(0,0,0,.25)` | `rgba(255,255,255,.25)` |
| colorTextDescription | `rgba(0,0,0,.45)` | `rgba(255,255,255,.45)` |
| colorFillTertiary (`controlItemBgHover`) | `rgba(0,0,0,.04)` | `rgba(255,255,255,.08)` |
| colorPrimaryBg (`controlItemBgActive`) | `#e6f4ff` | `#15325b` |
| colorPrimaryBgHover (`controlItemBgActiveHover`) | `#bae0ff` | `#15417e` |
| colorError | `#ff4d4f` | `#dc4446` |
| colorSplit | `rgba(5,5,5,.06)` | `rgba(253,253,253,.12)` |
| colorTextLightSolid | `#fff` | `#fff` |
| borderRadiusLG / SM / borderRadius | 8 / 4 / 6 | 同 |
| paddingXXS / marginXXS | 4 | 4 |
| fontSize / fontSizeSM / fontSizeIcon | 14 / 12 / 12 | 同 |
| lineHeight | 1.5714（22px @14） | 同 |
| sizePopupArrow | 16 | 16 |
| boxShadowSecondary | `0 6px 16px 0 rgba(0,0,0,.08), 0 3px 6px -4px rgba(0,0,0,.12), 0 9px 28px 8px rgba(0,0,0,.05)` | 同 |

面板/菜单（实测）：

- menu 根：padding **4**，背景 `colorBgElevated`，圆角 **8**，无边框，字体 14/22，
  阴影 `boxShadowSecondary`（三层；wg 单层 `Elevation[1]` 近似，与既有浮层同口径）；
  `max-height: 100vh; overflow-y: auto`（纵向菜单超高滚动，见 D12 已知差异）。
  `:empty` → padding 0、无阴影。
- 菜单项 li：高 **32**（padding **5px 12px** + 行高 22），圆角 **4**，font 14/22；
  行间无 gap（旧 wg gap 2 造成 +2px）；宽度铺满菜单内容宽（menu 内距 4 后的宽度）。
  普通项 hover/active 底 `controlItemBgHover`（= FillHover）。
- 项图标包裹：min-width **14**、右侧 margin **8**、font-size **12**（图标 12×12）。
- extra：`margin-inline-start:auto`、`padding-inline-start:16`、font-size **12**、颜色
  `colorTextDescription`；带 extra 的 title-content 为 inline-flex align-center 100%。
- 禁用项：文字 `colorTextDisabled`、cursor `not-allowed`、hover 不变底色/文字；
  **danger + disabled** 也是 disabled 色（disabled 覆盖 danger）。
- danger 项（非禁用）：文字 `colorError`；hover 文字 `colorTextLightSolid`(#fff)、
  底 `colorError`。
- 选中项（`menu.selectable=true` 且 key 在 selectedKeys）：文字 `colorPrimary`、
  底 `colorPrimaryBg`；hover 底 `colorPrimaryBgHover`。`selectable&&multiple` 时点项不关层。
- 分割线：高 **1**、上下 margin **4**（总占 9）、底 `colorSplit`。
- 分组：`item-group-title` 高 32、padding **5px 12px**、文字 `colorTextDescription`、
  font 14/22；组列表左右 margin **8**，组内 item 宽度=菜单内容宽−16，item 样式同普通项。
- 子菜单标题：padding **5px 12px 5px 12px** + 右 padding **24**（箭头让位），圆角 4；
  右侧箭头 absolute 右 **8**、图标 12、颜色 `colorIcon`（选中子项时标题文字
  `colorPrimary`；禁用标题/箭头 `colorTextDisabled`）。子面板与根菜单同视觉（padding4/
  radius8/阴影），右侧弹出。

定位/箭头（实测）：

- 六向：`bottomLeft`（默认）/`bottom`/`bottomRight`/`topLeft`/`top`/`topRight`；
  default rtl 才 bottomRight（wg 无 rtl）。无箭头垂直间距 **4px**（marginXXS）；
  有箭头垂直间距 **12px**（4 + sizePopupArrow/2=8）：弹层主体相对锚点上下留
  12（箭头凸出 8px 占位）。
- `arrow=true`：箭头盒 16×16，可见形状宽 16、高 8（圆角三角形 clip-path，
  顶点圆角 2、底角圆角 4），底/上边贴面板边缘并向外凸出 8px；颜色 `colorBgElevated`。
  水平位置：Left → 距左 **12**；Right → 距右 **12**；Center → 面板水平居中；
  即箭头尖端距左/右 20px。
- `arrow={{pointAtCenter:true}}`：保持箭头边距 12，但**平移面板**使箭头尖端指向
  锚点中心：Left `x = anchorCenter.x - 20`、Right `x = anchorCenter.x + 20 - panelW`；
  Center 不变（面板居中时箭头即指向中心）。
- `autoAdjustOverflow`（默认 true）：溢出翻转 → 挤压；false 时保持首选方位不翻转/
  不挤压（rc-trigger overflow adjustX/adjustY false）。
- `minWidth` 拉伸：非 contextMenu（alignPoint=false）时弹层宽度 **min-width = 触发元素宽**
  （`stretch: 'minWidth'`）；内容自然宽更大取内容宽；contextMenu 不拉伸。
- contextMenu：`trigger=['contextMenu']` 作为触发动作，`alignPoint=true`：菜单以鼠标点
  为锚（`PlacementPoint`），不拉伸最小宽；缺省 hideAction=`['click']`（左键/外点关闭）。
- 受控 open：`open` 为受控值；`onOpenChange(open, {source:'trigger'|'menu'})`；
  菜单项点击时（除非 `menu.selectable && menu.multiple`）发 `source:'menu'` 的关闭。

Dropdown.Button（实测）：

- Space.Compact：`display:flex`，两按钮相邻；左按钮 `margin-right:-1px`、圆角
  `6px 0 0 6px`、paddingInline 15；右按钮 32×32（icon-only，padding 0）、圆角
  `0 6px 6px 0`；总宽 = 左宽 + 26（左+32−1）；高同 Button（默认 32）。
- 默认 placement：**bottomRight**（Dropdown 是 bottomLeft）；默认右侧图标
  `EllipsisOutlined`（wg 内置 `more` 三点图标近似）；`disabled` 同时禁用左右两钮
  （antd 将 disabled 透传给右上触发器子节点）；`loading` 只作用于左按钮（右钮不转）。

### 官方 API 全量处置（仅 CSS 类/DOM 类属性与富 Node 记 N/A）

**Dropdown props**

| 官方 | wg | 处置 |
|---|---|---|
| children: ReactNode | `Child ui.Widget` + `NewDropdown(child, items...)` | ✅ 仅单个触发控件；富 Node 触发内容由子控件表达 |
| menu: MenuProps | `Items []*MenuItem` + `Selectable/Multiple/SelectedKeys/DefaultSelectedKeys/OnClick/OnSelect` | ✅ Dropdown 相关子集（见下 Menu 子集表）；余见 Menu 行 |
| trigger: ('click'\|'hover'\|'contextMenu')[]，默认 `['hover']` | `Trigger []DropdownTrigger`（nil=hover；`DropdownHover`/`DropdownClick`/`DropdownContextMenu`） | ✅ 可组合 |
| placement，默认 `bottomLeft` | `Placement DropdownPlacement`（零值 `DropdownBottomLeft`） | ✅ 六向（Dropdown.Button 默认 bottomRight） |
| arrow: boolean \| {pointAtCenter}，默认 false | `Arrow bool` + `ArrowPointAtCenter bool` | ✅ 视觉箭头 + 面板平移 |
| autoAdjustOverflow，默认 true | `AutoAdjustOverflow *bool`（nil=true） | ✅ overlay Entry 新增不调整选项（false 保留首选位置） |
| autoFocus，默认 false | `AutoFocus bool` | ✅ 打开后聚焦菜单根，↑↓/Enter/Esc 键盘可达 |
| disabled | `Disabled bool` | ✅ 禁触发（含 contextMenu）；*Button 子控件同步禁用外观 |
| open | `Open *bool` | ✅ 受控：触发器只回调 OnOpenChange；Build 后按 Open 同步浮层 |
| onOpenChange(open, info.source) | `OnOpenChange func(open bool, source DropdownOpenSource)`（`DropdownSourceTrigger`/`DropdownSourceMenu`） | ✅ 触发/外部/Esc=trigger；菜单项点击=menu（按源码；docs 表述以源码为准） |
| destroyOnHidden，默认 false | `DestroyOnHidden bool` | ✅ 语义等价：内置菜单无隐藏 DOM 状态，关闭即销毁、重开按当前状态重建；显式 true 同为重建（无可见差异） |
| destroyPopupOnHide（废弃别名） | — | ✅ 等价 `DestroyOnHidden`（不单列字段） |
| mouseEnterDelay，默认 0.15s | `MouseEnterDelay *time.Duration`（nil=150ms） | ✅ hover 开层延迟；0 立即 |
| mouseLeaveDelay，默认 0.1s | `MouseLeaveDelay *time.Duration`（nil=100ms） | ✅ hover 关层延迟（含移入浮层取消/移出浮层重启） |
| popupRender / dropdownRender(menus) | — | N/A：富 Node 渲染函数 |
| overlay（废弃，ReactElement/func） | — | N/A：富 Node 自定义浮层（wg 菜单模型） |
| visible / onVisibleChange（废弃别名） | — | ✅ 等价 `Open`/`OnOpenChange`（不单列字段） |
| getPopupContainer | — | N/A：DOM 挂载容器（wg 浮层恒挂视口层） |
| align | — | N/A：DOM/rc-trigger 底层对齐参数（wg 由 placement+autoAdjustOverflow 求解） |
| forceRender | — | N/A：DOM 预渲染挂载语义（wg 命令式 Show 即时构建） |
| prefixCls / className / rootClassName / overlayClassName / overlayStyle / openClassName / transitionName | — | N/A：CSS 类/内联样式/动效类名（wg 无 CSS 类体系、无浮层过渡动画） |
| 语义 DOM 槽（classNames/styles） | — | N/A：CSS 类挂点；wg 用命中锚 `dropdown-menu`/`dropdown-item`/`dropdown-arrow`/`dropdown-group-title`/`dropdown-divider`/`dropdown-button` 承载审计定位 |

**MenuProps 子集（Dropdown 菜单配置）**

| 官方 MenuProps | wg | 处置 |
|---|---|---|
| items: ItemType[] | `Items []*MenuItem` | ✅ 字段见下 Item 表 |
| selectable，默认 true（Dropdown 强制 false 除非 menu.selectable=true） | `Selectable bool`（默认 false，对齐 Dropdown OverrideProvider） | ✅ true 启用选中样式与点击选择 |
| multiple | `Multiple bool` | ✅ 多选切换；selectable&&multiple 点项不关层 |
| selectedKeys | `SelectedKeys []string` | ✅ 受控选中键（非 nil 由外部维护；nil 用内部状态） |
| defaultSelectedKeys | `DefaultSelectedKeys []string` | ✅ 首次初始化内部选中集 |
| subMenuOpenDelay / subMenuCloseDelay（默认 0.1s） | `SubMenuOpenDelay`/`SubMenuCloseDelay *time.Duration` | ✅ 子菜单悬停延迟（nil=100ms） |
| onClick({key,...}) | `OnClick func(key string)`（既有） | ✅ 项点击回调（子菜单项亦触发） |
| onSelect/onDeselect | `OnSelect func(key string, selected bool)` | ✅ 选中/取消回调 |
| mode | — | ✅ 固定 `vertical`（antd Dropdown OverrideProvider 强约束；非 vertical 官方仅告警） |
| expandIcon / overflowedIndicator / theme / inlineCollapsed / inlineIndent / openKeys / defaultOpenKeys / forceSubMenuRender / triggerSubMenuAction / onOpenChange | — | 覆盖/样式/非 Dropdown 路径：见对齐卡已知边界（弹出式子菜单由 hover 驱动；wg 不做 inline 折叠/溢出门控） |

**Item 类型（MenuProps.items[]）**

| 官方字段 | wg `MenuItem` | 处置 |
|---|---|---|
| key / label（string） | `Key` / `Label string` | ✅ 富 label（ReactNode）N/A |
| icon（ReactNode） | `Icon string`（内置图标名） | ✅ 富 icon N/A |
| extra（ReactNode，5.21+） | `Extra string` | ✅ 文本（富 extra N/A）；右侧 16 前距/12 字号/描述色 |
| danger | `Danger bool` | ✅ 红字 + hover 红底白字 |
| disabled | `Disabled bool` | ✅ 置灰 + not-allowed + 不可点/不可选中 |
| type: 'divider' | `Divider bool` | ✅ 1px Split + 上下 4 |
| type: 'group' + children | `Group bool` + `Children []*MenuItem` | ✅ 组标题 32/5·12/描述色 + 列表左右 8 |
| SubMenu（children 非空） | `Children []*MenuItem` | ✅ 右侧弹出子面板（hover 延迟/多层/禁用不展开） |
| 富 children / ReactNode 全类 | — | N/A：富 Node（wg 用 `ui.Widget` / 文本字段） |

**Dropdown.Button props**

| 官方 | wg | 处置 |
|---|---|---|
| children | `Text string`（`NewDropdownButton(text, items...)`） | ✅ 左侧按钮文字 |
| type，默认 default | `Type ButtonType` | ✅ 透传 Button（default/primary/dashed/link/text） |
| size，默认 middle | `Size ui.Size`（零值 `ui.SizeMedium`） | ✅ 透传 Button（middle/small/large） |
| danger | `Danger bool` | ✅ 透传两按钮 |
| loading: boolean \| {delay, icon} | `Loading bool` + `LoadingDelay time.Duration` + `LoadingIcon *Icon` | ✅ 左按钮加载态（右按钮不加载）；富 icon 用 `*Icon` 表达 |
| disabled | `Disabled bool` | ✅ 左按钮禁用 + 右上触发器禁用（两钮均置灰） |
| icon（右侧图标） | `Icon string`（默认 `more` ≈ EllipsisOutlined） | ✅ 内置图标名；富 icon N/A |
| onClick | `OnClick func()` | ✅ 左按钮点击 |
| buttonsRender | — | N/A：富 Node 渲染函数 |
| menu / 其余 Dropdown props | 同名字段（`Items/OnMenuClick/Trigger/Placement/Arrow/ArrowPointAtCenter/AutoAdjustOverflow/AutoFocus/Open/OnOpenChange/Disabled/Selectable/Multiple/SelectedKeys/DefaultSelectedKeys/MouseEnterDelay/MouseLeaveDelay`） | ✅ 与 Dropdown 同语义；`Placement *DropdownPlacement`（nil→bottomRight） |
| href / htmlType / title | — | N/A：DOM 锚点/表单原生属性（wg Button 无 DOM/表单提交） |
| 其余 Button props（shape/ghost/block/iconPosition/wave 等） | — | 走 `widgets.Button` 既有 API；Dropdown.Button 只暴露上表组合所需字段（对齐卡如实标注） |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 触发模型**：`Trigger` 为集合（nil=hover）；hover 默认进入等待 150ms 后开、
  离开等待 100ms 后关；指针从触发元素移向浮层期间浮层根 Enter 取消关闭、根 Leave
  重启关闭。click 在触发元素左键抬起（tap 完成）toggle；contextMenu 右键 down 立即
  以指针点为锚打开（默认 hideAction=click：左键/外点关闭）。disabled 时所有触发无效。
- **D2 浮层生命周期**：浮层仍由 overlay.Host 管理（BandPopup）；关闭策略
  `DismissOutsideClick | DismissEsc | DismissAnchorGone`，click/hover 触发加
  `DismissOutsideKeepAnchor`（触发器自身点击由组件 toggle，不被当外部点击关掉）；
  contextMenu 不加 KeepAnchor（右键/左键按点重开或关闭）。`Show`/`ShowAt`/`Close`/
  `IsOpen` 保留；`Close()` 修复为历史宿主句柄关闭（不再解引用 nil ctx）。
- **D3 受控 Open**：`Open != nil` 时实际开合由 `*Open` 决定；触发/菜单点击只调用
  `OnOpenChange` 并 MarkDirty 请求重建，Build 登记 AfterLayout 钩子按 `*Open` 与当前
  浮层状态同步（开/关/改锚）；未更新的受控值不会改变界面（overlay-open demo 语义）。
  不受控时内部直接开关。
- **D4 定位/几何**：六向映射 overlay 六向；offset：无箭头 4px，有箭头 12px（底/顶同
  正距离）；`AutoAdjustOverflow=false` 时 overlay.Entry 新增 `NoAdjust`（不做翻转/挤压）；
  非 contextMenu 弹层构建宽度 = max(内容自然宽, 触发节点宽)（min-width 拉伸）；
  contextMenu 用 `PointAnchor` + `PlacementPoint`（点+offset），不拉伸；
  autoAdjustOverflow 默认 true 走现有 Resolve。`autoFocus` 不改变定位。
- **D5 箭头**：`Arrow=true` 渲染 16×8 可见形状（内置 Path 近似 antd 圆角三角）凸出
  面板边缘 8px；`ArrowPointAtCenter` 时按 antd 公式平移面板（Left x=anchorCenter−20 /
  Right x=anchorCenter+20−panelW）。箭头不参与命中（无 hit）。面板阴影仍单层
  `Elevation[1]`（既有浮层口径；箭头阴影不单画，记为近似）。
- **D6 菜单视觉/结构**：按实测：menu padding4/radius8/Elevated/阴影/[空态无内距无阴影]；
  item 高32/padding 5·12/radius4/无行间 gap/宽铺满内容宽；icon 槽 14+右距8/图标12；
  extra 右对齐 16 前距/12 字/描述色；group title 32/5·12/描述色 + 组列表左右 8；
  divider 1px + 4 上下；禁用/危险/选中（PrimaryBg/PrimaryBgHover）按实测；hover 原地
  刷背景（danger 同步刷文字/图标色，不重建）。面板宽度=内容自然宽与触发宽取大。
  **新增主题 token** `Color.PrimaryBg`/`Color.PrimaryBgHover`/`Color.TextDisabled`
  （light/dark 按 antd 实测值；不改既有 token 语义）。
- **D7 项交互**：左键 down 即触发（沿用既有可靠路径，audit click down/up 均命中）；
  禁用项吞点击不回调、不 hover；点击项回调 `OnClick(key)`（selectable 时先更新内部
  选中并回调 `OnSelect`），随后（非 selectable&&multiple）发出 `OnOpenChange(false,
  DropdownSourceMenu)` 并关闭。菜单空白/padding 点击不关闭（浮层矩形内）。
  hover 高亮：普通/选中/危险按 antd CSS；disabled 无高亮。
- **D8 子菜单**：MenuItem.Children 非空且非 Group 即子菜单；标题右侧箭头，hover 延迟
  100ms 弹出右侧子面板（`overlay.PlacementRightStart`，同菜单视觉，独立浮层 entry，
  锚定标题行节点）；指针在父/子面板间移动用延迟关闭保护；多层递归；禁用标题不展开；
  子项点击作用于同一 Dropdown 回调/选中/关闭规则；根关闭时关闭全部子面板；
  含选中孙项的父标题文字 Primary（submenu-selected）；子面板宽度按子内容自然宽
  （不继承触发宽）。子面板内各项 hover/press 同根菜单。
- **D9 键盘/焦点**：菜单根持焦点（`input.FocusNode`）；`AutoFocus=true` 打开后聚焦
  菜单根；↑↓ 在可见可交互顶层项间移动（跳过分隔线/分组标题/禁用；子菜单打开时
  进入子项？最小实现：Root 层级上下移动 + 子菜单内上下移动；→ 展开子菜单/← 关闭），
  Enter 激活一项（规则同点击），Esc 关闭并把焦点还给触发控件（controlBase 暴露
  focusNode 接口）。聚焦项视觉 = 菜单项 hover 底（antd `-active` 同底），菜单不重建
  整页（仅浮层 Refresh/原地画）。Tab/无 autoFocus 时焦点保持在触发元素；打开状态
  下 Esc 由浮层 DismissEsc 兜底（点击外点/焦点不在菜单也关闭，还原触发控件焦点）。
- **D10 可选状态**：`Selectable` 默认 false（对齐 Dropdown OverrideProvider）；
  `SelectedKeys` 非 nil 为受控选中集（显示取它，点击仍回调 OnSelect/OnClick）；
  nil 时内部集合由 `DefaultSelectedKeys` 初始化并随点击更新（单选替换、多选翻转）；
  `selectedKey` 影响项样式与子菜单父标题高亮；`selectable&&multiple` 点击不关层。
- **D11 Dropdown.Button**：组合标准 `widgets.Button`：左按钮文字/类型/尺寸/危险/
  加载/禁用/OnClick；右按钮 icon-only 32×32（默认 `more`），由 Dropdown 驱动触发；
  compact 布局横排 gap0、左 margin-right −1、分角圆角（左 TL/BL 6，右 TR/BR 6）；
  默认 placement=bottomRight（显式 `Placement` 覆盖）；disabled 同步两钮；loading
  只在左钮；`Type/Size/Danger` 双钮继承。字段语义同 Dropdown（见 API 表）。
- **D12 已知差异（如实入卡）**：无 popup 入场/退场动效（wg overlay 无过渡通道）；
  `boxShadowSecondary` 三层 → `Elevation[1]` 单层 + 箭头无独立阴影；超高菜单不实现
  `max-height:100vh + overflow-y:auto` 内部滚动（vc-popup 溢出由 placement 挤压；
  留待统一滚动能力）；`SubMenu` 仅 hover 弹出（无 inline 折叠/受控 openKeys）；
  MenuProps 仅实现与 Dropdown 相关的子集；文本行高按 wg 1.5 而非 antd 1.5714
  （既有全局差异）；`destroyOnHidden=false` 与 wg 关闭即销毁在内置菜单无可观察差异。
- **D13 性能**：菜单构建 O(项数)；hover 原地刷不重建；100 实例批量与打开/稳态/
  失效重绘进 §6A 探针（gateprobe）；探针源码随本任务同步注册 `gate.probes.json`。
- **D14 示例/审计**：官方 18 demo 映射（见 coverage-matrix）；每卡对应 spec 段名；
  spec 断言数值几何（面板/行/内距/箭头/分组缩进/额外项/下拉按钮几何）、像素色
  （Elevated/Split/PrimaryBg/Primary/Error/disabled 文字/Dark 抽样）、交互
  （hover 延迟/取消、click toggle、右键点在指针、disabled 无操作、danger/disabled/
  selectable/多选/分组/子菜单/受控 open/Dropdown.Button/loading）。
- **D15 示例数据唯一**：卡内状态文本/目标唯一，跨用例 `closeOverlays`（浮层纪律）；
  audit 采样用既有 `overlay/geometry/colorRatio/text/sideIn/vAlign/color` 断言，
  不改 audit 引擎（除非发现缺口另登记）。
- **D16 全量门禁**：按 AGENTS.md：build/vet/checkdeps/test ./wg/...、wg-diag 全矩阵、
  全功能窗浅色 110 + 暗色 15 审计、§6A、四目标交叉编译、diff 检查；任务
  `verify → run → close` 后等提交授权。

### 差异 → 任务映射（现状 vs antd）

| # | 差异（antd → wg 旧） | 任务 |
|---|---|---|
| 1 | 默认 hover 开层延迟 150ms / 关层 100ms；旧立即开、Leave 150ms | T2 |
| 2 | hover 仅 Leave 定时；移入浮层/移出浮层不闭环 | T2 |
| 3 | 点击触发缺失 toggle/外点关闭/Esc | T2/T1 |
| 4 | contextMenu 右键触发/指针锚/ PlacementPoint | T2/T1 |
| 5 | 仅 BottomStart；六向 + offset 4/12 缺失 | T2/T1 |
| 6 | min-width 拉伸触发宽缺失（panel 仅内容宽） | T2 |
| 7 | arrow / pointAtCenter 缺失 | T3 |
| 8 | autoAdjustOverflow / 不翻转选项缺失 | T2/T1 |
| 9 | open 受控 / onOpenChange(source) / 菜单来源关闭缺失 | T2 |
| 10 | disabled 触发缺失（含子 Button 外观） | T2 |
| 11 | autoFocus/键盘/焦点归还缺失 | T4 |
| 12 | 菜单项行高 32/gap2/内距 10/宽固定 → padding5·12/gap0/整行/radius4 | T3 |
| 13 | icon 14/间距 4 → 槽14+距8/图标12 | T3 |
| 14 | extra 缺失 | T3 |
| 15 | disabled/danger 项缺失（含 danger hover 红底白字） | T3 |
| 16 | divider 缺失 | T3 |
| 17 | group 标题/分组缩进缺失（MenuItem.Group 未在 Dropdown 生效） | T3 |
| 18 | 子菜单右侧弹出/嵌套/禁用/父项高亮缺失 | T4 |
| 19 | selectable/multiple/selectedKeys/defaultSelectedKeys 缺失 | T4 |
| 20 | 面板旧 Surface/Radius.Base/内距4 + 阴影 Elevation[1] → Elevated/Radius.LG/Shadow/Elevation | T3 |
| 21 | 主题缺 PrimaryBg/PrimaryBgHover/TextDisabled（暗色选中色） | T0/T3 |
| 22 | ShowAt 用于 Table 无 Child；Close() 解引用 nil ctx 崩溃 | T2 |
| 23 | Dropdown.Button 缺失（组合/几何/loading/disabled/默认 bottomRight） | T5 |
| 24 | 示例仅 1 卡/2 用例；spec.dark 旧选中色 | T6 |
| 25 | 文档台账 Dropdown 行「对齐」名不副实 | T7 |

### 工程约束

- 先 RED 后实现（每批新测试先失败再修绿）；每轮聚焦回归，末尾跑全量门禁。
- 不加新定时器通道（复用 uiTimer/PostUI 纪律）；不引三方依赖；不改无关组件。
- 验收优先数值/几何/像素证据；UI 终验由用户真窗操作。
- 每轮把结果追加到 `progress.md`；问题登记 `issues.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | 本文件、progress、coverage-matrix、issues；任务建档 |
| T1 | P0 | 引擎/主题最小扩展 | T0 | overlay.Entry.NoAdjust/NoAdjustOverflow；theme PrimaryBg/PrimaryBgHover/TextDisabled |
| T2 | P0 | Dropdown 核心重写（触发/受控/定位/生命周期） | T1 | widgets/dropdown.go、menu.go（MenuItem 扩展） |
| T3 | P0 | 菜单项/面板视觉与交互（组/分隔/extra/危险/禁用/选中） | T2 | widgets/dropdown.go |
| T4 | P0 | 子菜单/键盘焦点/可选多选 | T3 | widgets/dropdown.go、control.go（focusNode） |
| T5 | P0 | Dropdown.Button 组合 | T3 | widgets/dropdown_button.go、button 分角/overlap |
| T6 | P0 | 示例与 spec（官方 demo 映射 + 真窗断言） | T2–T5 | examples/dropdown/{main.go,spec.json,spec.dark.json} |
| T7 | P1 | 单测/像素/主题/§6A 探针 | T2–T5 | widgets/dropdown_test.go、dropdown_visual_test.go、probe |
| T8 | P1 | 文档台账与对齐卡 | T6 | antd-parity、coverage-audit、alignment-cards/dropdown.md、README |
| T9 | P0 | 全量门禁与收口 | 全部 | 真窗复验 → verify → wg-gate run → close → commit-ready |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

- 基线：`go test ./wg/widgets -run TestDropdown -count=1`（2 条 PASS：hover 像素、
  hideTimer 投递）；`--selfcheck` demos=1 apiRows=3 nodes=92；`--audit` pages=1 failed=0。
- UMD 实测固化（见上）；写 plan/coverage-matrix/issues/progress；建 task。

### T1 · 引擎/主题最小扩展

- overlay.Entry 增加 `NoAdjust bool`（=false 时 relayout/SyncAnchors 用 `Place` 不做
  Resolve 翻转/挤压）；不改既有调用行为（默认 false）→ 单测。
- theme.ColorTokens 增加 `PrimaryBg`/`PrimaryBgHover`/`TextDisabled`，Light/Dark 按
  antd 5.29.3 实测（`#e6f4ff/#bae0ff/#bfbfbf`；`#15325b/#15417e/#575757`）；seed 映射
  colorPrimaryBg/colorPrimaryBgHover/colorTextDisabled；theme_test 断言。
- controlBase 暴露 `focusNode()` 存取（供 Dropdown 归还焦点）。

### T2 · Dropdown 核心重写（触发/受控/定位/生命周期）

- 字段：Trigger/Placement/Arrow/ArrowPointAtCenter/AutoAdjustOverflow/AutoFocus/
  Disabled/DestroyOnHidden/Open/OnOpenChange/MouseEnterDelay/MouseLeaveDelay/
  SubMenuOpenDelay/SubMenuCloseDelay/Selectable/Multiple/SelectedKeys/
  DefaultSelectedKeys/OnSelect/OnClick/Items/Child；方法 Show/ShowAt/Close/IsOpen。
- 触发：hover 延迟开/关 + 浮层根 Enter/Leave 取消/重启（uiTimer/PostUI）；click
  toggle（保留子控件既有 handler，左键 up 后 toggle）；contextMenu 右键 down 以
  ev.PosRoot 点锚打开；disabled 空操作；trigger 集合可组合。
- 定位：六向映射 + 4/12 offset + minWidth 拉伸（非 contextMenu）+ PointAnchor/
  PlacementPoint + AutoAdjustOverflow + ArrowPointAtCenter 平移公式。
- 生命周期：handle 跨重建稳定；Build 时 RetargetAnchors(oldChild→newChild)；
  Dismiss 位组合；OnClose 复位（handle/timers/submenus）并按来源回调 OnOpenChange；
  受控 Open 经 AfterLayout 同步；Close() 用保存的宿主关闭。
- RED：hover 延迟/取消/移出浮层、click toggle、右键点锚、六向/offset/不调整/
  拉伸、受控 open 拒绝关闭、菜单点击 source、Close 不 panic。

### T3 · 菜单项/面板视觉与交互

- 主题 token（Elevated/LG/阴影/FillHover/PrimaryBg/PrimaryBgHover/TextDisabled/
  Danger/Description/Split）；MenuItem 增 Disabled/Danger/Divider/Extra。
- 面板：padding4/radius8/Elevated/阴影/空态；宽度=max(自然内容宽, minW)；行宽铺满。
- 行：高32/内距5·12/radius4/图标槽/extra/禁用/危险 hover/选中/分隔线/分组标题与
  缩进 8；hover 原地刷（danger 同步文字与图标色）；点击 down 即执行（disabled 吞）。
- spec 断言面板/行/组/extra/divider 几何与颜色（light/dark 抽样）。
- RED：面板宽/行高/gap0/内距、extra 右推 16、分隔线占 9、分组缩进、危险 hover 红底白字、
  暗色选中 PrimaryBg。

### T4 · 子菜单/键盘焦点/可选多选

- 子菜单：右侧弹出（PlacementRightStart，锚子菜单标题行），延迟开/关 100ms
  （可调指针），递归多层，disabled 不展开，点击项走统一回调/关闭，根关闭全关，
  submenu-selected 高亮，子面板宽度内容自然宽。
- 键盘：菜单根 FocusNode + Key 处理（↑↓ 可见项移动跳禁/分隔/组标题；→/← 展开/
  收起子面板；Enter 激活；Esc 关闭归还触发控件焦点）；autoFocus 打开后聚焦菜单；
  焦点项视觉同 hover 底。
- 可选：Selectable/Multiple/SelectedKeys/DefaultSelectedKeys/OnSelect；单选替换、
  多选翻转、受控集合只读显示；selectable&&multiple 点项不关层。
- RED：子菜单 hover 弹出与点击、禁用子菜单不弹、嵌套、父标题高亮、键盘移动/回车/
  Esc 焦点归还、autoFocus、多选不关层、默认选中。

### T5 · Dropdown.Button

- `NewDropdownButton(text string, items ...*MenuItem) *DropdownButton`；字段：
  Text/Type/Size/Danger/Loading/LoadingDelay/LoadingIcon/Disabled/Icon/OnClick/
  Items/OnMenuClick/Trigger/Placement/Arrow/ArrowPointAtCenter/AutoAdjustOverflow/
  AutoFocus/Open/OnOpenChange/Selectable/Multiple/SelectedKeys/DefaultSelectedKeys/
  MouseEnterDelay/MouseLeaveDelay/SubMenuOpenDelay/SubMenuCloseDelay/DestroyOnHidden。
- 组合：左按钮 + 右侧 Dropdown 触发器（icon-only 32×32，默认 more）；分角圆角
  6/0/6；左按钮 margin-right −1 重叠；默认 placement bottomRight；disabled 双钮；
  loading 仅左钮；Type/Size/Danger 共享；右键/点击触发同上。
- RED：总宽=左+31、重叠 1、分角圆角、右钮 32 宽、默认 bottomRight、disabled 双禁用、
  loading 仅左钮且点击无效、OnClick 左钮、菜单点击 OnMenuClick。

### T6 · 示例与 spec

- 官方 18 demo 映射（详见 coverage-matrix）：基本 / 弹出位置 / 箭头 / 箭头指向 /
  触发方式 / 右键菜单 / 多级菜单 / 菜单隐藏方式 / 带下拉框的按钮 / 加载中状态 /
  菜单可选选择 / 额外节点（并入基本或独立）；N/A：扩展菜单（popupRender）、
  render-panel、icon-debug、sub-menu-debug、menu-full（由基本/分组/子菜单覆盖）。
- 页面用真实触发路径（hover/click/right button/真实菜单项点击）；状态文本唯一。
- spec.json 每段用例覆盖几何/像素/交互；spec.dark.json 暗色抽样（面板 Elevated /
  选中 PrimaryBg / danger 色）；
- `go run ./wg/examples/dropdown --audit` PASS、`--selfcheck` ok。

### T7 · 单测/像素/主题/§6A

- 单测全量（见 T2–T5 RED 清单）+ 像素视觉（面板色/危险 hover/选中色/暗色）；
- 主题切换在开态跟随（Host.SetTheme 重跑 Build，判据颜色更新）；
- 探针 `wg/internal/gate/probes/dropdown_test.go`（gateprobe 标签）：100 实例批量
  mount/arise/close、重形态（40 项）打开/稳态/失效重绘/选择切换；注册
  `dropdown-antd-parity-100`，阈值按 §6A（开层 ≤16ms、首帧 ≤50ms、稳态 ≤16ms、
  重绘 ≤30ms、100 实例 mount ≤250ms）。

### T8 · 文档与台账

- 新 `alignment-cards/dropdown.md`（API 全量表、语义、几何实测、已知边界、证据）；
- `antd-parity.md` Dropdown 行重写（对齐范围+已知差异）；
- `coverage-audit.md` 更新计数/证据段；`examples/README.md` dropdown 行更新；
- 旧 `dropdown-showat.md` 核对（ShowAt 仍兼容 Table 筛选；补一句 errata 若语义变化）；
- demo/spec/API 行数一致性核对；`git diff --check`。

### T9 · 全量门禁与收口

- 用户真窗复验（停点）；
- `go build/vet/checkdeps ./wg/...`、`go test -count=1 ./wg/...`、`wg-diag` 矩阵、
  110 浅色 + 15 暗色审计、§6A、四目标交叉编译；
- `task verify → wg-gate run → task close`，重暂存任务证据；
- 停点：提交授权（不 push）。

---

## 3. 官方 demo 映射（草案）

| 官方 demo | wg 卡 | 处置 |
|---|---|---|
| basic | 基本 | 覆盖（hover/禁用/危险/分隔线/图标/点击状态） |
| extra | 额外节点 | 覆盖（⌘P/⌘S extra，或与基本合并成独立卡） |
| item | 其他元素 | 覆盖（分隔线/禁用项，并入基本或独立卡） |
| placement | 弹出位置 | 覆盖（六按钮 + 位置断言，单测逐向） |
| arrow | 箭头 | 覆盖（boolean 箭头 + 六向展示） |
| arrow-center | 箭头指向 | 覆盖（pointAtCenter 面板平移） |
| trigger | 触发方式 | 覆盖（hover/click；contextMenu 单独卡） |
| event | 触发事件 | 覆盖（菜单项点击回调并入基本/触发卡） |
| dropdown-button | 带下拉框的按钮 | 覆盖（默认/自定义图标/disabled/danger/loading） |
| custom-dropdown | 扩展菜单 | N/A：popupRender 富 Node |
| sub-menu | 多级菜单 | 覆盖（分组/子菜单/禁用子菜单/嵌套） |
| sub-menu-debug | — | N/A：调试页 |
| overlay-open | 菜单隐藏方式 | 覆盖（受控 Open：项1/2不关、项3关） |
| context-menu | 右键菜单 | 覆盖（右键指针点锚/点击关闭/选值） |
| loading | 加载中状态 | 覆盖（Dropdown.Button loading 两档） |
| selectable | 菜单可选选择 | 覆盖（selectable + defaultSelectedKeys） |
| menu-full | — | 调试页；分组/图标/extra/危险/禁用/子菜单已由上述卡覆盖 |
| render-panel | — | N/A：`_InternalPanelDoNotUseOrYouWillBeFired` |
| icon-debug | — | N/A：调试页（内置图标由基本/额外卡覆盖） |

## 4. 每轮命令与门禁

聚焦：

```bash
go test ./wg/widgets -run 'TestDropdown' -count=1
go test ./wg/overlay ./wg/theme -count=1
go run ./wg/examples/dropdown --audit
go run ./wg/examples/dropdown --selfcheck
go test -tags gateprobe ./wg/internal/gate/probes -run '^TestProbeDropdown' -count=1
```

收口（T9 全量）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate task verify --id dropdown-antd-parity
go run ./wg/cmd/wg-gate run --timeout=20m
go run ./wg/cmd/wg-gate task close --id dropdown-antd-parity
```

## 5. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 发现新差异按 `issues.md` 登记为 `OPEN-*`，确认后归入对应 T，不扩大无边界；
- 停点：架构取舍（如出现）→ 用户真窗复验 → 提交授权。
