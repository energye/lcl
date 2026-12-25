# FloatButton antd 对齐（现有实现收口）· 组件开发计划

> 状态：T0–T8 完成（任务 VERIFIED；全量门禁进行中，见 progress.md）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/floatbutton.go`（FloatButton + 公共构建）、
> `wg/widgets/floatbutton_group.go`（FloatButtonGroup + 菜单模式）、
> `wg/widgets/floatbutton_backtop.go`（FloatButtonBackTop）；
> 引擎：`wg/ui/scroll_scope.go`（FixedItem.Pin）、`wg/widgets/scroll_fixed.go`
> （Scroll 视口贴边固定项）；`wg/widgets/icon.go`（补 4 个图标）；
> `wg/widgets/nav.go`（Tooltip.Color）
>
> 关联：`wg/examples/floatbutton/{main.go,spec.json}`、
> `wg/widgets/floatbutton_test.go`、`wg/widgets/floatbutton_visual_test.go`、
> `wg/widgets/scroll_pinned_test.go`、`wg/internal/gate/probes/floatbutton_test.go`、
> `wg/internal/gate/probes/local_dirty_runtime_test.go`（旧 API 适配）、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/floatbutton.md`（新增）、
> `wg/examples/README.md`
>
> 基准：**antd 5.29.3** `components/float-button/{FloatButton.tsx,
> FloatButtonContent.tsx,FloatButtonGroup.tsx,BackTop.tsx,PurePanel.tsx,
> interface.ts,context.ts,util.ts,style/index.ts,style/keyframes.ts,
> index.zh-CN.md,demo/*}` + `components/_util/{scrollTo,getScroll,
> convertToTooltipProps}.ts` + `components/style/motion/fade.ts`；
> 数值以本地 UMD（antd@5.29.3 + React18 + dayjs + reset.css，
> `.cache/antd-floatbutton/umd/measure.html` / `measure2.html` / `measure3.html`，
> 无头 Edge `--dump-dom`，2026-12-25）实测复证。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/floatbutton.go`（现状：自创 Size 56/40、FloatPrimary 零值、
   FloatButtonGroup{Buttons,Gap,ShapeGroup} 组底色 InfoBg、按压态；
   无固定定位/描述/Badge/菜单模式/BackTop）；
3. `wg/widgets/scroll_fixed.go` + `wg/ui/scroll_scope.go`（Affix 固定层）；
4. `wg/examples/floatbutton/{main.go,spec.json}`（旧 2 卡 7 用例）；
5. `docs/wg-engine/alignment-cards/empty.md` / `flex.md`（API 全量对照卡样板）。

### 官方 UMD 实测基线（antd 5.29.3，light/dark；关键数值）

tokens（getDesignToken）：

| token | light | dark |
|---|---|---|
| colorBgElevated（默认底） | `#FFFFFF` | `#1F1F1F` |
| colorPrimary / Hover | `#1677FF` / `#4096FF` | `#1668DC` / `#3C89E8` |
| colorText | `rgba(0,0,0,.88)` | `rgba(255,255,255,.85)` |
| colorTextLightSolid（primary 图标/描述） | `#FFF` | `#FFF` |
| colorFillContent（default hover 底） | `rgba(0,0,0,.06)` | `rgba(255,255,255,.12)` |
| colorSplit（方组分隔线） | `rgba(5,5,5,.06)` | `rgba(253,253,253,.12)` |
| boxShadowSecondary | `0 6px 16px 0 rgba(0,0,0,.08), 0 3px 6px -4px rgba(0,0,0,.12), 0 9px 28px 8px rgba(0,0,0,.05)` | 同 |
| controlHeightLG / paddingXXS | 40 / 4 | 40 / 4 |
| marginLG / marginXXL | 24 / 48 | 24 / 48 |
| fontSize / SM / LG / Icon | 14 / 12 / 16 / 12 | 同 |
| borderRadiusLG / SM | 8 / 4 | 8 / 4 |
| motionDurationMid / Slow | 0.2s / 0.3s | 同 |
| zIndexPopupBase | 1000 | 1000 |

DOM/布局（stage 420×220，`transform` 隔离 fixed 包含块，实测）：

- 单按钮根：**40×40**；`position:fixed; inset-inline-end:24; bottom:48`；
  circle `radius 50%`；square `height:auto; min-height:40; radius 8`；
  `box-shadow: boxShadowSecondary`；`border:none; cursor:pointer; z-index:1000`。
