# Descriptions 覆盖矩阵（antd 5.29.3）

> 状态：T5 收口（2026-12-13）。图例：✅已覆盖 ▢部分 ✗缺失 N/A 不适用。

## 功能

| 项 | 官方语义 | wg 现状 | 状态 | 验证手段 |
|---|---|---|---|---|
| 行分组 | `getCalcRows`：span 累计≥column 换行、超出截断 | 同（filled/拉伸齐全） | ✅ | 网格单测 |
| 行尾拉伸 | 行未满时末项 span 补满 | 同 | ✅ | 网格单测+spec 几何 |
| span='filled' | 断行并补满当前行 | `Filled` 字段 | ✅ | 网格单测+spec |
| column 响应式默认 | ≥768→3 / ≥576→2 / else 1 | 同（按视口） | ✅ | 单测+spec |
| layout=vertical | 列网格；label 行+content 行 | 同（随 column 分列） | ✅ | spec+几何 |
| bordered | 外框+内网格线，label 底 | 同（Split 线+FillAlter） | ✅ | 像素+几何 |
| size 三档 | bordered 16/24、12/24、8/16；plain 底距 16/12/8 | 同 | ✅ | 单测+spec |
| colon | 默认 true；plain 显示（2/8 间距） | `Colon *bool` 同 | ✅ | 单测+spec |
| 多行/换行内容 | 内容撑高 | 内容驱动 | ✅ | 单测+spec |
| Widget 内容 | children 任意节点 | 自然排版（不参与列宽求解） | ✅ | spec+单测 |
| label/content 字色 | bordered label=.65，plain label=.45，content=.88 | 同 | ✅ | 像素 |
| 冒号显隐 | bordered/竖排 bordered 无；竖排 plain 有 | 同 | ✅ | 像素+spec |
| 动效 | 无 | 无 | ✅ | — |

## 外观

| 项 | 官方 | wg 现状 | 状态 |
|---|---|---|---|
| label 底 | colorFillAlter（rgba .02 / dark .04） | 新 token FillAlter | ✅ |
| 网格线/外框 | colorSplit 1px + 外框圆角 8（内 7） | 同 | ✅ |
| 内距 | 见 size 行 | 同 | ✅ |
| plain 行结构 | 格 pad 顶/左 1、右 16（末 0）、底 16/12/8（末 0） | 同 | ✅ |
| 标题 | 16/24/600 + 底距 20 | 同 | ✅ |
| extra | 右对齐、`colorText` 14 | 右对齐 | ✅ |

## 示例与验收

| 项 | 官方 demo | wg 现状 | 状态 |
|---|---|---|---|
| basic | ✅ | 「基本」 | ✅ |
| border | ✅（span2/3、多行） | 「带边框」 | ✅ |
| vertical | ✅（span2） | 「垂直」 | ✅ |
| vertical-border | ✅ | 「垂直带边框」 | ✅ |
| size | ✅（Radio 真切换） | 「自定义尺寸」Radio 真切换 | ✅ |
| block | ✅（filled） | 「整行」 | ✅ |
| text | ✅（多行+Table 内容） | 「复杂文本」 | ✅ |
| padding | ✅（600 定宽换行） | 「间距」 | ✅ |
| responsive | column/span 断点对象 | 不支持（N/A，理由入卡） | N/A |
| style | styles/labelStyle/contentStyle | 无 CSS 体系 | N/A |
| jsx | children JSX 写法 | items 数据 API 等价 | N/A |
| component-token | 组件 token 定制 | wg 主题全局 token，无组件级定制 | N/A |
| spec | — | 9 段 25 用例全绿 | ✅ |
| 审计 | — | pages=30 failed=0 | ✅ |

## API

| 项 | 官方 | wg | 状态 |
|---|---|---|---|
| title/extra | ReactNode | string/ui.Widget | ✅ |
| bordered/layout/size | ✅ | ✅ | ✅ |
| column number | ✅ | ✅ | ✅ |
| column breakpoints | ✅ | ✗（N/A） | N/A |
| colon | ✅ | `Colon *bool` | ✅ |
| items.label/children | ReactNode | Label/Content string + Widget | ▢（富 label N/A） |
| span number | ✅ | ✅（行尾截断） | ▢（行尾拉伸 T1） |
| span='filled' | ✅ | `Filled bool` | ✅ |
| span screens | ✅ | ✗（N/A） | N/A |
| styles/classNames/labelStyle/contentStyle | ✅ | ✗（无 CSS 体系） | N/A |
| Item.Extra | 官方无 | wg 扩展（保留，卡内标注） | ✅ |
| id/className/rootClassName | ✅ | ✗（无 DOM） | N/A |
