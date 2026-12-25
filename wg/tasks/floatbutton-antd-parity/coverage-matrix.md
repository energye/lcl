# FloatButton 人工对比验收矩阵（antd 6.7.5）

> 基准：**antd 6.7.5**（2026-12-25 确认统一基准）`components/float-button/*` +
> `hooks/useScroll.ts` + `_util/{scrollTo,getScroll,convertToTooltipProps}.ts`
> + `style/motion/fade.ts` + 官方 demo；几何数值沿用 5.29.3 本地 UMD 实测
> （`.cache/antd-floatbutton/umd/`，2026-12-25）+ 6.7.5 源码逐条对齐
> （Wave/描边 hover/active、showProgress、content）。
>
> 图例：`已覆盖` / `部分` / `缺失` / `错误` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 视口固定定位（右下 24/48、不占流） | 已覆盖 | 引擎 `FixedItem.Pin`；`TestFloatButtonGeometryAndDefaultIcon`、`scroll_pinned_test.go`；audit 几何（xAnchor/yBottomAnchor） | T1/T3/T6 |
| F2 | type default/primary（默认 default） | 已覆盖 | 零值 `FloatDefault`；audit 主色/Elevated 占比；像素 `TestFloatButtonVisualColors` | T3/T6 |
| F3 | shape circle/square（组上下文覆盖） | 已覆盖 | `FloatButtonShape`；`TestFloatButtonGroupShapeOverride`、audit 形状几何 | T3/T4 |
| F4 | description 副文案（12/16 限宽 32 换行） | 已覆盖 | `TestFloatButtonSquareDescription`（HELP INFO 2 行高 54 / HELP 单行 40 / 仅描述高 40）；audit 高度/文本 | T3/T6 |
| F5 | 无 icon 且无 description → 默认 file-text | 已覆盖 | `TestFloatButtonGeometryAndDefaultIcon`；audit basic 卡 | T3 |
| F6 | icon + description 组合/仅 description | 已覆盖 | 同 F4；`TestFloatButtonSquareDescription` | T3 |
| F7 | onClick 点击回调（tap 语义） | 已覆盖 | `TestFloatButtonClickDisabledHover`；audit basic 点击计数 | T3/T6 |
| F8 | disabled 吞点击、无样式变化 | 已覆盖 | `TestFloatButtonClickDisabledHover`（cursor 仍 pointer，无样式变化） | T3 |
| F9 | badge（count/dot/overflow/color/showZero/offset/small） | 已覆盖 | `TestFloatButtonBadgeGeometry`、`TestFloatButtonVisualBadgeAndSquarePanel`；audit 角标数/文本/底色 | T3/T6 |
| F10 | tooltip（文本 + placement/color） | 已覆盖 | `TestFloatButtonTooltipAndNoScrollFallback`（自定义色）、`Tooltip.Color`；audit 蓝色 top/默认文本 | T2/T3/T6 |
| F11 | Group 非菜单 circle（gap 16） | 已覆盖 | `TestFloatButtonGroupStaticCircle`（高 152/步进 56）；audit | T4/T6 |
| F12 | Group 非菜单 square（统一面板/分隔/首末角） | 已覆盖 | `TestFloatButtonGroupStaticSquare`（高 163/41·40/分隔/首末角/body32）；audit 分隔线 Split | T4/T6 |
| F13 | Group 菜单模式 trigger click/hover | 已覆盖 | `TestFloatButtonGroupMenuClick`/`MenuHover`（含 16px 桥接）；audit 开合/状态文案 | T4/T6 |
| F14 | Group open 受控 + onOpenChange | 已覆盖 | `TestFloatButtonGroupControlled`；audit Switch 两轮开关 | T4/T6 |
| F15 | Group closeIcon 自定义 | 已覆盖 | `CloseIcon`（默认 close；open 换图标）`floatbutton_group.go` | T4 |
| F16 | Group placement 四向 | 已覆盖 | `TestFloatButtonGroupPlacement`；audit top/right/bottom/left wrap 几何（−112/56/56/−112） | T4/T6 |
| F17 | Group onClick（仅菜单模式） | 已覆盖 | `TestFloatButtonGroupMenuClick`（triggerClicks=1） | T4 |
| F18 | 菜单外点关闭（组内不关、事件穿透） | 已覆盖 | `TestFloatButtonGroupMenuClick`；audit 组内点击不关/外点关闭 | T4/T6 |
| F19 | 菜单 0.3s 位移+淡入淡出动画 | 已覆盖 | `TestFloatButtonGroupAnimation`（中途 opacity/位移/leave 不可点/结束移除）、ReduceMotion；§6A 动画帧 P95≈4ms | T4/T8 |
| F20 | BackTop visibilityHeight（默认 400/0 恒显） | 已覆盖 | `TestBackTopVisibilityThreshold`（399/400）、`TestBackTopVisibilityHeightZeroAndClickScroll`；audit 状态文案 | T5/T6 |
| F21 | BackTop 点击 450ms easeInOutCubic 回顶 | 已覆盖 | `TestBackTopVisibilityHeightZeroAndClickScroll`（中途 0<off<500、终值 0）；audit 回顶隐藏 | T5/T6 |
| F22 | BackTop target（最近 Scroll/显式 *Scroll） | 已覆盖 | `TestBackTopExplicitTarget`（只滚内层） | T5 |
| F23 | BackTop onClick 回调 | 已覆盖 | `TestBackTopVisibilityHeightZeroAndClickScroll`（同步 1 次） | T5 |
| F24 | BackTop 0.2s fade 显隐 | 已覆盖 | `TestBackTopVisibilityThreshold`（fade-in/out 终态可见性）；`floatbutton_backtop.go` | T5 |
| F25 | 无 Scroll 祖先回退（流内静态） | 已覆盖 | `TestFloatButtonTooltipAndNoScrollFallback`（40×40 节点）；对齐卡已知差异 | T3 |
| F26 | 点击波纹 Wave（Button 同款，FloatButton/Group/BackTop） | 已覆盖 | `TestFloatButtonWaveAndContent`（点击产出 wave 节点、1.2s 过期移除）；audit basic `wave ×1`；`local-dirty-runtime` 探针等待波纹过期后逐字节一致 | T3/T4/T5 |
| F27 | default hover/active 描边+图标主色、primary hover/active 底色 | 已覆盖 | `TestFloatButtonVisualColors`（normal/hover/active 像素：描边 Border→PrimaryHover→PrimaryActive、default 底不变；primary 底 Primary→PrimaryHover→PrimaryActive）；dark 描边 | T3 |
| F28 | BackTop showProgress 滚动进度环（circle/square） | 已覆盖 | `TestBackTopShowProgress`（0 轨道 Split、0.5 右弧 Primary 左轨 Split、1 整圈 Primary；圆/方）；audit 进度环卡初始 Split→滚动后 Primary | T5/T6 |
| F29 | Content 字段（6.7.5 新字段；Description 兼容别名） | 已覆盖 | `TestFloatButtonWaveAndContent`（Content 优先、Description 被忽略）；示例描述卡使用 Content + Description | T3/T6 |
| F30 | 示例舞台滚动条：静态卡隐藏、可滚动卡自动显示 | 已覆盖 | 引擎修复 `basic.go`（仅 show 时构建 barNode）+ `TestScrollHiddenScrollbarWithFixedItem`/`TestScrollAutoScrollbarWithFixedItem`；静态卡 ShowScrollbar=false 无假滚动条；回到顶部/进度环 ShowScrollbar=nil 内容溢出自动显示（audit `scrollbar-thumb ×2`） | T3/T6 |
| F31 | 弹出方向官方居中布局（四向环绕不可见 100×100 盒） | 已覆盖 | 示例 `placeContent` 用 100×100 内层 Scroll 视口复刻 relative；audit trigger 相对 place-box（30/−20、80/30、30/80、−20/30）+ wrap 相对 trigger（−112/56/56/−112） | T6 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 40×40 圆/方（方 8 圆角，min 高 40，1px 描边） | 已覆盖 | 单测几何 + audit width/height；圆/方角像素见 visual；描边像素见 V2 | T3/T6 |
| V2 | default/primary 底色 + hover/active（6.7.5 Button 语义） | 已覆盖 | `TestFloatButtonVisualColors`（default 底 Elevated + 描边 Border，hover 描边 PrimaryHover 底不变，active 描边 PrimaryActive；primary hover/active 底转色）；audit 主色/Elevated | T3/T6 |
| V3 | 阴影 boxShadowSecondary（Elevation[1] 近似） | 已覆盖 | `floatShadow`（已知差异单层近似）；像素方组圆角外非白含阴影 | T3 |
| V4 | content 内距/icon 18/desc 12-16 几何 | 已覆盖 | `TestFloatButtonGeometryAndDefaultIcon`/`SquareDescription`（icon x+11/y+11，desc 位置/尺寸） | T3 |
| V5 | 方形描述按钮高 54/40 与文字两行/单行 | 已覆盖 | `TestFloatButtonSquareDescription`；audit 描述卡几何/文本 | T3/T6 |
| V6 | 按压态（6.7.5 Button :active） | 已覆盖 | `floatbutton.go` 改 tapHandlerPressed；`TestFloatButtonVisualColors` 按下未抬起断言描边/底转 PrimaryActive；禁用不触发 | T3 |
| V11 | 进度环 2px 边框区（conic Primary/Split，12 点顺时针） | 已覆盖 | `floatProgressNode`（圆 AddArcBand / 方 EvenOdd 环+楔形裁剪）；`TestBackTopShowProgress`、audit 进度环卡 | T5/T6 |
| V7 | badge count/dot 几何与颜色/环 | 已覆盖 | `TestFloatButtonBadgeGeometry`（dot 31.14/2.86、count 26/-6 等）、visual 红色/蓝色 | T3/T6 |
| V8 | 方组面板（radius 8/阴影/分隔线/首末角/body 32） | 已覆盖 | `TestFloatButtonGroupStaticSquare`、visual 分隔线 Split/首项圆角外；audit 高 163 | T4/T6 |
| V9 | 菜单 wrap 方位/间距/面板样式 | 已覆盖 | `TestFloatButtonGroupPlacement`（方形面板 radius/阴影/横向分隔）；audit 四向几何 | T4/T6 |
| V10 | 明暗主题 token（Elevated/Primary/Text/Fill/Split/Danger） | 已覆盖 | `TestFloatButtonDarkThemeTokens`、visual dark；audit dark token 均取主题 | T3/T4/T5 |