- body：`width/height 100%`（square `height:auto`），flex 居中；背景
  default `colorBgElevated`、primary `colorPrimary`；hover body
  `colorFillContent` / `colorPrimaryHover`；`transition: background-color .2s`。
- content：`min-height:40; padding:2px 4px; flex column center; overflow:hidden`；
  宽度收缩到内容（图标态 26 = 18+8；短描述 34.97；`HELP INFO` 两行宽 40）。
- icon：**18×18**（font-size 18 / line-height 1），`margin:auto`；default 色
  `colorText`、primary 色 `#FFF`；无 icon 且无 description 时默认
  `<FileTextOutlined/>`。
- description：**12px / line-height 16**，default 色 `colorText`、primary 色
  `#FFF`；宽 32（按钮 40 − 左右 padding 4×2）换行：`HELP INFO` → 2 行高 32，
  `HELP` → 1 行高 16。square 有 icon + 2 行描述 → 按钮高 **54**
  （2+18+32+2）；短描述（HELP）总高 40：图标上 1 / 图标与文字间 1（margin auto
  均分 2px 余量，实测 icon y=+3、desc y=+22）；desc-only 2 行：按钮 40×40，
  文字垂直居中（y=+4，高 32）。
- 图标-only 内容：content 26×40；icon 居中（y=+10.88 为 SVG 字形基线，盒 y=+11）。
- 按压态：官方 CSS **无 :active** 规则（无按压变色）。
- disabled：无额外样式（cursor 仍 pointer；仅原生 disabled 阻止点击）。
- href：渲染 `<a>`，样式与 `<button>` 一致（颜色/下划线无差异）。
- badge（antd Badge 套在 body 外，`.ant-badge` 100% 尺寸）：
  - count：`min-width:20; height:20; line-height:20; font-size:12; radius:10;
    bg colorError #FF4D4F; color #FFF; box-shadow 0 0 0 1px colorBgContainer;
    padding 0 8（多位数字 `ant-badge-multiple-words`）`；FloatButton 覆写
    `transform:translate(0,0); top:-6; inset-inline-end:-6`（实测 "5" 20×20
    在按钮右上角 x=+26,y=-6；"123" 宽 35.41）。count=0 且未 showZero 不渲染。
  - dot：6×6 圆点，`box-shadow 0 0 0 1px colorBgContainer`，基础
    `transform:translate(50%,-50%)`；FloatButton 覆写 top/end：
    circle `5.857864px`、square `2.343146px`（= r−r/√2，r=20/8）；
    实测圆点中心 = (40−offset, offset) 距按钮左上。
  - 方组内按钮（padding 4，badge 32×32）：count 覆写 top/end -10（绝对位置
    与普通按钮一致：46−countW / -6）；dot 用 32 盒内 square offset。
- Group 非菜单：
  - circle：group fixed right 24 bottom 48，flex column center，**gap 16**，
    min 40×40，radius 8，无背景无阴影；子按钮 `position:static`（各自 40×40
    阴影/圆角），3 个 → 高 152。
  - square：group 同定位，radius 8 + `boxShadowSecondary`；子按钮
    `position:static; padding:4; radius 0; shadow none`，body 32×32 radius 4；
    first 上角 8 / last 下角 8；非末项 `border-bottom:1px solid colorSplit`；
    高度 41/41/41/40（4 个总高 163）。
- Group 菜单模式（trigger=click/hover）：
  - 根只含 trigger 按钮（40×40，fixed 右下）；`class -group-trigger`，open 时
    icon 换 closeIcon（默认 CloseOutlined）；square trigger padding 0 / radius 8。
  - wrap：`position:absolute; z-index:-1; display:flex; center`；top
    `flex-direction:column; bottom:56px`（wrap 底 = trigger 顶 −16）；bottom
    `top:56px`；left `flex-direction:row; right:56px`；right `left:56px`；
    circle gap 16；square wrap radius 8 + 阴影，子项方组面板样式（padding4 /
    body32 / 分隔线：top/bottom 为 border-bottom，left/right 为
    border-inline-end；首末角按方向）。
  - 动效：0.3s `cubic-bezier(0.78,0.14,0.15,0.86)`，位移 40px + opacity 0↔1
    （top 自 +Y、bottom 自 −Y、left 自 +X、right 自 −X）；leave
    `pointer-events:none`。
  - 交互：click 触发 toggle；hover 触发 mouseenter/leave（wrap 伪元素补 16px
    间隙热区）；click 模式 document 捕获阶段外点关闭（点组内不关，事件照常
    下传）；`open` 受控 + `onOpenChange`；受控时 `open` 优先；`onClick` 仅菜单
    模式触发（hover 触发时点击不 toggle，仅回调）。
