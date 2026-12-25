# Flex 人工对比验收矩阵（antd 5.29.3）

> 基准：antd 5.29.3 `components/flex/{index.tsx,interface.ts,utils.ts,style/index.ts,demo/*}`
> + 本地 UMD 实测（`.cache/antd-flex/umd/measure.html`，2026-12-25）。
>
> 图例：`已覆盖` / `部分` / `缺失` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能/布局域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 默认 justify=normal 等价 start；align=normal 等价 stretch | 已覆盖 | `TestFlexDefaultJustifyAlign`、UMD 实测；示例卡 geometry | T2 |
| F2 | vertical 主轴垂直（column） | 已覆盖 | `TestFlexJustifyValues`（vertical left/right start）、示例 basic 切换 | T2/T3 |
| F3 | justify 全 12 值 | 已覆盖 | `TestFlexJustifyValues`（start/center/end/between/around/evenly + 别名）；引擎 `TestWrapJustifyPerLine` / `TestSpaceAroundNoGap` | T1/T2 |
| F4 | align 全 10 值 | 已覆盖 | `TestFlexAlignValues`、`TestFlexBaseline`；`CrossBaseline` 引擎单测 | T1/T2 |
| F5 | wrap：nowrap/wrap/wrap-reverse（含 boolean 语义） | 已覆盖 | `TestFlexWrapAndReverse`、`TestWrapReverseAutoAndFixed`、UMD 实测 | T1/T2 |
| F6 | wrap 每行独立 justify | 已覆盖 | `TestWrapJustifyPerLine`（6 档含 gap）；示例 自动换行 gap=8 | T1 |
| F7 | wrap 每行 align-items stretch/baseline/固定尺寸回退起点 | 已覆盖 | `TestWrapAlignContentStretchAndStretchItems`、`TestCSSWrapGrowBasisShrink` | T1 |
| F8 | 多行默认 align-content normal→stretch 均分槽（双向轴） | 已覆盖 | `TestWrapAlignContentStretchAndStretchItems`、`TestVerticalWrapAndReverse`（列槽 106.67） | T1 |
| F9 | wrap-reverse 反向行序/列序与 cross-start 反转 | 已覆盖 | `TestWrapReverseAutoAndFixed`、`TestVerticalWrapAndReverse` | T1 |
| F10 | gap 预设 small=8/middle=16/large=24 + 自定义 numeric/px 单双值 | 已覆盖 | `TestFlexGapPresetsAndCustom`（medium=0 非预设）；`TestCSSFlexWrapGrowBasisShrink` | T2 |
| F11 | flex 简写 grow/shrink/basis（1/auto/none/1 1 auto/0 0 120px/%） | 已覆盖 | `TestFlexShorthand`、`TestFlexShorthandParser`、`TestCSSFlexGrowShrinkBasis` | T1/T2 |
| F12 | 空子项 `:empty` display:none（0×0 不占位） | 已覆盖 | `TestFlexEmptyChildren` | T2 |
| F13 | 块级宽度默认铺满 + FillWidth 覆盖 | 已覆盖 | `TestFlexBlockWidthDefaultAndOverride` | T2 |
| F14 | 嵌套组合（space-between 外层 + 右列 vertical/flex-end/space-between + padding） | 已覆盖 | 示例 组合使用 + spec 2 用例（geometry/yAnchor/yBottomAnchor） | T3/T4 |
| F15 | CSS wrap 内 grow/basis/shrink 分配 | 已覆盖 | `TestCSSWrapGrowBasisShrink` | T1 |
| F16 | 垂直 Flex 默认 stretch / align start/end/center | 已覆盖 | `TestFlexAlignValues`（vertical 分支）、`TestFlexDefaultJustifyAlign`（UMD 实测） | T2 |
| F17 | 示例宽度跟随窗口 resize（官方 width:100% 语义） | 已覆盖 | `TestFlexDemosFollowViewportResize`（1100→1500→650：25% 块宽变化 + wrap 行高增减）；`--audit --width=1300` 块宽 226→281 / wrap 高 112→72；组合 Card 固定 620 保留（官方） | T3/T4 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 根无自身视觉（margin/padding 0） | 已覆盖 | UMD computed 实测；wg 容器无 Box spec | T0/T2 |
| V2 | 对齐/换行后的实际绘制像素与布局一致 | 已覆盖 | `TestFlexVisualPixels`（space-between + center 三色块像素 + gap 背景采样） | T5 |
| V3 | 默认 stretch 拉高/拉宽自动尺寸子项 | 已覆盖 | `TestFlexDefaultJustifyAlign`、`TestWrapAlignContentStretchAndStretchItems` | T2 |
| V4 | 官方 align demo 盒（600×120/圆角6/1px #40a9ff 边框） | 已覆盖 | 示例 alignBox + spec 几何；边框颜色像素未单列（视觉由任务/几何覆盖） | T3 |