## 示例域（官方 11 可见 demo 映射）

| demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic | 基本 | 已覆盖 | 默认 file-text 按钮 + 点击计数文案；几何/颜色/文本 |
| type | 类型 | 已覆盖 | primary（右24）/ default（右94）question-circle；主色/Elevated |
| shape | 形状 | 已覆盖 | circle（右94）/ square（右24）主色 |
| content（6.7.5；原 description） | 描述 | 已覆盖 | Content 字段 + Description 兼容：icon+HELP INFO（高54）/ 仅 HELP INFO / icon+HELP（高40） |
| tooltip | 含有气泡卡片的悬浮按钮 | 已覆盖 | 蓝色 top tooltip（上移 108）+ 默认文本 tooltip |
| group | 浮动按钮组 | 已覆盖 | circle 组高 152 / square 组高 163 + 分隔线 + 组内 BackTop |
| group-menu | 菜单模式 | 已覆盖 | click/hover 两菜单：开合/点组内不关/外点关闭/离开关闭 |
| controlled | 受控模式 | 已覆盖 | Switch 控制两组 open（circle 右24 / square 右88）两轮 |
| placement | 弹出方向 | 已覆盖 | 6.7.5 官方布局：四向菜单环绕居中不可见 100×100 定位盒（偏移 30/−20/30/80、80/30/−20/30）；audit trigger 相对 place-box + wrap 相对 trigger 几何 |
| back-top | 回到顶部 | 已覆盖 | 舞台真滚动（wheel → offset 540）→ 显示 → 点击 450ms 回顶隐藏 |
| progress-ring（6.7.5） | 进度环 | 已覆盖 | showProgress + visibilityHeight 0 的 circle（右24）/ square（右88）；滚动后右侧弧段 Split→Primary |
| badge | 徽标数 | 已覆盖 | dot / count5 蓝 + count5 红 / count12 + count123 + BackTop |
| style-class（6.7.5） | — | N/A | classNames/styles 语义样式（CSS 类/DOM 语义） |
| draggable（6.7.5） | — | N/A | 第三方 dnd-kit 拖拽 demo（非组件 API） |
| badge-debug（debug） | — | N/A | ConfigProvider 动态 radius 调试 demo |
| render-panel（内部） | — | N/A | `_InternalPanelDoNotUseOrYouWillBeFired` |