- BackTop：
  - 默认 `visibilityHeight=400`；`scrollTop >= visibilityHeight` 才渲染
    （否则 DOM 不存在）；`visibilityHeight=0` 初始即显示。
  - 显隐动画 `ant-fade`：0.2s linear opacity 0↔1（leave pointer-events none）。
  - 默认图标 `VerticalAlignTopOutlined`；默认 type default / shape circle。
  - 点击：`scrollTo(0, {duration=450})`（easeInOutCubic）后调用 `onClick`；
    target 默认 window（wg = 最近 Scroll 祖先）。
  - `target` 可指定容器；`duration=450`。
- 官方 demo（可见 11）：basic / type / shape / description / tooltip / group /
  group-menu / controlled / placement / back-top / badge；`badge-debug`（debug
  ConfigProvider radius）与 `render-panel`（内部 PurePanel）不展示。

### 决策（先冻结再实现）

- **D1 FloatButton API（破坏性）**：删除自创 `Size`、按压态（`Pressed`）；
  `Type FloatButtonType` 零值改为 `FloatDefault`（`FloatPrimary` 次之）；
  新增 `Shape FloatButtonShape`（零值 `FloatShapeCircle` / `FloatShapeSquare`）、
  `Description string`、`Tooltip string` + `TooltipPlacement`
  （`FloatTooltipTop` 零值/Left/Right/Bottom）+ `TooltipColor geom.Color`、
  `Badge *FloatButtonBadge`（Count/Dot/OverflowCount/Color/ShowZero/Offset/Small）、
  `Disabled bool`、`OnClick func()`；`Icon string` 空值语义：无 description
  时默认 `file-text`，有 description 时无图标（富 Node N/A）。
  wg 定位扩展：`InsetEnd *float32`（nil=24）、`InsetBottom *float32`（nil=48）
  对应官方 style 的 insetInlineEnd/bottom（demo 依赖；负值有效）。
- **D2 视口固定定位**：FloatButton/Group 是 `position:fixed`。wg 的“视口” =
  **最近 Scroll 祖先的视口**（页面 pane 即窗口；嵌套 Scroll 即 iframe/容器）。
  引擎在 Scroll 固定层增加“贴边固定项”（`ui.FixedItem.Pin`：
  `PinSpec{InsetEnd,InsetBottom}`）：不占文档流、不参与 Affix 阈值、每帧布局
  后按视口右下角定位（`x=vp.Max.X-InsetEnd-w`、`y=vp.Max.Y-InsetBottom-h`），
  走既有 fixed layer 的绘制/命中/滚动 blit 重画；无 Scroll 祖先时退化为流内
  静态渲染（与 Affix 惰性同口径，文档标注）。Build 在固定态返回 0×0 Empty
  （不占流）。
- **D3 单按钮视觉**（UMD 实测）：40×40；圆 50% / 方 8；root 底=Elevated/Primary，
  body 底=Elevated/Primary（hover：BgTextHover(=.06/.12)/PrimaryHover）；
  shadow=Elevation[1] 近似 boxShadowSecondary；content 内距 2/4、min 高 40、
  icon 18（default Text / primary OnPrimary）、desc 12/16（同色）限宽 32 换行、
  文本布局按实测公式（icon/desc 居中与 margin:auto 余量分配）；无按压态；
  disabled 仅吞点击（无样式变化，cursor pointer）。
- **D4 Badge**：内部按 antd Badge 几何构建（不复用 wg Badge，其几何自成体系）：
  count 20 高/12 号/半径 10/min-width 20/多位 padding 0 8/底色 Color 或
  Danger/白字/1px Surface 环；dot 6×6 同环，translate(50%,-50%) 圆心在
  (W−offset, offset)，circle offset 5.857864 / square 2.343146，方组内按 32
  盒算（等效绝对位置与普通按钮一致）；count 定位 top/end −6（方组内 32 盒
  −10），transform 0；ShowZero 语义；Count<=0 非 Dot 不渲染（Offset 平移，
  Small 14 高/半径 7/min 14）。
