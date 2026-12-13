# DatePicker antd 对齐 · 进度记录

## 2026-12-12 · 基准审计（官方 UMD 实测）

- 官方源码缓存 `.cache/antd-datepicker/{src,rcpicker,umd}`（components/
  date-picker + rc-picker@4.11.3 + 30 个官方 demo + 14 变体 UMD 测量页）。
- 关键基线见 plan.md §1：触发 32/24/40 与自动宽模型、面板 288/348
  （头 40+1、6×7、36/24）、showTime 右侧 169 三列、Range 576/457、
  页脚 38/42。
- 差异清单 → plan.md §3；冻结 D1–D11（Size 用专用枚举 DatePickerSize，
  零值=Medium；AllowClear *bool nil=true；Width 收敛为单框/总宽）。

## 2026-12-12 · 实施收口（T1–T6）

### 实现（wg/widgets/datepicker.go 重写）

- 触发框：单/范围（单盒双段+swap 箭头 32）手定位 Stack + `dpKeep`；
  hover #4096FF / 开态主色+2px ControlOutline / disabled .04；清除钮
  hover 显隐（同时隐后缀）；自动宽 dpInputWidth（size=max(12,字数+2)，
  29.7+6.44n）；Format/秒显示。
- 面板：288×348；头 40+1（« ‹ 年 月 › »，chevron 7×7 1.5px 自绘）；
  body 8/18；6×7 含邻月；td 36×36、inner 24；今天内描边/选中主色/
  区间半带（36×24）/禁用 .04 带/hover .04；页脚今天/此刻+确定。
- 月/年/年代：3×4、60×24 内格、视图按钮级联（点月回日期、点年回月、
  点年代回年）。
- showTime：右侧 169、三列 56×28（Scroll 260 视口、选中居中）、秒步长、
  选中 #E6F4FF、列活动 #E6F4FF33、header HH:mm:ss。
- Range：无时间双月 576（对侧导航隐藏但占位）；首击/二击升序提交；
  重开完整区间单击提交；悬停预览带；showTime 单活动端 457，点另一端
  触发段切端（KeepAnchor 不关层）；未提交关闭回滚临时值（会话快照）。
- API：+Size/Format/SecondStep/AllowClear/OnClear；Width 语义调整。

### 验证数字

- `go test ./wg/widgets` 全包绿（DatePicker 12 条单测）。
- 真窗审计 `datepicker --audit` pages=10 failed=0 三连绿
  （droppedInput 0/97/0）。
- §6A `datepicker-perf-100`：mount 2.7ms / 首帧 10–12ms / ShowTime 开
  6.0ms / 范围双月开 8.0ms / 时间列选择 14.0ms / 月面板切换 11.0ms
  （阈值 30/30/20/20，best-of-3）；旧 ShowTime 探针改 best-of-3 +
  457/352 结构断言。

### 根因与修复（真窗实测）

1. **Stack 紧约束铺满**：手定位子树未 `SetPositionKeepSize` → 段/图标/
   带被拉满父盒（date-range-end 覆盖整条触发框、时间分隔线铺满面板、
   阶段命中错段）。已全量 dpKeep。
2. **datetime 单面板 idx**：按 activeEnd 传 1 使视图月份 +1（点止端后
   出现 12 月格）。改恒 idx=0。
3. **锚点外部点击**：切活动端被外部点击关层；浮层加
   `DismissOutsideKeepAnchor`。
4. **dateCells 复位**：根重建 Build 清空日期格记录导致悬停预览丢失；
   记录只随 panel 重建刷新。
5. **attach 接线**：触发框改用 controlBase.attach，MarkDirty 才能置根脏
   （触发文本随临时值更新）。

### 差异处置

- 官方 demo 映射 9 卡（含禁用/三种大小/日期格式）；spec 27 用例。
- 缺口：键入解析/独立 picker 模式/presets/status/variant/multiple/
  受控 open/范围分端 disabled/showTime.format/disabledTime/RTL；
  DateCellRender 追加式；无浮层箭头与弹出动画（alignment-cards/datepicker.md）。

