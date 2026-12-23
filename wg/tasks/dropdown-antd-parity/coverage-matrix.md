# Dropdown 人工对比验收矩阵（antd 5.29.3）

> 基准：antd 5.29.3 `components/dropdown/*` + `rc-dropdown@4.2.1` +
> `components/_util/placements.ts` + `components/style/{placementArrow,roundedArrow}.ts`
> + 本地 UMD 实测（`.cache/antd-dropdown/umd/{measure,interact}.html`，2026-12-22）。
>
> 图例：`已覆盖` / `部分` / `缺失` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能/行为域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | trigger 默认 hover；开延迟 150ms / 关延迟 100ms（可调） | 已覆盖 | `TestDropdownHoverDelayAndOverlayHandoff`（PostUI 手工驱动）；示例默认等待 400ms | T2 |
| F2 | 浮层 Enter 取消关闭 / Leave 重启关闭（移入移出闭环） | 已覆盖 | `TestDropdownHoverDelayAndOverlayHandoff`（移入取消→移出关闭） | T2 |
| F3 | trigger=click toggle；外点关闭；Esc 关闭 | 已覆盖 | `TestDropdownClickTriggerToggle`；spec 点击触发展开/再点关/菜单项 | T2 |
| F4 | trigger=contextMenu：指针点为锚；左键/外点关闭；不拉伸 | 已覆盖 | `TestDropdownContextMenu`；spec 右键菜单两例 | T2 |
| F5 | trigger 集合可组合 | 已覆盖 | `installTriggers` 独立包 hover/click/contextMenu 包装（同测覆盖单模式组合） | T2 |
| F6 | disabled 禁全部触发；*Button 子控件同步禁用 | 已覆盖 | `TestDropdownButton` disabled 双钮；干扰测试在示例按钮卡 | T2 |
| F7 | open 受控 + onOpenChange(open, source trigger/menu) | 已覆盖 | `TestDropdownControlledOpen`；spec 受控卡 3 例 | T2 |
| F8 | 菜单项点击关闭 source=menu；selectable&&multiple 不关闭 | 已覆盖 | `TestDropdownMenuClickAndDisabled`（menu 来源）、`TestDropdownMultipleSelectable`（不关） | T2/T4 |
| F9 | placement 六向（默认 bottomLeft） | 已覆盖 | `TestDropdownPlacements` 六子测；spec 六向用例 | T2 |
| F10 | 垂直 offset：无箭头 4 / 有箭头 12 | 已覆盖 | `TestDropdownPlacements`/`TestDropdownArrowGeometry` 数值断言 | T2 |
| F11 | min-width 拉伸（非 contextMenu） | 已覆盖 | `TestDropdownMinWidthStretch`、`TestDropdownContextMenu`（不拉伸） | T2 |
| F12 | autoAdjustOverflow true 翻转 / false 保留首选 | 已覆盖 | `TestDropdownAutoAdjustOverflow`（overlay `NoAdjust` 单测 `TestNoAdjustKeepsPreferredPlacement`） | T1/T2 |
| F13 | arrow 箭头 16×8 可见形状/凸出 8px/朝向/Left·Center·Right | 已覆盖 | `TestDropdownArrowGeometry` 六组；像素 `TestDropdownVisualArrowAndTextLCD`；spec 箭头两例 | T3 |
| F14 | arrow pointAtCenter 面板平移（x=锚中心±20） | 已覆盖 | `TestDropdownArrowGeometry/center-bottomLeft|Right` | T3 |
| F15 | 菜单项：icon/extra/disabled/danger/divider | 已覆盖 | `TestDropdownMenuGeometryAndColors`、`TestDropdownHoverVisuals`、像素测试；spec 基本/额外节点 | T3 |
| F16 | group 标题 32/5·12/描述色 + 子项左右 8 缩进 | 已覆盖 | `TestDropdownMenuGeometryAndColors`；spec 多级菜单分组用例（xDelta 12） | T3 |
| F17 | 子菜单右侧弹出/多层递归/禁用不展开/延迟/父项高亮/根关全关 | 已覆盖 | `TestDropdownSubmenu`（位置/点击/禁用/嵌套三层/根关全关/父项 Primary）；`TestDropdownSubmenuPointerHandoffChain`（真实定时器逐级移入三级保持）；spec 多级菜单 4 例 | T4 |
| F18 | selectable/multiple/selectedKeys/defaultSelectedKeys/onSelect | 已覆盖 | `TestDropdownSingleSelect`、`TestDropdownMultipleSelectable`（含受控 SelectedKeys）；spec 可选卡 | T4 |
| F19 | autoFocus + 键盘 ↑↓/→/←/Enter/Esc + 焦点归还 | 已覆盖 | `TestDropdownKeyboardAndFocus`（跳过禁用/分隔线、Enter 关闭、Esc 归还、autoFocus=false） | T4 |
| F20 | Show/ShowAt 程序化开；Close/IsOpen | 已覆盖 | 单测多处 `Show`/`Close`；Table 筛选 `ShowAt` 路径保留（dropdown-showat 卡勘误） | T2 |
| F21 | 主题变更开态跟随（Host.SetTheme 重跑 Build） | 已覆盖 | `TestDropdownThemeFollow`（亮→暗 Elevated/PrimaryBg/Primary/Danger/TextDisabled） | T3/T7 |
| F22 | destroyOnHidden 语义等价（关闭即销毁/重开按当前状态） | 已覆盖 | 内置菜单无隐藏 DOM 状态（D12） | T2 |
| F23 | 锚点消失关闭（DismissAnchorGone） | 已覆盖 | Entry.Dismiss 声明；overlay 既有 anchorGone 单测 | T2 |
| F24 | Dropdown.Button 左钮点击/右钮触发/默认 bottomRight | 已覆盖 | `TestDropdownButton`（bottom-end + 右缘对齐 + yDelta4）；spec 按钮卡 | T5 |
| F25 | Dropdown.Button disabled 双钮 / loading 仅左钮 | 已覆盖 | `TestDropdownButton`；spec 加载卡 | T5 |
| F26 | Dropdown.Button type/size/danger/icon 透传 | 已覆盖 | `TestDropdownButton`（type/danger 透传经 Button 样式；size 经 `DropdownButtonSize`）；示例按钮卡 | T5 |
| F27 | 交互帧局部重绘：触发按钮 hover / 菜单 Show·Close / 菜单项 hover 不重建根树、不整屏 Invalidate | 已覆盖 | `TestDropdownInteractionLocalDamage`（600 节点重页 800×600：根 Build=1，hover DamageArea≤20000，Show/Close≤120000 且 bbox 局部，关闭后底层像素恢复；实测 hover 17689/480000=3.7%） | T2/T4 |