- **D5 Group API/语义**：`Children []ui.Widget`（旧 `Buttons/Gap/ShapeGroup`
  删除）；`Shape` 上下文覆盖子项 shape（circle 也覆盖）；`Trigger`
  （None/Click/Hover 零值 None）、`Open *bool`（nil 非受控）、
  `CloseIcon string`（默认 `close`）、`Placement`（Top 零值/Left/Right/Bottom）、
  `OnOpenChange func(bool)`、`OnClick func()`（仅菜单模式，触发按钮点击回调）；
  触发按钮共用字段 Type/Icon（默认 `file-text`）/Description/Tooltip*/
  Badge/Disabled/OnClick；`InsetEnd/InsetBottom` 同 D1。
  非菜单：circle 纵排 gap 16；square 统一面板（radius 8+shadow，子项
  padding4/body32/radius4/首末角/1px 分隔线）。
  菜单：wrap 按 placement 绝对定位（gap 16、偏移 56）；动画 0.3s
  `Motion.Slow` + `EaseInOutCirc` 位移 40+淡入淡出（ReduceMotion 归零直落）；
  hover 触发用 group 根节点 Enter/Leave（wrap/桥接热区均为其后代，路径不断）；
  click 触发外点关闭用 overlay 零尺寸 catcher（DismissOutsideClick |
  DismissOutsideKeepAnchor，锚=组+wrap 并集隐藏节点；外点关闭后事件穿透）；
  wrap 在 group 根 Stack 内（绝对定位，超出 40×40 不裁剪）。
- **D6 BackTop**：新增 `FloatButtonBackTop`（`FloatButton.BackTop` 直译）：
  `VisibilityHeight *float32`（nil=400；指向 0 恒显）、`Duration time.Duration`
  （0=450ms）、`Target *Scroll`（nil=最近 Scroll 祖先）、`OnClick func()`，
  以及共用字段（Type/Shape/Icon 默认 `vertical-align-top`/Description/Tooltip*/
  Badge/Disabled/InsetEnd/InsetBottom）。显隐：`offset >= threshold`；
  0.2s linear fade（`Motion.Mid`，leave 不可点）；点击 450ms easeInOutCubic
  真实滚动到 0（Ticker + 帧时钟，ReduceMotion 归零直落）后回调；无 Scroll
  祖先且无 Target 时按 offset=0（visibilityHeight=0 仍显示，点击无滚动）。
- **D7 Tooltip**：`Tooltip` 文本 + 方位/颜色（`TooltipColor` 零值=Tooltip 默认
  Spotlight）委托 `widgets.Tooltip`（扩展 Color 字段：底色=Color、字色
  OnDark）；官方 TooltipProps 的 title/placement/color 由此覆盖，其余
  Tooltip 专属属性属 Tooltip 组件范围（已知差异注明）；富 ReactNode N/A。
- **D8 API 全量梳理口径**：仅 CSS 类/DOM 元素属性与富 Node 记 N/A：
  - N/A：`className/rootClassName/prefixCls/style`（定位由 InsetEnd/
    InsetBottom 扩展覆盖）、`aria-label`/DOM restProps、`href/target/htmlType`
    （`<a>`/`<button>` 原生 DOM 语义；wg 无浏览器地址导航/HTML 表单；OnClick
    为动作通道）、富 ReactNode（icon/description/tooltip/closeIcon/children
    以 string / ui.Widget 表达）、RTL、ConfigProvider 组件级 floatButtonGroup
    配置、PurePanel 内部组件。
  - 全部实现：icon/description/tooltip/type/shape/onClick/disabled/badge、
    Group shape/trigger/open/closeIcon/placement/onOpenChange/onClick、
    BackTop duration/target/visibilityHeight/onClick。
- **D9 示例**：官方 11 个可见 demo → 11 卡；每卡舞台用 360px 高、StageWidth
  宽的 `Scroll`（ShowScrollbar=false）模拟 antd demo iframe 视口，FloatButton
  固定于舞台右下（多卡互不重叠）；BackTop 卡内容超高真滚动（滚轮/按钮），
  显示偏移状态文案；placement 卡含 100×100 标记块 + 四向组；badge-debug 与
  render-panel 记 N/A（debug/内部）。API 表列全量映射 + N/A 行。
