# FloatButton 已知问题登记

> 本任务第一轮按 antd 5.29.3 现有实现收口；2026-12-25 用户确认真窗基准为
> **antd 6.7.5**（以后统一以 6.7.5 为准），第二轮按真窗反馈补齐 6.7.5 差距。
> 实现/修复过程中发现的问题在此登记。

## OPEN

（暂无）

## CLOSED

（实现后登记）

## 保留差异（非缺陷，入对齐卡）

- CSS 类/DOM 元素属性：`className/rootClassName/prefixCls/style/aria-label`/
  DOM restProps、`href/target/htmlType`（`<a>`/`<button>` 原生语义；wg 无
  浏览器导航/HTML 表单，OnClick 为动作通道）。
- 富 ReactNode：`icon/description/tooltip/closeIcon/children` 以 string /
  ui.Widget 表达。
- RTL、ConfigProvider 组件级 floatButtonGroup 配置、PurePanel 内部组件、
  `badge-debug` 调试 demo（动态 radius token）。
- 阴影单层近似（Elevation[1]）、hover/active 颜色无 CSS 过渡、波纹透明度
  尾巴 1.2s 截断（官方 2s）、Tooltip 委托 wg Tooltip 既有几何、图标 outline
  近似、disabled 保持常态视觉（不引入 Button disabled 专色）。

## 已关闭（本轮）

- ~~FLOAT-RASTER-CLIP-MULTICOL~~：local-dirty-runtime 探针在 FloatButton
  悬停重建后出现 1 像素（星形尖端）局部≠全量。根因：精确面积光栅
  `addEdgeRow` 多列分支按整行高度计算，部分行高浅斜边/裁剪交点边在裁剪
  边界处覆盖算错（尖端 25 vs 100）。修复：按列切段 `dir·(yHi−yLo)·(列右缘−
  段均 x)`；回归 `clip_coverage_test.go`（裁剪区逐位一致 + 墨量=面积）。
- ~~FLOAT-TEXT-WRAP-32~~：32px 限宽描述 `HELP INFO` 在 wg 排版中因行尾空格
  占宽超限退化为逐字硬断（3 行 → 方按钮高 70，官方为 2 行高 54）。修复：
  `wrapShaped` 断点按去尾空白宽度判定（CSS 行尾空格悬挂）；回归
  `TestWrapTrailingSpaceHangs`。
- ~~FLOAT-MENU-ANIM-DIR~~：菜单动画位移方向向量乘 40 后又乘 40（首帧偏移
  1600px）；单测 `TestFloatButtonGroupAnimation` 暴露，方向改单位向量。
- ~~FLOAT-REDUCE-MOTION-MID~~：动画中途切 ReduceMotion 时 `animating` 未
  snap 到终态；Build 中 animDur<=0 时收口 animating=false/closing=false/
  animP=1；单测 `TestFloatButtonGroupReduceMotion`。
- ~~FLOAT-PINNED-SCOPED-LABEL~~：`doc.Scoped` 前缀装饰作用于 Slot 内容，
  固定层贴边节点不在 Slot 子树内（局部重建换节点后前缀丢失），且状态标签
  直接挂 Slot 节点也会被前缀跳过；改为组件新增 `HitLabel` 诊断扩展 + 示例
  唯一标签，示例舞台/状态标签挂外层 Box（doc/helpers.go 保持原样）。
- ~~FLOAT-675-WAVE~~：真窗反馈所有按钮点击无波纹/无反馈（6.7.5 FloatButton
  内部渲染 Button）。修复：FloatButton/Group 触发与子项/BackTop 统一挂
  `waveState`（`tapHandlerPressed` + press + wave 节点 + `&wave` Ticker
  身份避免与 BackTop fade/scroll Ticker 冲突），同时补 active 按压态；
  Wave 颜色沿用 getTargetWaveColor；回归 `TestFloatButtonWaveAndContent`、
  audit basic `wave ×1`、local-dirty-runtime 波纹过期后逐字节一致。
- ~~FLOAT-675-HOVER~~：真窗反馈 default 悬停底变灰与背景混、官方改轮廓与
  图标色（6.7.5 Button 语义）。修复：默认 1px 描边 Border，hover 描边+前景
  转 PrimaryHover、active 转 PrimaryActive（底不变）；primary hover/active
  底转 PrimaryHover/PrimaryActive；回归 `TestFloatButtonVisualColors`
  像素断言（normal/hover/active + dark 描边）。
- ~~FLOAT-675-SCROLLBAR~~：真窗反馈每张示例卡右侧都有滚动条。根因：`Scroll.
  Build` 单轴分支在 `ShowScrollbar=false` 且存在贴边固定项时仍走 stack
  并无条件挂入 barNode。修复：仅 `show` 时构建/挂入滚动条节点；回归
  `TestScrollHiddenScrollbarWithFixedItem`；追加反馈：回到顶部/进度环内容
  可滚动应显示滚动条，两张卡改 ShowScrollbar=nil（溢出自动），静态卡保持
  false；回归 `TestScrollAutoScrollbarWithFixedItem`。
- ~~FLOAT-675-PLACEMENT~~：真窗反馈四向按钮在右下角且中间有可见方块。
  修复：示例按 6.7.5 官方 placement demo 用 100×100 内层 Scroll 视口复刻
  相对定位上下文（不可见盒），四组官方偏移 30/−20/30/80、80/30/−20/30；
  audit 增加 trigger 相对 place-box 几何断言。
- ~~FLOAT-675-PROGRESS~~：真窗反馈官方回到顶部示例有按钮边缘滚动进度条
  （6.6.0+ showProgress）。修复：`FloatButtonBackTop.ShowProgress` +
  `floatProgressNode`（2px 环：圆 AddArcBand / 方 EvenOdd 环+楔形裁剪，
  Primary/Split，12 点顺时针）+ `ScrollScope.ScrollMax` + AfterLayout
  同帧 MarkNeedsPaint；示例新增进度环卡（官方 progress-ring）；回归
  `TestBackTopShowProgress`、audit 进度环初始 Split→滚动后 Primary。
