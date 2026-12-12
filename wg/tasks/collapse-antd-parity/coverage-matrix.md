# Collapse antd 对齐 · 覆盖矩阵（T0，2026-12-12）

范围：现有 API（Panels{Title,Content} + 多开/手风琴语义）。
官方 5.29.3 demo 逐条映射（「已有/缺/不适用」，缺项按 D1 台账标注）。

## 1. 功能域

| 项 | 状态 | 证据/理由 |
|---|---|---|
| 默认多开（accordion=false） | 缺（改前默认单开） | T1：Accordion 默认 false；点击 append/remove |
| 手风琴独占 + 点击已开项全收 | 已有（语义重排） | T1：Accordion=true；ActiveKeys 数组 |
| activeKey 数组序 = 激活先后 | 缺（改前 OpenSet bool 序） | T1：ActiveKeys 追加/移除保序 |
| onChange 收到最新 key 数组 | 缺（改前 func(int)） | T1：OnChange func([]int) 副本 |
| 初始展开（defaultActiveKey 等价） | 已有（Open/OpenSet） | T1：ActiveKeys 初始值 |
| 表头点击切换（整行命中 + Pointer） | 已有 | 保留（Label collapse 锚） |
| 表头键盘 Enter 切换 + Tab 聚焦 | 缺 | T1：rc-collapse 仅 Enter |
| 展开/收起 0.2s height+opacity | 缺 | T1：Controller+Ticker（D6） |
| 箭头 0.3s transform 旋转 | 缺 | T1：独立 Controller（D6） |
| 关闭后内容不渲染（forceRender=false 等价） | 已有 | T1：visible 状态机（D8） |
| disabled / collapsible=header·icon | 缺（D1） | 官方 collapsible demo——不实现 |
| extra / showArrow | 缺（D1） | 官方 extra/noarrow demo——不实现 |
| size small/large | 缺（D1） | 官方 size demo——不实现 |
| bordered=false / ghost | 缺（D1） | 官方 borderless/ghost demo——不实现 |
| expandIcon / expandIconPosition=end | 缺（D1） | 官方 custom——不实现 |
| forceRender / destroyOnHidden | 缺（D1） | 不实现 |
| 嵌套面板（mix） | 缺（D1） | 任意 widget 可嵌套（组合语义），不建 demo |

## 2. 外观域

| 项 | 状态 | 证据 |
|---|---|---|
| 根容器 fillAlter 底 + 1px #D9D9D9 描边 + 圆角 8 | 缺（改前无根容器） | T1 度量 + T4 像素 |
| 项间 1px 分隔线（末项无） | 缺 | T1 + T4 |
| 表头 46（内距 12/16 + 行盒 22）、flex-start | 缺（改前 36） | T1 度量 + T3 几何 |
| 箭头 12×12 colorText、icon 盒 24×22、右距 12 | 缺（改前字符箭头） | T1 度量 + T3 几何 |
| 展开箭头 rotate 90° | 缺 | T1 |
| 内容区白底 + 顶线 1px + 内距 16 | 缺（改前内距拼凑） | T1 + T3 + T4 |
| 首项顶角/末项内容底角 8 | 缺 | T1 Corners + T4 像素 |
| 文字色 .88 / 分隔色 #D9D9D9 | 部分（Text 已等价） | T3 颜色断言 |
| 内容文本行高 22 | 部分（标注） | 内容组件自管（Label 1.5→21，差 1px，D-list 5） |
| 表头 :focus-visible 轮廓 | 缺（标注） | D7 不绘制 |

## 3. 示例与验收域

| 官方 demo | wg demo | 状态 |
|---|---|---|
| basic | 基础多开（初始首开） | 已覆盖（无 extra） |
| accordion | 手风琴 | 已覆盖 |
| size | — | 缺（D1） |
| borderless | — | 缺（D1） |
| ghost | — | 缺（D1） |
| custom（自定义图标+extra） | — | 缺（D1） |
| noarrow | — | 缺（D1） |
| extra | — | 缺（D1） |
| collapsible | — | 缺（D1） |
| mix（嵌套） | 组合能力天然支持，不建 demo | 部分（D1） |
| component-token | — | 不适用（无 ConfigProvider 组件级 token） |

## 4. 审计与门禁域

| 项 | 状态 | 证据 |
|---|---|---|
| collapse-toggle 模板（点击表头全帧变化） | 已有 | `wg/examples/internal/audit/spec.go` |
| spec 几何/颜色断言（根/头/内容/线/角） | 缺（改前 5 浅例） | T3 |
| 像素回归（根/线/底角/内容底色） | 缺 | T4 |
| §6A 100 实例探针 | 缺 | T5 |
