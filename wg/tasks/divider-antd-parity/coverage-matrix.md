# Divider · 现状覆盖矩阵（T0 基线，2026-12-14）

图例：已覆盖 / 部分 / 缺失 / N/A（wg 无对应概念）

## 功能域

| 项 | 现状 | 说明 |
|---|---|---|
| 水平分隔线 | 部分 | 固定 Length=120，非 antd 通栏语义 |
| 竖直分隔线 | 部分 | 固定 Length=32 / 可调 Thickness，非 0.9em |
| 带文字（children） | 部分 | 有 Text，但字号/行高/内距/orientation 与官方不符 |
| type（vertical） | 部分 | Vertical bool 已有 |
| orientation center/start/end | 缺失 | 无 |
| orientationMargin | 缺失 | 无 |
| plain | 缺失 | 无 |
| dashed / variant(dashed/dotted/solid) | 缺失 | 无 |
| size(small/middle/large) | 缺失 | 无 |
| 块级外边距（24/16/8） | 缺失 | 无 margin |
| ComponentToken（3 件） | 缺失 | 无 Tokens |
| 富 Node children | N/A | wg 以 Text string 表达 |
| className/style/rootClassName/prefixCls | N/A | 无 CSS 类体系 |
| role/ARIA | N/A | 无 DOM |

## 外观域

| 项 | 现状 | 说明 |
|---|---|---|
| 线色 colorSplit | 部分 | 旧实现用 Color.Border；应为 Split |
| 文字色 colorTextHeading | 部分 | 旧用 TextMuted；官方 = Text |
| 字号/权重 16/500（plain 14/400） | 缺失 | 旧统一 14/常规 |
| 行高 25.14/22 | 缺失 | 旧默认行高 |
| span 内距 1em | 缺失 | 旧 gap 12 |
| 线段 5%/95%（剩余宽） | 缺失 | 旧 1:1 |
| dashed 3/2、dotted 1/1 | 缺失 | 旧无 |
| 竖线 0.9em + marginInline 8 | 缺失 | 旧 32×Thickness + 0 |
| 线垂直位置 translateY(50%) quirk | 缺失 | with-text 新语义 |
| 明暗双主题 | 部分 | 依赖 Color.Split/Text（本轮验证） |

## 示例域

| 项 | 现状 | 说明 |
|---|---|---|
| horizontal / with-text | 部分 | 2 卡，旧 API 固化错语义 |
| size / plain / vertical / variant / component-token | 缺失 | 无 |
| customize-style | N/A | style 覆盖无对应；卡内注明 |
| spec.json | 缺失 | 无审计用例 |

## API 域

| 项 | 现状 | 说明 |
|---|---|---|
| Vertical/Text | 部分 | 保留语义 |
| Length/Thickness/Color | 需删除 | 非 antd API（破坏性，示例同步） |
| Orientation/OrientationMargin/Plain/Variant/Dashed/Size/Tokens | 缺失 | 本轮新增 |

## 验证手段缺口

- 单测：旧 TestDividerSize 固化 Length 语义（须重写）；
- 像素：无；
- §6A：无 Divider 探针；
- 台账：antd-parity 行「对齐」名不副实（T0 改「部分」）。
