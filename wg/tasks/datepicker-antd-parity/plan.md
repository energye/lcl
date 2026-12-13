# DatePicker antd 5.29.3 现有 API 对齐 · 组件开发计划

> 状态：NEW → 实施中
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/datepicker.go`
>
> 关联：`wg/examples/datepicker/{main.go,spec.json}`、`wg/widgets/{basic,display,button}.go`（组合复用）、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/alignment-cards/datepicker.md`
>
> 基准：**antd 5.29.3** `components/date-picker/*`（源码缓存 `.cache/antd-datepicker/src`）+
> `rc-picker@4.11.3`（`.cache/antd-datepicker/rcpicker`）+ 官方 UMD 真值
> （`.cache/antd-datepicker/umd/measure.html`，antd@5.29.3 + React18 + dayjs + reset.css，
> 2026-12-12 实测）。

## 0. 范围（“现有实现对齐”）

对齐现有 DatePicker（Value/OnChange/Range/Value2/OnChangeRange/DateCellRender/
DisabledDate/ShowTime/HourStep/MinuteStep/OnOk/Placeholder/Width/Now）到官方 5.29.3
的视觉与交互结构。官方超出既有语义的能力（键入解析、week/month/quarter/year 选择器、
presets、status、variant、suffix 自定义、multiple、needConfirm=false、extraFooter）
如实进台账缺口，不扩轮。

## 1. 官方实测基线（antd 5.29.3 UMD 真值）

### 1.1 触发框

| 项 | 官方值 |
|---|---|
| 盒子 | 高 32（sm 24 / lg 40）、padding 4px 11px（sm 0 7 / lg 7 11）、border 1 `#D9D9D9`、radius 6、bg `#FFF`、inline-flex 居中、transition .2s |
| 输入 | font 14（lg 16）、line-height 22、色 rgba(0,0,0,.88)；占位 rgba(0,0,0,.25)；input `size` 下限 12（内容更长扩容） |
| 后缀 | 日历图标 14×14、色 rgba(0,0,0,.25)、margin-left 4、右内距 11 |
| 自动宽 | 单框 = 输入宽 + 22 + 2 + 18（空/日期 149；含秒 207；lg 164） |
| 范围框 | 单盒：两段输入 + 箭头分隔 32（icon 16 + padding 0 8）+ 后缀 18 + padding 22 + border 2（空 288；含秒 404）；分隔色 .25，激活 .45 |
| hover | border `#4096FF`（#4096FF = colorPrimaryHover） |
| 开态 | border `#1677FF` + `0 0 0 2px` controlOutline rgba(5,145,255,.1)；范围 active-bar 2px 主色、仅聚焦/开面板时显示、宽=活动段 |
| disabled | bg rgba(0,0,0,.04)、文字 .25、cursor not-allowed、hover 边框不变 |
| 清除 | CloseCircleFilled 14、色 .25；默认 opacity 0，trigger hover 时显示并隐藏后缀（suffix:not(:last-child) opacity 0）；点击清空后关闭面板 |

### 1.2 日历面板（单日期）

| 项 | 官方值 |
|---|---|
| 外壳 | 288 宽、radius 8、boxShadowSecondary（三叠：0 6 16 .08 / 0 3 6 -4 .12 / 0 9 28 8 .05）、padding 0、overflow hidden、下距 4 |
| 头部 | 高 40 + 底边 1px `colorSplit` rgba(5,5,5,.06)、padding 0 8；按钮 min-width 22.4、line-height 40、色 rgba(0,0,0,.45)、hover .88；视图按钮 `font-weight 600`、色 .88、hover 主色；zh 顺序 **年 2026年 → 月 11月**（monthBeforeYear=false，第二项 margin-left 8）；日期头 4 个导航（« ‹ › »）；月面板仅 « » + 年视图；年面板 « » + 10 年区间视图（2020-2029）；年代面板 « » + 世纪区间视图 |
| 导航图标 | 7×7、border top+left 1.5px currentcolor、rotate ±45°；super 为双叠（偏移 4） |
| 主体 | padding 8px 18px；表 252 宽 fixed；星期行 th 高 36、font 14、色 .88；6×7 格：td 36×36、padding 6 0、inner 24×24 line-height 24 radius 4 |
| 邻月 | 固定 6 行全渲染（42 格），邻月文字 .25、可选（点击选择） |
| 选中 | inner bg 主色 #1677FF、白字 radius 4 |
| 今天 | in-view 今天 inner::before 1px 主色边 radius 4（非选中时） |
| 区间 | 格 ::before 高 24 全格宽、bg `#E6F4FF`；start 前半带、end 后半带；start/end inner 主色白字、外侧圆角 4 内侧 0；start=end 时全圆角 |
| 禁用 | 文字 .25、cursor not-allowed；inner 透明、::before bg rgba(0,0,0,.04)（全格宽） |
| hover | inner bg rgba(0,0,0,.04)（选中/起止/禁用格不叠） |
| 页脚 | 日期模式显示「今天」（高 38、居中、主色、行高 38、padding 0 12）；无 needConfirm 无确定 |
| showTime 页脚 | 「此刻」左（主色/38），「确定」右（antd small primary Button 24 高、padding 0 7、radius 4）；ok li padding-block 2 → ul 42 + border 1 = 43；确定在无值/无效时 disabled（bg .04、文字 .25） |
| 月/年/年代面板 | 288 宽、body padding 0 8、内容 272×264（3 列×4 行、行高 66）；inner 60×24 line-height 24 radius 4、居中；选中主色白字；hover .04；年/年代邻域格 .25 |