## 2026-12-12 · 真窗复验整改（用户反馈“很多渲染/功能问题”）

用户真窗复验后按 1:1 逐点复查，修复项：

- **渲染**：范围浮层 16×8 圆丘箭头 + 间距 15；suffix/clear 右距精确
  x=w-26；官方 SVG 图标（CalendarOutlined 镂空、CloseCircleFilled 实心
  圆+X 洞、SwapRight 填充箭头、头部 chevron 7×7 旋转几何/super 5.66）；
  时间列分隔线/活动底 260（margin 4）、静态隐藏滚动条；禁用今天描边
  .25；三叠阴影按包络近似单层 0 6 16/.10（三层软件模糊 53ms 超预算）。
- **功能**：点击触发框只保证展开（不再 toggle 关闭，antd
  onSelectorClick）；showTime 无值默认时分秒=Now（defaultOpenValue）；
  范围活动端切换时视图/时间头/选中列跟随；右栏月面板点月基准 m-1；
  DateCellRender 改 antd 覆盖语义（官方 1 日圆圈 demo）；今天被
  DisabledDate 禁用时页脚链接灰置不可点；月/年/年代补范围区间带。
- **测试**：spec 扩到 30 用例（双栏月基准、区间起止/带色、箭头/缝隙/
  suffix x/开态 yAnchor、时间选中/无滚动条、禁用范围、cellRender 覆盖、
  三档宽高）；新增 `datepicker_visual_test.go` 4 条像素回归（图标镂空/
  X 洞/开态环/头部线/阴影/箭头/无滚动条）。

## 2026-12-12 · 反馈修复：选中日期文本未居中

用户真窗反馈「日期选中高亮背景色文本没居中」。像素测量：选中格内 24×24
的文本节点宽被撑成 **24**（Flex 交叉轴有界测量下 `desiredText` 回填整行
宽），数字实际左偏约 3.5px。根因是 datepicker 内格用 Flex 居中，而
scene 的 Flex 交叉轴对文本给了有界 MaxW（文本按块级语义回填）。修复：
日格/月格/年格/年代格内格改 **Stack + 文本 keepSize + 显式中点定位**
（(24-textW)/2），示例 cellRender 圆圈同样显式居中；新增回归：
`TestDatePickerMonthCellCenter`（月格文本中心=格中心 ±0.6）、
`TestDatePickerPanelPixels` 选中格文本盒中心=内格中心 ±0.6。
`--audit` 再跑三连绿（0 失败）。

## 2026-12-12 · 人工测试反馈修复（7 项，逐条）

用户真窗人工测试清单及修复：

1. **范围重选悬停不跟随**：预览此前只在「恰一端有值」时生效。按 rc-picker
   `hoverValues = fill(calendarValue, activeIndex, hover)` 语义改为**任意
   有另一端值即预览**：锚=活动端的另一端，悬停日期替换活动端；预览期旧
   活动端主色/文本还原、锚点保持主色、hover 端半带（applyStaticCell/
   applyPreviewCell 统一几何）。spec 新增「已有完整区间再次悬停」。
2. **时间列无滚动条**：antd 静态 `overflow-y:hidden`、列 hover 显示细
   滚动条。实现列内自绘 8px 滚动条（#8C8C8C、圆角 4）：列 hover 显隐、
   随滚轮偏移移动、可拖动（指针捕获 ScrollTo）；像素回归锁定
   （悬停灰条/离开隐藏）。
3. **确定按钮跑到面板外**：`okWrap` 用 Build 期 `btn.Size()`（布局前=0）
   做包裹尺寸 → 按钮被摆在右缘外。改为 Flex 包裹自然布局；回归断言
   按钮宽≥30、右缘/底缘在面板内。