- **D10 验收**：单测（枚举/默认/几何/文本换行/badge/组/菜单交互/受控/
  BackTop 滚动与显隐/外点关闭/禁用/无 Scroll 回退/暗色）+ 像素
  （default/primary/hover/方组/菜单动画终态/BackTop fade）+ Scroll pinned
  像素/blit oracle；spec 覆盖 11 卡几何/颜色/文本/交互/滚动；§6A
  `floatbutton-antd-parity-100`（100 混合实例：mount/首帧/稳态/失效/菜单开合
  动画帧）注册 gateprobe；全量门禁后 close，停真窗复验与提交授权。
- **D11 已知差异（入对齐卡）**：阴影单层近似（Elevation[1]）；hover 底色无
  0.2s CSS 过渡（瞬时，终态一致）；Tooltip 委托 wg Tooltip 的既有几何
  （30 高 vs 官方 32）；图标为 outline 近似；无 DOM `<a>`/表单/RTL/
  ConfigProvider 组件级配置；无 badge-debug 动态 radius token。

### 差异 → 任务映射

| # | 现状差异 | 任务 |
|---|---|---|
| 1 | 无视口固定定位（自创 56/40 两档、流内静态） | T1/T3 |
| 2 | 默认 type 零值错（Primary）；无 shape/description/badge/disabled | T3 |
| 3 | 无官方 40×40 视觉（content/icon/desc 度量、方角/悬停/阴影） | T3 |
| 4 | 自创按压态（官方无 :active） | T3 |
| 5 | Group 自创 Buttons/Gap/ShapeGroup（InfoBg 底色），非官方面板/间距 | T3/T4 |
| 6 | 无 Group 菜单模式（trigger/open/closeIcon/placement/动画/外点） | T4 |
| 7 | 无 BackTop（visibilityHeight/duration/target/滚动/fade） | T5 |
| 8 | 示例仅 2 卡 7 用例，断言旧视觉 | T6 |
| 9 | 无单测/像素/§6A | T3/T4/T5/T8 |
| 10 | 台账 FloatButton 行过简、无对齐卡 | T7 |

### 工程约束

- 先 RED 后实现；每轮聚焦回归，T9 全量门禁。
- 不改 Affix 既有阈值语义；Scroll pinned 项为增量能力，走既有 fixed layer
  （blit 重画/命中/伤害/层序），无新 Band。
- 数值证据优先（UMD 实测 + 单测几何 + 像素 + 真窗 audit）；截图仅作 UMD 测量。
- 不新增定时器（动画走 Ticker/帧时钟）；不引入第三方依赖；不改无关组件。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 任务 | 依赖 | 主要产出 |
|---|---|---|---|
| T0 | 规格冻结与任务建档 | 无 | plan/progress/coverage-matrix/issues；UMD 基线；任务建档 |
| T1 | 引擎：Scroll 贴边固定项 | T0 | `ui/scroll_scope.go`、`widgets/scroll_fixed.go`、`scroll_pinned_test.go` |
| T2 | 图标与 Tooltip 颜色扩展 | T0 | `icon.go`（4 图标）、`nav.go`（Tooltip.Color） |
| T3 | FloatButton 重写（视觉/Badge/Tooltip/禁用） | T1/T2 | `floatbutton.go`、`floatbutton_test.go`、`floatbutton_visual_test.go` |
| T4 | FloatButtonGroup（组/菜单/动画/外点/受控） | T3 | `floatbutton_group.go`、单测/像素 |
| T5 | FloatButtonBackTop（显隐/滚动/fade/target） | T1/T3 | `floatbutton_backtop.go`、单测/像素 |
| T6 | 示例 11 卡 + spec + 真窗审计 | T3/T4/T5 | `wg/examples/floatbutton/{main.go,spec.json}` |
| T7 | 文档与台账同步 | T6 | parity 行、`alignment-cards/floatbutton.md`、coverage、README |
| T8 | §6A 性能探针 | T3/T4/T5 | `wg/internal/gate/probes/floatbutton_test.go` + 注册 |
| T9 | 全量门禁与收口 | 全部 | verify → run → close；停真窗复验/提交授权 |

---

## 2. 任务详情

### T1 · 引擎：Scroll 贴边固定项