## API 域（仅 CSS 类/DOM 类属性与富 Node 记 N/A）

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | icon | 已覆盖 | `Icon string`（空+无 Content/Description 默认 file-text；富 Node N/A） | T3 |
| A2 | content | 已覆盖 | `Content string`（6.7.5 新字段，优先于 Description；富 Node N/A） | T3 |
| A2b | description（6.7.5 deprecated） | 已覆盖 | `Description string`（Content 为空时兼容生效） | T3 |
| A3 | tooltip（ReactNode \| TooltipProps） | 已覆盖 | `Tooltip` + `TooltipPlacement` + `TooltipColor`（title/placement/color；其余 Tooltip 专属属性属 Tooltip 组件） | T2/T3 |
| A4 | type | 已覆盖 | `Type FloatButtonType` 零值 `FloatDefault` | T3 |
| A5 | shape | 已覆盖 | `Shape FloatButtonShape` | T3 |
| A6 | onClick | 已覆盖 | `OnClick func()` | T3 |
| A7 | disabled | 已覆盖 | `Disabled bool`（吞点击且不触发波纹/按压；视觉保持常态） | T3 |
| A8 | badge | 已覆盖 | `Badge *FloatButtonBadge`（Count/Dot/OverflowCount/Color/ShowZero/Offset/Small） | T3 |
| A9 | Group shape | 已覆盖 | `Shape` 上下文覆盖（`TestFloatButtonGroupShapeOverride`） | T4 |
| A10 | Group trigger | 已覆盖 | `Trigger` None/Click/Hover | T4 |
| A11 | Group open | 已覆盖 | `Open *bool`（nil 非受控） | T4 |
| A12 | Group closeIcon | 已覆盖 | `CloseIcon string`（默认 close） | T4 |
| A13 | Group placement | 已覆盖 | `Placement` Top/Left/Right/Bottom | T4 |
| A14 | Group onOpenChange | 已覆盖 | `OnOpenChange func(bool)` | T4 |
| A15 | Group onClick | 已覆盖 | `OnClick func()`（仅菜单模式） | T4 |
| A16 | Group children | 已覆盖 | `Children []ui.Widget`（富 Node 以 widget 组合） | T4 |
| A17 | BackTop duration | 已覆盖 | `Duration time.Duration`（0=450ms） | T5 |
| A17b | BackTop showProgress（6.6.0+） | 已覆盖 | `ShowProgress bool`（2px 环形进度，offset/maxScroll，12 点顺时针） | T5/T6 |
| A18 | BackTop target | 已覆盖 | `Target *Scroll`（nil=最近 Scroll） | T5 |
| A19 | BackTop visibilityHeight | 已覆盖 | `VisibilityHeight *float32`（nil=400） | T5 |
| A20 | BackTop onClick | 已覆盖 | `OnClick func()` | T5 |
| A21 | style 定位（insetInlineEnd/bottom） | 已覆盖 | wg 扩展 `InsetEnd/InsetBottom *float32` | T3/T4 |
| A22 | className/rootClassName/prefixCls/style 其余/aria/restProps/classNames/styles | N/A | CSS 类/DOM 元素属性与语义样式 | — |
| A23 | href/target/htmlType | N/A | `<a>`/`<button>` 原生 DOM 语义；wg 无浏览器导航/HTML 表单 | — |
| A24 | 富 ReactNode（icon/content/description/tooltip/closeIcon/children） | N/A | wg 以 string / ui.Widget 表达 | — |
| A25 | RTL / ConfigProvider 组件级配置 / PurePanel / badge-debug / draggable | N/A | wg 仅主题 / 内部组件 / debug·第三方拖拽 demo | — |
| A26 | 旧自创字段 Size/Gap/ShapeGroup/Buttons/Pressed | 已删除 | D1 破坏性收口（示例/探针/单测同步） | T3/T4 |
| A27 | HitLabel（wg 扩展） | 已覆盖 | 诊断/自动化标签（空=float-button；角标=标签+-badge；组=标签/-trigger/-wrap） | T3/T4/T5 |

## 待办概览

- 第二轮（antd 6.7.5 真窗反馈五项：Wave / 默认 hover 描边 / 假滚动条 /
  placement 居中盒 / BackTop 进度环）已完成并自检；当前停点：**用户真窗
  人工验证** → 通过后暂存 `task verify` → 全量门禁 `wg-gate run` →
  `task close` → 提交授权。
