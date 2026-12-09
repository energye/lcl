# Calendar 对齐矩阵（antd 5.29.3）

> 状态列：`已覆盖`（对齐且被示例/spec/单测验证）/ `部分` / `缺失` / `N/A`（不适用）。
> 验证手段：U=官方 UMD 实测、S=单测、A=--audit spec、P=像素用例。

## 功能域

| 能力（官方） | 现状 | 目标 | 验证 |
|---|---|---|---|
| value 即视图（面板月=value 月） | 缺失（独立 view 状态） | 已覆盖 | S/A |
| 默认值 = 今天（选中态） | 缺失（零值未选） | 已覆盖 | S/A |
| 42 格恒 6 行含相邻月日期 | 缺失（当月空格） | 已覆盖 | U/S/A |
| 相邻月点选 → 视图跟随 | 缺失 | 已覆盖 | S/A |
| 星期表头 zh 周一首 | 已覆盖 | 已覆盖 | U/A |
| 年 Select（±10 年/20 项，validRange 限定） | 缺失（按钮导航） | 已覆盖 | U/S/A |
| 月 Select（12 项，边界年钳制） | 缺失 | 已覆盖 | U/S/A |
| 模式切换 Radio.Button（月/年） | 部分（自创按钮） | 已覆盖 | U/S/A |
| onSelect(date,{source}) 每次点选 | 部分（无 source） | 已覆盖 | S |
| onChange(date) 仅日期变化 | 缺失 | 已覆盖 | S |
| onPanelChange(date,mode) 面板变化+模式切换 | 部分（语义错误） | 已覆盖 | S |
| 模式切换只发 onPanelChange | 缺失 | 已覆盖 | S |
| 重复点选中日只发 onSelect | 缺失 | 已覆盖 | S |
| 年面板 3×4，点月保持年面板 | 缺失（切回月面板） | 已覆盖 | U/S/A |
| validRange 范围外禁用（not-allowed） | 部分 | 已覆盖 | S/A |
| 年/月选择 dayjs clamp（月长钳日） | 缺失 | 已覆盖 | U/S |
| DateCellRender（数字下内容） | 已覆盖 | 已覆盖 | A |
| MonthCellRender（月格内容） | 缺失 | 已覆盖 | A |
| headerRender 自定义页头 | 缺失 | N/A（D11 不支持） | — |
| showWeek 周数列 | 缺失 | N/A（D11） | — |
| fullscreen=false 迷你卡 | 缺失 | N/A（D11） | — |
| locale 切换（周首/文案） | 缺失 | N/A（D11 固定 zh） | — |
| 农历/节假日 | 缺失 | N/A | — |
| 键盘方向键导航 | 缺失 | N/A（D11） | — |

## 外观域

| 项 | 现状 | 目标 | 验证 |
|---|---|---|---|
| 页头右对齐/padding 12 0/高 56 | 缺失 | 已覆盖 | U/A |
| 年 Select 触发行（32/11/chevron 12/圆角 6/hover 边框 #4096FF） | 部分（34/▾） | 已覆盖 | U/P |
| 月 Select 位置（左边距 8） | 缺失 | 已覆盖 | U/A |
| 模式组维度（46×32/padding 0 15/行高 30/组圆角） | 缺失 | 已覆盖 | U/P |
| 模式组选中白底主色边字 / hover 主色 | 缺失 | 已覆盖 | U/P |
| 面板顶 1px colorSplit、无外框 | 部分（整卡边框） | 已覆盖 | U/P |
| body padding 8 0、表格等分 7 列 | 部分 | 已覆盖 | U/A |
| 周表头（22 高/右对齐/pad-right 12/14 Text） | 部分（30 左对齐 muted） | 已覆盖 | U/A |
| 日期格 116 高（border 2/内距 4 8 0/值 24 右对齐/内容 86） | 部分（52 居中） | 已覆盖 | U/P |
| 选中浅蓝底 #E6F4FF + 主色字 | 部分（主色实底白字） | 已覆盖 | U/P/A |
| 今天顶边主色 + 数字 colorText | 部分（描边全周+主色字） | 已覆盖 | U/P/A |
| hover rgba(0,0,0,.04) | 缺失 | 已覆盖 | U/P |
| 非本月/禁用数字 rgba(0,0,0,.25) | 部分 | 已覆盖 | U/P |
| 年面板月格几何/值文本/选中态 | 部分（4×3/64 高） | 已覆盖 | U/P |
| Select 下拉浮层（圆角 8/内距 4/选中 #E6F4FF+600） | 部分（圆角 4/选中 #BAE0FF） | 已覆盖 | U/P |

## 示例与验收域

| 项 | 现状 | 目标 | 验证 |
|---|---|---|---|
| basic（默认月历） | 部分 | 已覆盖 | A |
| notice-calendar（双域 Badge/月内容） | 部分 | 已覆盖 | A |
| select（受控值+Alert+回调同步） | 缺失 | 已覆盖 | A |
| validRange 能力演示 | 部分 | 已覆盖 | A |
| week / customize-header / card / component-token / lunar | 缺失 | N/A（台账标注） | — |
| spec 真实路径（Select 下拉/相邻月/模式切换） | 缺失 | 已覆盖 | A |
| §6A 100 实例探针 | 缺失 | 已覆盖 | probe |

## API 域

| API | 现状 | 目标 |
|---|---|---|
| Value | 内部状态 | 语义=受控值（默认今天） |
| OnSelect | func(date) | func(date, source string)（date/month/year） |
| OnChange | 缺失 | func(date)（日期变化） |
| OnPanelChange | func(month) | func(date, mode string) |
| Mode | month/year | 保留（点月不自动切） |
| ValidRange | [2]time.Time | 保留 + Select 层钳制 |
| DateCellRender | func(date) ui.Widget | 保留 |
| MonthCellRender | 缺失 | func(date) ui.Widget |
| Width | 固定 640 | >0 固定；<=0 填充父宽 |
| Now | 注入 | 保留 |
| SetView | 设视图月 | 固定 Value 日期（测试/审计注入） |