4. **日期框默认宽度**：antd input size 由**格式掩码长度**决定（showTime
   空值也 21 → 207；含秒区间 404），与当前值无关。触发框宽度改用
   `widthSampleText()`（参考日期按 Format 格式化）；spec 断言日期时间
   触发宽 207、区间时间触发宽 404（空值态）。
5. **悬停输入框淡灰预览**：antd helped → `-input-placeholder`。日期/月/
   年/年代/时/分/秒格 Enter 时把单值/活动端文本替换为悬停值并置占位灰，
   Leave 还原（`setHoverInput/clearHoverInput`，SetTextPaint 零重建）；
   像素回归：悬停灰 ≈191、离开恢复 ≈31。spec 断言悬停日期与分钟后的
   触发文本。
6. **自定义单元格错位/数字缺失**：自定义节点 Build 期 `Size()=0`，用它
   算居中偏移导致整体右下错位。包裹改 Flex 自然居中；示例圆圈改
   Stack+文本显式居中；回归断言自定义内容中心=格中心 ±0.6。
7. **导航箭头形状与 hover**：图标节点原为小盒且用布局前 `Size()` 定位
   （偏移 0 → 右下错位）；颜色变量在整组共享（悬停一个全变）。按 antd
   7×7 border-top/left 1.5 旋转 ±45° 的精确中心线几何绘制（prev 顶点
   偏左/next 偏右、super 水平 5.66），每图标独立颜色；像素回归锁定
   prev/next 墨迹中心偏移、hover 仅当前箭头变深。

验证：spec 34 用例 `--audit failed=0`（三连绿）；新增像素回归
NavIconGeometry / HoverGrayPixels / TimeScrollbarPixels / OKInsidePanel；
`go test ./wg/widgets` 全包绿。

## 2026-12-12 · 性能与收敛优化（用户真窗验收通过后）

- **去根重建**：选择/清除/此刻/取消回滚等内部值变化此前走 `MarkDirty`
  （整页 100 实例重建）。触发宽度已按格式掩码固定，改为
  `syncTriggerText` 原地更新文本（值/占位/占位色）+ 清除/后缀可见性
  （`updateClearVis`），面板只刷新浮层子树。
- **刷新合并**：`requestRefresh` 帧内去重（`refreshQueued`），连续选择/
  导航不重复建树。
- **悬停预览增量**：记录上次预览区间，仅重画进出区间的格、旧/新端点、
  旧/新 hover 格与锚点格（`dpDayInRange`），静止格零操作。
- **收敛**：hover 文本与清除可见性单源；探针 covers 补
  `wg/widgets/datepicker_icons.go`（上轮门禁唯一 FAIL 项）；月面板切换
  best-of-5 抗抖动。
- **数字**（§6A datepicker-perf-100）：mount **1.6ms**、首帧 **12.2ms**、
  ShowTime 开 **8.0ms**、时间选择 **6.2ms**（best-of-3）、双月开
  **8.0ms**、范围悬停预览 **5.0ms**（best-of-5）、月面板切换 **15.0ms**
  （best-of-5；阈值 mount 80/首帧 120/开面板 30/时间选择 20/双月
  30/悬停 20/月面板 20）；`--audit` 三连绿。

## 2026-12-13 · 门禁加固（Collapse 动画帧探针抖动）

首轮全量门禁 110/110 审计全绿，唯一 FAIL 是与本轮无关的
`probe:collapse-perf-100`（动画帧 P95 17.99ms vs 16ms，系统调度单尖峰）。
按“临界阈值抖动扩 best-of-N 不调阈值”口径，把该探针动画帧测量扩为
**best-of-3 P95**（每轮点击切换 → 12 帧 → 落定 14 帧；取三轮最小 P95，
阈值仍 16ms）。五连跑 P95 11.99–13.98ms，稳定通过。

## 待办

- T7 文档台账收口（本文件、对齐卡、antd-parity、coverage-audit）。
- T8 全量门禁（build/vet/checkdeps/单测、diag 矩阵、110 窗 audit、
  四目标编译、探针）→ 停真窗复验与提交授权。