- `ui.FixedItem` 新增 `Pin *PinSpec`（`InsetEnd/InsetBottom`，DIP 可负）；
  `Pin != nil` 时忽略 Placeholder/阈值，`Content` 按视口右下角内缩定位；
  `OnChange` 不调用。
- `Scroll.buildFixedLayer`：pinned 内容不置隐藏；`settleFixed`：pinned 项每帧
  同步内容节点（局部重建换节点）、按视口尺寸与内容尺寸算落位、`SetStackPositionPaint`
  仅在位置变化时调用（保 blit）；不触碰可见性（BackTop 自管）；视口变化/
  内容尺寸变化重新落位。
- 复用既有 `scrollFixed` 标记、`ScrollFixedRect` 重画、层序（内容之上、滚动条
  之下）、命中优先级；无 Scroll 祖先的组件侧回退不在引擎处理。
- RED：pinned 定位（右/下内缩、负值）、视口 resize、嵌套 Scroll 取最近、
  内容尺寸变化、命中、纯滚动 blit 像素 oracle（含旧位置伤害）、Affix 回归。

### T2 · 图标与 Tooltip 颜色扩展

- `icon.go` 增补：`vertical-align-top`（BackTop 默认）、`customer-service`、
  `comment`、`sync`（group/menu/placement/badge demo），24×24 近似路径风格
  与既有集一致。
- `Tooltip` 新增 `Color geom.Color`：零值保持 Spotlight；非零底色=Color、
  文字 OnDark（antd tooltip color 语义）。

### T3 · FloatButton 重写

- API 见 D1/D3/D4/D7；`FloatButton` 为薄组件，内部 `buildNode(ctx, opts)`
  供 Group 复用（opts：group shape、组内样式、菜单/面板上下文、首末项、
  水平分隔方向、固定/流内）。
- 视觉：root Box（Fill/Radius/Corners/Shadow）+ body Box（Fill hover 态）+
  content Stack（手工精确定位 icon/desc 按 UMD 公式）+ badge 叠层（D4）。
- Tooltip 组合：`*Tooltip` 实例跨重建持有；attach 先 RetargetAnchors 再
  合并 handler。
- 固定注册：`ctx.Scroll.RegisterFixed(ui.FixedItem{Content:n, Pin:..., Key:f})`
  返回 Empty；无 Scroll 祖先返回 n（流内回退）。`Disabled` 吞点击不吞 hover
  （与官方 CSS 一致）。
- 单测矩阵：默认/主色/方形/描述三态（icon+2行/icon+短/仅描述）/默认图标/
  空图标+描述/悬停色/禁用/无按压态/badge 全组合（dot/count/overflow/color/
  showZero/offset/small/方组位置）/Tooltip 显示隐藏/无 Scroll 回退/暗色/
  主题 token。

### T4 · FloatButtonGroup

- API 见 D5；非菜单 circle/square 面板；菜单 trigger/wrap/placement/动画/
  hover 桥接/click 外点 catcher/受控 open/onOpenChange/onClick/closeIcon；
  group shape 上下文覆盖子项；子项支持 FloatButton 与 FloatButtonBackTop
  （以及任意 ui.Widget 以普通节点渲染）。
- 菜单打开时 wrap 节点构建（每个子项按 group 上下文构建）；关闭时移除
  （leave 动画结束后 MarkDirty）；动画 Ticker 帧时钟锚定首帧。
- 外点 catcher：overlay 零尺寸条目 + 隐藏并集锚节点；重建 RetargetAnchors；
  卸载/关闭 Close。
- 单测矩阵：circle gap 16 高 152 / square 面板高度 163+分隔+首末角/触发按钮
  图标切换/click toggle/受控 open 与 onOpenChange/hover 进入离开/外点关闭且
  穿透/placement 四向 wrap 位置/动画中间态与终态/ReduceMotion 直落/组 shape
  覆盖/square 菜单分隔方向/子项回调/嵌套 Scroll 舞台/暗色。

### T5 · FloatButtonBackTop

- API 见 D6；Build：计算 visible（offset>=threshold）；返回 pinned 内容
  （hidden 时节点 invisible 但仍占 fixed layer 定位）；注册 AfterLayout 钩子
  轮询 offset（Target 或 scope）；翻转时更新 visible 状态 + 启动 fade；
  点击启动 Ticker 滚动动画（easeInOutCubic，450ms）+ OnClick；显隐/滚动
  动画共用帧时钟 Ticker；ReduceMotion 直落；重建保持状态。