## 外观域（UMD 实测）

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 面板 Elevated/padding4/radius8/阴影 | 已覆盖 | `TestDropdownMenuGeometryAndColors`、`TestDropdownVisualElevatedSelectedDanger`（light/dark 像素） | T3 |
| V2 | 行高 32/padding 5·12/radius4/无 gap/宽铺满 | 已覆盖 | `TestDropdownMenuGeometryAndColors` 数值断言；spec 基本卡 heightBetween | T3 |
| V3 | icon 槽 14+右距 8+图标 12 | 已覆盖 | `TestDropdownMenuGeometryAndColors`（icon 12×12、文本 x=行左+34） | T3 |
| V4 | extra 右推/前距 16/12 字/描述色 | 已覆盖 | `TestDropdownMenuGeometryAndColors`（右缘=行右-12/颜色）；spec 额外节点 | T3 |
| V5 | 普通 hover FillHover；选中 Primary + PrimaryBg；hover PrimaryBgHover | 已覆盖 | `TestDropdownHoverVisuals`、`TestDropdownMenuGeometryAndColors`、像素测试；spec colorRatio | T3 |
| V6 | disabled TextDisabled/not-allowed/无 hover（覆盖 danger） | 已覆盖 | `TestDropdownMenuGeometryAndColors`、`TestDropdownHoverVisuals`；danger+disabled 采用 disabled 色 | T3 |
| V7 | danger Error 文字；hover 白字 Error 底 | 已覆盖 | `TestDropdownHoverVisuals`、像素测试（light/dark 红底+白字像素）；spec 基本 | T3 |
| V8 | divider 1px Split + 上下 4（总高 9） | 已覆盖 | `TestDropdownMenuGeometryAndColors`；spec exists | T3 |
| V9 | group title 32/5·12/描述色；列表左右 8 | 已覆盖 | `TestDropdownMenuGeometryAndColors`（宽度/缩进/颜色）；spec 分组缩进 | T3 |
| V10 | 子菜单标题右 padding24 + 箭头 12（右8）；选中父项 Primary | 已覆盖 | `TestDropdownSubmenu`（父标题 Primary）；样式实现按实测 | T4 |
| V11 | 箭头 16×8 Elevated 圆角三角；面板平移 | 已覆盖 | `TestDropdownArrowGeometry`、`TestDropdownVisualArrowAndTextLCD`；spec 箭头/箭头指向 | T3 |
| V12 | 暗色 Elevated #1F1F1F / PrimaryBg #15325B / PrimaryBgHover #15417E / FillHover 8% / Danger #DC4446 | 已覆盖 | `theme_test` 新增值断言；`TestDropdownVisualElevatedSelectedDanger/dark`；spec.dark 两例 | T1/T3/T7 |
| V13 | Dropdown.Button compact：右钮 32/左 −1 重叠/分角圆角 6 | 已覆盖 | `TestDropdownButton` 几何/分角圆角断言 | T5 |
| V14 | 面板内文字 LCD 子像素 AA（contents_opaque 保持） | 已覆盖 | `TestDropdownVisualArrowAndTextLCD`（箭头独立兄弟层后仍 LCD 彩边） | T3 |
| V15 | 组合按钮硬阴影跟随分角圆角；loading 仅左钮 opacity .65，右钮投影保持 antd 原始满 alpha（0.1） | 已覆盖 | `TestDropdownButtonCompactShadowCorners`（normal：左/右 factor=1/1；loading：左 .65/右 1，像素合成值断言）；`softenCompactShadow` 已删除 | T5 |
| V16 | 分数坐标下离屏层（opacity）保留亚像素相位 + 半透明画笔分数覆盖边保色 | 已覆盖 | `TestOpacityGroupPreservesSubpixelPhase`（composite，0.5 组透明 vs 直接半透明逐行一致）、`TestDropdownButtonLoadingSubpixelAligned`（y=8.55 左右按钮纵向像素范围一致；左底影比右淡；底影行均保留蓝色调）；修复 composite 离屏对齐与 raster `premulCoverage` | T3/T5 |
| V17 | 圆角弧/投影拐角面积覆盖率（近水平切线底行平滑衰减，不画成直边横线） | 已覆盖 | `TestAnalyticRRectCornerCoverage`（vs 64×64 面积 oracle，底行部分覆盖像素≥4）、`TestDropdownButtonLoadingSubpixelAligned`；解析圆角矩形圆角盒内走四分之一圆-矩形交集解析面积（等比缩放；中心距 >.75px 快判满/空），描边圆角盒按线宽外扩；非等比/角盒重叠才 8×8 采样兜底 | T3/T5 |
| V18 | 按钮 hover 原地刷视觉（底色/边框/阴影/文字/图标）不重建根树；组合按钮分角圆角保持 | 已覆盖 | `TestButtonHoverInPlaceVisual`、`TestDropdownButtonHoverPreservesCorners`（节点身份/根 Build=1，Primary→PrimaryHover） | T2/T5 |

