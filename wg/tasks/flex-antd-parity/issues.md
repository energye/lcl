# Flex 已知问题登记

> 本任务按 antd 5.29.3 现有实现收口；实现/修复过程中发现的问题在此登记。

## OPEN

（暂无）

## CLOSED

- ~~FLEX-SPACE-AROUND-FACTOR~~：`placeFlex` 的 space-around 首项偏移用
  `slack/visible`（比 CSS 多一倍）；抽 `mainJustify` 统一实现（around 首端
  free/(2n)、项间 free/n；evenly free/(n+1)），`placeWrap` 复用。证据：
  `TestSpaceAroundNoGap`、`TestWrapJustifyPerLine`、UMD 600→70/270/470。
- ~~FLEX-WRAP-IGNORES-JUSTIFY~~：`placeWrap` 只按 gap 排 x，忽略
  `SetMainAlign`；改为每行独立 `mainJustify`。证据：
  `TestWrapJustifyPerLine`、示例对齐方式。
- ~~FLEX-WRAP-NO-STRETCH-REVERSE-CONTENT~~：`placeWrap` 不处理交叉轴
  stretch/baseline、无 align-content stretch 槽、无 wrap-reverse；按 D5
  重写（行槽均分、行内 stretch/baseline、reverse 行序/列序）。证据：
  `TestWrapAlignContentStretchAndStretchItems`、`TestWrapReverseAutoAndFixed`、
  `TestVerticalWrapAndReverse`。
- ~~FLEX-CSS-SHORTHAND-MISSING~~：无 `flex` 简写（grow/shrink/basis）；
  新增 `FlexItemStyle` + CSS 分支（单行/换行、auto/px/%），旧 SetFlex 路径
  保持。证据：`TestCSSFlexGrowShrinkBasis`、`TestCSSWrapGrowBasisShrink`、
  `TestFlexShorthand`。
- ~~FLEX-DEMO-STATE-NO-REBUILD~~：Flex 示例的状态控件点击只重建控件自身，
  外层 Flex 结构不随 vertical/justify/align/gap 变化；新增 `flexDemoWidget`
  + 控件回调 `MarkDirty()` 重建 demo 子树。证据：`flex --audit failed=0`。
- ~~FLEX-DEMO-FIXED-WIDTH~~（真窗反馈）：自动换行/基本布局等 demo 使用
  固定 600/620 宽，调整窗口无重排；`adaptiveFrame` 改用 `doc.StageWidth(ctx)`
  （登记 `ViewportSize` 依赖）+ 窗口 resize 重建，基本布局 25% 块、对齐盒、
  间隙 Slider、自动换行均跟随窗口宽度；组合使用官方 Card 固定 620 保留。
  回归：`TestFlexDemosFollowViewportResize`（1100→1500→650 块宽与换行高度变化）、
  `--audit --width=1300` 实证块宽 226→281、wrap 高度 112→72。

> 备注：`CrossBaseline` 在无文本子项按边框盒底边合成；字体基线由 wg 文本
> 排版度量提供（与浏览器字体度量存在亚像素差，布局语义一致）。

## 保留差异（非缺陷，入对齐卡）

- `component`：DOM 元素/自定义组件类型，wg 无 DOM 标签（N/A）。
- CSS 类/DOM 属性：`prefixCls/rootClassName/className/style/classNames`、DOM
  restProps/ARIA（N/A）。
- 富 ReactNode children：wg 以 `[]ui.Widget` 组合表达。
- RTL / ConfigProvider direction、全局 flex 配置：wg 仅主题 ConfigProvider（N/A）。
- gap 非 px CSS 单位（em/rem/%/vw 等）：wg DIP 布局无 CSS 单位解析器（已知差异）。