- 单测矩阵：默认隐藏/visibilityHeight=0 显示/阈值边界（= 显示）/滚轮与
  ScrollTo 触发显隐/点击滚动到 0 且耗时 450ms/回调顺序/显隐 fade 透明度/
  Target 显式 Scroll/无 Scroll/组内 BackTop/ReduceMotion。

### T6 · 示例与 spec

- 11 卡：基本 / 类型 / 形状 / 描述 / 含有气泡卡片的悬浮按钮 / 浮动按钮组 /
  菜单模式 / 受控模式 / 弹出方向 / 回到顶部 / 徽标数；每卡舞台 Scroll
  360 高、StageWidth 宽（无滚动条），标注 `float-stage`；示例层状态文案
  （点击次数/滚动偏移/菜单状态）供审计断言。
- spec：structure.sections=11 卡标题，apiRows 与 main.go 一致（≤12 上限，
  完整 API 表放对齐卡）；用例覆盖几何（40×40、右下 24/48、方高 54/40、
  组高 152/163、wrap 位置/间距 16/56）、颜色（Elevated/Primary/hover/
  split/icon/desc/badge）、文本（HELP INFO 两行、HELP 单行、状态文案）、
  交互（点击计数、菜单 click/hover 开合、外点关闭、受控开关、placement 四向、
  BackTop 滚动显隐与回顶、badge count/dot）、暗色 spec.dark（关键卡）。
- `--audit` 绿、`--selfcheck` 通过；`--zoom=1.25` 抽样通过。

### T7 · 文档

- `antd-parity.md` FloatButton 行重写（对齐现有 API + 实测值 + 差异）；
  新增 `alignment-cards/floatbutton.md`（Props 全量对照、UMD 基线、demo 映射、
  已知差异、引擎 pinned 契约）；`coverage-audit.md` 补本轮台账；
  `wg/examples/README.md` 更新 floatbutton 行；`03-ENGINE.md`/`04-UI-INTERACTION.md`
  补 Scroll pinned 项契约说明（如已有固定层章节则追加）。

### T8 · §6A

- `TestProbeFloatButton100`：100 个混合实例（单按钮 default/primary/square+
  desc/badge/组 circle/square/菜单 open 组/BackTop）在 Scroll 视口内；
  mount+首帧、稳态帧、失效重绘（切换 badge/描述/菜单）、菜单开合动画帧
  预算；阈值参照既有组件（mount 250ms / 稳态 P95 16ms / 失效 best 30ms /
  动画帧 P95 16ms）；探针注册 gateprobe，covers 覆盖全部改动文件。

### T9 · 全量门禁与收口

`go build/vet/checkdeps/test ./wg/...`、wg-diag 全矩阵、110 窗真窗审计、
§6A、四目标交叉编译、`git diff --check`；`task verify → wg-gate run → close`；
停点：真窗复验（用户）→ 提交授权。

## 3. 明确不做（写进对齐卡）

CSS 类/DOM 元素属性（className/rootClassName/prefixCls/style/aria/restProps/
href/target/htmlType）、富 ReactNode、RTL、ConfigProvider 组件级配置与
PurePanel 内部组件、badge-debug 调试 demo、CSS 颜色过渡动画、多层阴影精确
合成（单层近似）、图标逐点复刻、Tooltip 自身几何重写。

## 4. 第二轮（antd 6.7.5 真窗反馈）

2026-12-25 用户确认以后统一以 **antd 6.7.5** 为准，并报五项差距，修复后
先人工真窗验证再跑全量门禁：

1. Wave 点击波纹（FloatButton/Group/BackTop，Button 同款 + active 态）。
2. default hover/active 对齐 Button：1px 描边 + 描边/前景主色（底不变）；
   primary hover/active 底转色。
3. 引擎 Scroll：`ShowScrollbar=false` + 贴边固定项不得构建滚动条节点。
4. placement 示例：四向菜单环绕居中不可见 100×100 相对盒（官方偏移）。
5. BackTop `ShowProgress` 2px 滚动进度环（6.6.0+）+ 官方 progress-ring 卡。

另补 6.7.5 `Content` 字段（`Description` 兼容）；见 `progress.md` 第二轮与
`issues.md` FLOAT-675-*。