## 示例域（官方 18 demo 映射）

| demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic | 基本 | 已覆盖 | 悬停/禁用/危险/分隔线/图标/extra/点击状态 |
| extra | 额外节点 | 已覆盖 | 3 extra（⌘P/⌘B/⌘S）右对齐 |
| placement | 弹出位置 | 已覆盖 | 六向按钮 + spec 六例几何 |
| arrow | 箭头 | 已覆盖 | 六向 arrow=true + spec 两例 |
| item | 其他元素 | 已覆盖 | 并入基本（divider/disabled/danger） |
| arrow-center | 箭头指向 | 已覆盖 | 六向 pointAtCenter + spec 两例 |
| trigger | 触发方式 | 已覆盖 | hover 默认 + click toggle/回调 + spec 四例 |
| event | 触发事件 | 已覆盖 | 基本/触发方式状态回调 |
| dropdown-button | 带下拉框的按钮 | 已覆盖 | 默认/自定义图标/禁用/危险 + spec 四例 |
| custom-dropdown | — | N/A | popupRender 富 Node |
| sub-menu | 多级菜单 | 已覆盖 | 分组/子菜单/禁用子菜单/嵌套 + spec 四例 |
| sub-menu-debug | — | N/A | 调试页 |
| overlay-open | 菜单隐藏方式 | 已覆盖 | 受控 Open 项 1/2 不关、项 3 关 + spec 三例 |
| context-menu | 右键菜单 | 已覆盖 | 右键点锚/菜单项状态 + spec 两例 |
| loading | 加载中状态 | 已覆盖 | 左钮 loading 点击无效、右钮可开菜单 + spec 两例 |
| selectable | 菜单可选选择 | 已覆盖 | selectable + defaultSelectedKeys=['3'] + colorRatio + spec 两例 |
| menu-full | — | N/A | 调试页；分组/图标/extra/危险/禁用/子菜单能力由上述卡覆盖 |
| render-panel | — | N/A | `_InternalPanelDoNotUseOrYouWillBeFired` 内部面板 |
| icon-debug | — | N/A | 调试页（内置图标由基本/额外卡覆盖） |