## 示例域（官方 5 demo 映射）

| demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic | 基本布局 | 已覆盖 | Radio 切换 horizontal/vertical；4 块宽 25%（随窗口：1100→231 / 1300→281）高 54；spec 2 用例 |
| align | 对齐方式 | 已覆盖 | Segmented 切 6/3 档；盒 600→视口宽（1100 内容 904）×120；4 Primary Button；spec 8 用例（start/center/end/between/around/evenly + align center/end） |
| gap | 设置间隙 | 已覆盖 | Radio small/middle/large/customize + Slider 0–100（宽度随窗口）；spec 4 用例（8/16/24/20） |
| wrap | 自动换行 | 已覆盖 | wrap + gap small；24 Button 随窗口换行（1100 高 112 / 1300→72 / 650→152）；spec 折行/列距 8/高度 ≥96（默认 1080） |
| combination | 组合使用 | 已覆盖 | 外层 row 300 高 + 媒体 273×300 + 右侧 345×300 padding32；spec 2 用例 |
| —（N/A） | — | N/A | component/CSS 类/DOM/富 Node/RTL（无官方 demo 依赖） |

## API 域（仅 CSS 类/DOM 类属性与富 Node 记 N/A）

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | vertical | 已覆盖 | `Vertical bool` | T2 |
| A2 | wrap（bool/nowrap/wrap/wrap-reverse） | 已覆盖 | `Wrap FlexWrap` 三值 | T2 |
| A3 | justify（全部 CSS 关键字） | 已覆盖 | `Justify FlexJustify` 全 12 常量 | T2 |
| A4 | align（全部 CSS 关键字含 baseline/self-*） | 已覆盖 | `Align FlexAlign` 全 10 常量 + `CrossBaseline` | T1/T2 |
| A5 | flex CSS 简写 | 已覆盖（常用语法） | `Flex string` 解析 + CSS 引擎分支；全局关键字 inherit/unset/revert 未做（已知差异） | T1/T2 |
| A6 | gap 预设/数值/字符串 | 已覆盖（px 形态） | `Gap FlexGap`；非 px 单位（em/rem/%/vw）已知差异 | T2 |
| A7 | component（DOM 元素/自定义组件类型） | N/A | wg 无 DOM 标签/组件类型 | — |
| A8 | prefixCls/rootClassName/className/style/classNames | N/A | CSS 类/内联样式体系；Width/Height/FillWidth 为 wg 尺寸扩展 | — |
| A9 | children（ReactNode） | 已覆盖（widget 组合） | `Children []ui.Widget`；富 ReactNode N/A | T2 |
| A10 | ConfigProvider direction=RTL / flex 全局上下文 | N/A | wg ConfigProvider 仅主题 | — |
| A11 | 其余 DOM restProps/ARIA | N/A | wg 无 DOM | — |
| A12 | 状态查询/回退 | N/A | Flex 无状态/回调（antd 同） | — |

## 待办概览

（无——T0–T8 完成；verify PASS tree=99adac88，全量门禁 PASS tree=022c75f2
（264 步/105 探针/浅色 110/110+暗色 15/15），任务 CLOSED，等待真窗复验与提交授权）