### 1.3 showTime（日期+时间）

- 日期面板 288 + 时间面板 169 并排（datetime-panel display flex；时间面板 border-left 1px split），总宽 457。
- 时间面板：header 41（文本=当前值 `HH:mm:ss`、600、居中、border-bottom split）；内容 268；3 列各 56 宽（列左分隔 1px）、列 margin 4 0、可滚动区 260；cell inner 宽 48 高 28 line-height 28、padding-left 14、radius 4；选中 bg `#E6F4FF`；hover bg rgba(0,0,0,.04)；列 hover 出滚动条、活动列 bg `#E6F4FF33`。
- 默认格式 `YYYY-MM-DD HH:mm:ss`（秒列存在）；hourStep/minuteStep 过滤列值。
- 选日期不关面板（needConfirm 默认 true）；确定/今天(此刻)提交并关闭；确定无值 disabled。
- RangePicker + showTime：**单**日期+时间面板（活动端），不是双月（multiplePanel=false）。

### 1.4 RangePicker（无 showTime）

- 单触发盒（两段输入 + 箭头分隔 + 单日历后缀）；双月面板并排 576（每面板 288；左面板隐藏后翻按钮、右面板隐藏前翻按钮，占位保留）。
- 选择语义：首击落下起点（active 切到止端，无 onChange）；二击落止（排序后 onChange + 关闭）。值恒升序（orderDates 排序 = 自动交换）。
- 重开已有完整区间后首击 → 起点更新、区间仍完整 → 立即提交并关闭（官方 useRangeValue 行为）。
- 悬停预览：首击后 hover 日期显示 start→hover 的浅主色带（hover 端为预览端，不填充主色）。
- 月/年/年代模式跨双面板同步；共享头部模式。
- 页脚：无 showTime 无页脚；showTime 时单面板 + 此刻/确定。

## 2. 决策（冻结）

- **D1 API（破坏性收敛，仅示例在用）**：保留 `Value/Placeholder/Width/OnChange/Disabled/Range/Value2/Placeholder2/OnChangeRange/DateCellRender/DisabledDate/ShowTime/HourStep/MinuteStep/OnOk/Now/Show/Close/IsOpen/RangeStage`；
  新增 `Size(DatePickerSize：Medium 默认/Small/Large)`、`Format string`（Go 布局；空=默认 `2006-01-02` / ShowTime `2006-01-02 15:04:05`）、`SecondStep int`、`AllowClear *bool`（nil/true=可清除，antd 默认）、`OnClear func()`。
  `Width`：>0 时单选取触发宽、范围取**总宽**（原语义为单段宽，示例未使用，破坏性收敛）。
