# Card antd 对齐 · 覆盖矩阵（T0，2026-12-10）

范围：现有 API（Title/Content/Footer/Cover/Actions/Padding/Elevated）。
官方 5.29.3 demo 逐条映射（「已有/缺/不适用」，缺项按 D9 台账标注）。

## 1. 功能域

| 项 | 状态 | 证据/理由 |
|---|---|---|
| 分段结构 head→cover→body→actions | 已覆盖 | card_test.go 结构断言；官方 source 顺序 |
| 头 56（55 行 + 1 线）、行内距 0 24、垂直居中、margin-bottom −1 | 已覆盖 | 度量断言 + audit 头高 56 / 正文顶 80 |
| 正文内距默认 24（bodyPadding） | 已覆盖 | 度量 (25,80)；audit Δ0 |
| actions 行 46 + 顶线 1 = 47、等分、竖线 1×22、项居中、Pointer | 已覆盖 | 度量断言 + audit 47/99/×2/centeredIn Δ0 |
| cover 顺序/全面宽/出血 −1（无头含顶） | 已覆盖 | 度量 240×120 (0,56)/(0,0)；audit Δ0 |
| Elevated=borderless（无描边+阴影） | 已覆盖 | 度量 Box 断言 + 像素（顶缘白、外侧压暗） |
| 描边色 colorBorderSecondary=Split | 已覆盖 | 度量 + 像素 #F0F0F0 + audit Δ0 |
| Footer（wg 扩展） | 已覆盖 | 三段式 demo + 结构断言（官方无 footer prop） |
| Padding 自定义 | 已覆盖 | 字段语义=正文内距；默认 24 |
| Label.Weight（16/600 标题表达） | 已覆盖 | font.Weight 断言（demo 复现官方字重） |
| extra | 缺（D9） | 官方 basic demo 右角链接——未实现 |
| size small（头 38/内距 12） | 缺（D9） | 官方 basic small 卡——未实现 |
| hoverable（hover 边框透明+cardShadow） | 缺（D9） | 官方 meta/in-column hover 形态——未实现 |
| bordered/variant 显式枚举 | 缺（D9） | wg 以 Elevated 反向映射（true=borderless） |
| Card.Meta（avatar/title/desc） | 缺（D9） | 官方 meta/flexible-content/loading demo |
| Card.Grid（33.33%/投影线/hover） | 缺（D9） | 官方 grid-card demo |
| tabList/tabBarExtraContent/onTabChange/tabProps | 缺（D9） | 官方 tabs/component-token demo |
| loading（Skeleton 替换正文） | 缺（D9） | 官方 loading demo |
| type=inner（头底 fillAlter/正文 16 24） | 缺（D9） | 官方 inner demo |
| styles/classNames/RTL | 缺（D9） | 无 CSS/DOM 体系 |

## 2. 外观域

| 项 | 状态 | 证据 |
|---|---|---|
| 描边 1px #F0F0F0 实色（设备像素对齐） | 已覆盖 | 像素 (x+100, y)=F0F0F0 |
| 圆角 8 外部透底 | 已覆盖 | 像素 (x,y)=页背景 |
| 头/actions 通栏线 | 已覆盖 | 像素近色扫描 + audit 线色 Δ≤12 |
| borderless 阴影存在且顶缘无描边 | 已覆盖 | 像素（外侧压暗、顶缘 Surface） |
| 阴影三层→单层近似 | 部分（标注） | 引擎 ShadowSpec 单层，Elevation[0] 近似 |
| 标题 16/600 颜色 heading | 部分（标注） | 由标题组件自带（demo 用 Label 16/SemiBold） |
| actions 悬停转主色 | 部分（标注） | 官方 CSS 继承对任意 widget 不可移植，内容组件自管 |
| cover 顶角圆角裁剪（LG LG 0 0） | 部分（标注） | 无分角裁剪原语；演示封面为透明底组合 |
| head-title 文本省略 | 部分（标注） | 任意 widget 不强制 ellipsis |

## 3. 示例与验收域

| 官方 demo | wg demo | 状态 |
|---|---|---|
| basic | 三段式卡片（300） | 部分（缺 extra/small；标题+正文+内距对齐） |
| border-less | 无边框卡片（300） | 已覆盖（Elevated 映射） |
| component-token | — | 不适用（无 ConfigProvider 组件级 token；D9） |
| flexible-content | — | 缺（hoverable+Meta；D9） |
| grid-card | — | 缺（Card.Grid；D9） |
| in-column | 多列卡片（行 900 三等分） | 已覆盖 |
| inner | — | 缺（type=inner；D9） |
| loading | — | 缺（loading；D9） |
| meta | — | 缺（Card.Meta；D9） |
| simple | 简单卡片（300） | 已覆盖 |
| tabs | — | 缺（tabList；D9） |

spec：6 段 26 用例 + structure（sections×6/apiRows=8）；audit failed=0（33 findings）。

## 4. API 域

| API | 状态 |
|---|---|
| NewCard(content) | 对齐（默认 outlined） |
| Title / Content / Cover / Actions | 对齐 |
| Footer | wg 扩展（正文段追加） |
| Padding（geom.Insets，默认 24） | 对齐（=body padding） |
| Elevated（false=outlined / true=borderless） | 映射对齐（异常语义见 D3） |