## API 域（仅 CSS 类/DOM 类属性与富 Node 记 N/A）

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | children | 已覆盖 | `Child ui.Widget` | T2 |
| A2 | menu（items/selectable/multiple/selectedKeys/defaultSelectedKeys/onClick/onSelect/subMenu*Delay） | 已覆盖 | `Items` + MenuItem 扩展 + Dropdown 字段；见对齐卡 MenuProps 子集表 | T2/T3/T4 |
| A3 | trigger | 已覆盖 | `Trigger []DropdownTrigger` 可组合 | T2 |
| A4 | placement | 已覆盖 | `Placement DropdownPlacement` 六向 | T2 |
| A5 | arrow / pointAtCenter | 已覆盖 | `Arrow` / `ArrowPointAtCenter` | T3 |
| A6 | autoAdjustOverflow | 已覆盖 | `AutoAdjustOverflow *bool`（nil=true）→ Entry.NoAdjust | T1/T2 |
| A7 | autoFocus | 已覆盖 | 菜单根焦点 + 键盘 + 焦点归还 | T4 |
| A8 | disabled | 已覆盖 | 禁触发 + *Button 同步禁用 | T2 |
| A9 | open / onOpenChange(open, info.source) | 已覆盖 | `Open *bool` + `OnOpenChange(open, source)` | T2 |
| A10 | destroyOnHidden（destroyPopupOnHide 别名） | 已覆盖 | 语义等价（内置菜单无隐藏 DOM 态） | T2 |
| A11 | mouseEnterDelay / mouseLeaveDelay | 已覆盖 | `*time.Duration` 默认 150/100ms | T2 |
| A12 | visible/onVisibleChange（废弃别名） | 已覆盖 | 等价 Open/OnOpenChange（不单列字段） | T2 |
| A13 | popupRender / dropdownRender / overlay | N/A | 富 Node / 渲染函数 | — |
| A14 | getPopupContainer / align / forceRender | N/A | DOM 挂载容器 / DOM 对齐参数 / 预渲染挂载（D 类 DOM 属性） | — |
| A15 | prefixCls/className/rootClassName/overlayClassName/overlayStyle/openClassName/transitionName/classNames/styles | N/A | CSS 类/样式/动效类名 | — |
| A16 | Dropdown.Button：type/size/danger/loading/disabled/icon/onClick | 已覆盖 | `DropdownButton` 字段 + 组合实现 | T5 |
| A17 | Dropdown.Button：buttonsRender | N/A | 富 Node 渲染函数 | — |
| A18 | Dropdown.Button：href/htmlType/title | N/A | DOM 原生属性/表单提交 | — |
| A19 | Dropdown.Button 其余 Dropdown props | 已覆盖 | 同名字段（Placement *DropdownPlacement nil=BottomRight） | T5 |
| A20 | MenuProps 子集外项（expandIcon/theme/inline*/openKeys/triggerSubMenuAction/onOpenChange） | 已知差异 | Dropdown 固定 vertical、弹出式子菜单 hover 驱动；对齐卡 §8 记录 | T4 |

## 待办概览

（无——T0–T8 完成；T9 真窗复验/全量门禁收口待执行）