- **D2 触发框**：单框（Box）+ 文本/占位 + 后缀图标 + 清除图标；范围 = 单盒双段（段=可点输入区，标签 `date-range-start/end`）+ 箭头图标 16 + 双段自动宽。hover/open/disabled 原地 SetBox（paint-only）；开面板时主色边框 + 2px controlOutline 环；范围活动条 2px 主色（开面板时显示，挂在活动段下方）。
- **D3 面板骨架**：浮层宽 288（范围无 showTime 576，showTime 457）；外壳 radius 8 + Elevation[1]；头部 40+1、主体 8/18、页脚 38/42+1。所有面板（日期/月/年/年代）共用 288 宽与头部结构。
- **D4 日期格**：固定 6×7 含邻月；cell 36×36、inner 24×24；区间带用格内 36×24 子节点（start 半带/end 半带/preview 带）；选中主色 inner、今天主色 1px 内描边、禁用 .25 + .04 全格带、hover .04。
- **D5 级联面板**：date → 月（点年视图）→ 年（点十年视图）→ 年代；点月回日期、点年回月、点年代回年；导航：日期 «|<|>|»；月/年/年代 « »（年 ±1、±10、±100）。
- **D6 showTime**：右侧时间面板（169 宽、3 列 56、28 格、224/260 视口），秒常驻；列值步长；选日期/时间只改临时值并原地刷新（触发文本同步、OnChange 不触发）；「此刻」/「确定」提交并关闭；「确定」无值 disabled。范围+showTime 为单活动端面板；点击另一端触发段切换活动端（面板保持/重开均可，行为等价）。
- **D7 Range**：首击起点/二击止点（升序排序提交并关闭）；悬停预览带；双月（无 showTime）；重开完整区间的单击即提交（官方语义）。
- **D8 清除**：`AllowClear` nil/true 且值存在时显示清除钮（hover 触发框时可见、同时隐藏后缀）；点击清空（单/双端）→ `OnClear()`，关闭面板；不触发 `OnChange`（签名无空值）。
- **D9 组合复用**：Icon（calendar/close-circle/arrow-right）、Scroll（时间列 260 视口）、Button（确定 small primary）；导航箭头用本地 1.5px 描边自绘（Icon 2px 线宽在 7px 尺寸下失真）。DateCellRender 保持“数字下方追加”语义（antd cellRender 为覆盖式，差异如实标注）。
- **D10 主题**：`Border/Border 悬停=PrimaryHover/开态=Primary+ControlOutline`、`Split`、`Icon/Text`、`InfoBg`（区间/时间选中）、`SurfaceDisabled`（hover/禁用带 .04 等价）、`TextPlaceholder（.25）`、`Elevation[1]`。
- **D11 已知缺口（台账，不在本轮）**：键入解析/键盘编辑/焦点框；picker=week/month/quarter/year 独立选择器；presets/preset-ranges/extraFooter；status/variant；suffix 自定义；multiple；needConfirm=false；受控 open/placement/箭头；范围分端 disabled；showTime.format 定制列（固定三列）；disabledTime；RTL。

## 3. 差异 → 任务映射（实施项）

| # | 差异（官方 → 现状） | 任务 |
|---|---|---|
| 1 | 触发 32 盒/边 11/后缀 14 + hover/open/disabled/清除 → 200 宽假输入、无状态 | T1 |
| 2 | 范围双独立框（各自边框）→ 单盒双段 + 箭头 + active bar | T1 |
| 3 | 面板 280/内距 8、头 28 标题+2 图标、无页脚 → 288/9? 8+18、头 40+1 四导航、今天页脚 | T2 |
| 4 | 日期仅本月、格高 28、无邻月/无区间半带/无今天描边 | T2/T3 |
| 5 | 自创“返回”年面板 → 官方月/年/年代级联 + 视图按钮 | T2 |
| 6 | showTime 底部队列 26 高两列 → 右侧 56 三列、秒、此刻/确定 | T4 |
| 7 | Range 单面板两击 → 双月/单活动端、悬停预览、排序提交语义 | T3/T4 |
| 8 | 无清除/尺寸/格式/秒步长 → AllowClear/Size/Format/SecondStep | T1/T4 |
| 9 | 示例无禁用/尺寸/格式卡 → 官方 demo 映射 9 卡 | T5 |
| 10 | spec 锚与结构旧 → 全量重写并 `--audit failed=0` | T5 |
| 11 | 无 100 实例探针 → §6A datepicker-perf-100 | T6 |
| 12 | 台账/对齐卡旧 → antd-parity/coverage-audit/alignment-cards + showtime/datecellrender 卡更新 | T7 |

## 4. 任务拆分

- **T1 触发框**：单/范围结构、尺寸、颜色、hover/open/disabled、清除、自动宽、显示格式（Format/秒）。
- **T2 日期面板**：288 骨架、头部导航、6×7 邻月、格视觉/ue、页脚今天、月/年/年代级联。
- **T3 范围**：双月面板、首/二击语义、半带圆角、悬停预览、重开即提交。
- **T4 showTime**：右置时间面板、秒列/步长、此刻/确定、范围活动端。
- **T5 示例与审计**：官方 demo 映射 9 卡、spec 重写、真窗 `--audit failed=0`。
- **T6 单测/探针**：格几何/格式/步长/级联/清除/范围语义；§6A 100 实例。
- **T7 文档台账**：alignment-cards/datepicker.md（新）、showtime/datecellrender 卡更新、antd-parity、coverage-audit。
- **T8 全量门禁**：build/vet/checkdeps/单测、diag 矩阵、全窗 audit、四目标编译、探针；PASS 后停（提交需授权）。

## 5. 真窗复验整改（2026-12-12 第二轮，冻结）

用户真窗复验指出“很多渲染/功能问题”，按 1:1 逐点复查后追加：

- **R1 浮层**：范围面板补 16×8 圆丘箭头（x=面板左+28.5、y=-8）与间距
  15（单值仍 4）；阴影按 antd boxShadowSecondary 包络近似单层
  0 6 16/.10（三层 28px 模糊使 ShowTime 冷开 53ms，超 §6A 30ms）。
- **R2 图标**：CalendarOutlined 官方 1024 填充路径（NonZero 镂空）、
  CloseCircleFilled 实心圆+Surface 色 X 洞、SwapRight 16 单位填充箭头、
  头部 chevron 按 antd 7×7 border-top/left 1.5px 旋转 ±45°（super 5.66）。
- **R3 CellRender 语义改 antd 覆盖式**（返回内容替换 24×24 内格，nil=默认
  数字；官方 Customized Cell Rendering 的 1 日圆圈 demo）；废除「数字
  下方追加」。
- **R4 交互**：点击触发框只保证展开（antd onSelectorClick，不 toggle
  关闭）；showTime 无值默认时分秒=Now（defaultOpenValue=dayjs()）；
  范围活动端切换时面板视图/时间头/选中列跟随该端；右栏月面板点月以
  m-1 为基准月；今天被 DisabledDate 禁用时页脚链接灰置；时间列静态
  隐藏滚动条；月/年/年代补范围区间带/起止半带。
- **R5 验收**：spec 30 用例、4 条像素回归（icon/环/线/阴影/箭头/无
  滚动条）；§6A 数值 mount 2.6 / 首帧 11.6 / ShowTime 6.5 / 双月 7.0 /
  时间选择 10.0 / 月面板 13.0ms。

### 5.1 人工测试反馈冻结（同日第三轮，7 项）

- **F1 范围预览**：任意有另一端值的悬停都预览（锚=另一端，替换活动端），
  修复完整区间重选时高亮不跟随。
- **F2 时间滚动条**：列 hover 显示自绘 8px 滚动条，随滚轮更新、可拖拽。
- **F3 确定按钮**：Flex 包裹自然布局（禁 Build 期 Size()），确保在面板内。
- **F4 触发框宽度**：按**格式掩码长度**（widthSampleText），空 showTime
  即 207、含秒区间 404，不随选择变化。
- **F5 悬停输入灰字**：日期/时间/月/年/年代格 Enter 时触发框（单值/活动
  端）显示悬停值、占位灰；Leave 还原（SetTextPaint）。
- **F6 自定义单元格**：Flex 包裹自然居中（禁布局前 Size 计算）。
- **F7 导航箭头**：antd 7×7 旋转边框精确中心线几何；每图标独立 hover
  颜色（.45→.88）。

### 5.2 性能/收敛优化（同日第四轮，真窗验收通过后）

- **P1 去根重建**：内部值变化不走 MarkDirty；触发框文本/清除可见性原地
  同步（宽度按格式掩码固定，无布局依赖）。
- **P2 刷新合并**：requestRefresh 帧内去重。
- **P3 预览增量**：悬停只重画进出区间/端点/hover/锚点格。
- **P4 收敛**：hover 文本单源；探针 covers 补 datepicker_icons.go；
  月面板切换 best-of-5。
- **P5 数字**：mount 1.6 / 首帧 12.2 / ShowTime 8.0 / 时间选择 6.2 /
  双月 8.0 / 悬停预览 5.0 / 月面板 15.0 ms（全部阈值内）。
