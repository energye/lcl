# Calendar antd 对齐（现有实现收口）· 组件开发计划

> 状态：NEW（审计完成：官方 5.29.3 源码 + 官方 UMD 真实 DOM/交互实测；未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/calendar.go`（关联 `wg/widgets/select.go` 触发行/浮层基座、
> `wg/widgets/control.go` Radio.Button）
>
> 关联：`wg/examples/calendar/{main.go,spec.json}`、
> `docs/wg-engine/antd-parity.md`（Calendar 行）、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/calendar.md`（新）、`datecellrender.md`
>
> 基准：**antd 5.29.3** `components/calendar/{index.tsx,Header.tsx,generateCalendar.tsx,style/index.ts}`、
> `components/date-picker/style/panel.ts`、`components/radio/{radio.tsx,style/index.ts}` 与
> 官方 demo；关键数值用官方 UMD（antd@5.29.3 + React18 + dayjs zh-cn）真实
> DOM 计算样式与交互实测复证（2026-12-08，Windows Chromium headless）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/calendar.go`（现状：自创页头三按钮 + 6×7 当月格子 + 独立视图状态）；
3. `wg/widgets/select.go`（触发行/浮层壳；本轮回填触发行几何与浮层圆角/内距）；
4. `wg/examples/calendar/{main.go,spec.json}`（3 自创卡，10+2+1 用例）；
5. `docs/wg-engine/antd-parity.md` Calendar 行、`coverage-audit.md` Calendar 行、
   `alignment-cards/datecellrender.md`。

### 官方实测基线（2026-12-08，antd@5.29.3 UMD，760px 宽全屏日历）

真实 DOM 计算样式：

| 项 | 实测值 |
|---|---|
| 页头 | `display:flex; justify-content:flex-end; padding:12px 0`（高 56） |
| 年 Select | 宽 86.2（min 80，= 文本宽 + 42）、高 32、圆角 6、边框 1 `#D9D9D9`、内距 `0 11`、文字 14/22 左对齐、箭头 12×12 `rgba(0,0,0,.25)` 右 11 垂直居中 |
| 月 Select | 宽 71.1（min 70）、左边距 8、其余同年 Select |
| 模式组 | Radio.Button ×2（月/年）：46×32、padding `0 15`、行高 30、字号 14；首钮圆角 `6 0 0 6` + `margin-right:-1`，末钮 `0 6 6 0`；未选边框 `#D9D9D9` 文字 `rgba(0,0,0,.88)`；选中 `z-index:1`、边框/文字 `#1677FF`、底 `#FFF`；hover 未选文字 `#1677FF`；选中 hover 文字/边框 `#4096FF`、active `#0958D9`；组左边距 8 |
| 面板 | 顶部 `border-top:1px colorSplit rgba(5,5,5,.06)`、背景 `#FFF`、无外框/圆角（非 mini） |
| body | padding `8px 0` |
| 表格 | 100% 宽、定宽等分 7 列；`th` 行高 18、padding `0 12px 4px 0`、14px、**右对齐**、`colorText` |
| 日期 td | 高 116、padding 0；`-date` 盒 `margin:0 4px`、`padding:4px 8px 0`、`border-top:2px solid rgba(5,5,5,.06)`、无圆角、文字基线行高 24 |
| 日期数字 | 行高 24、14px、**右对齐**（面板 textAlign:end）、`colorText` |
| 内容区 | 高 86（= (20+8)*3+2）、14/22、**左对齐**、`colorText`、`overflow-y:auto` |
| 选中 | `-date` 底 `#E6F4FF`（controlItemBgActive）、数字 `#1677FF`；单元格悬停不改选中底 |
| 今天 | `-date` 顶边 `#1677FF`、数字 `colorText`（非主色）；今天+选中=浅蓝底+主色顶边+主色数字 |
| 悬停 | `-date` 底 `rgba(0,0,0,.04)`（controlItemBgHover） |
| 非本月/禁用 | 数字 `rgba(0,0,0,.25)`（colorTextDisabled）、`cursor:not-allowed`（仅 validRange 禁用）；非本月可点 |
| 年面板 | 3 列 × 4 行、无表头、行高 116、date 盒同款；月值 = `1月…12月`（locale shortMonths）右对齐；选中月底 `#E6F4FF`+主色字；今天月顶边主色+数字 colorText；点月**保持年面板** |
| 默认值 | 未传 value 时 = 今天（今天为选中态） |
| 交互语义 | 视图 = value 所在月/年；点相邻月日期 → 选中并切换视图；年/月 Select 改动 → onSelect(source year/month)+onChange（+onPanelChange 当面板月/年变化）；模式切换 → 仅 onPanelChange(value, mode)；重复点选中日 → 仅 onSelect |
| dayjs clamp | `2026-01-31` 设 2 月 → `2026-02-28`；闰日设非闰年 → `02-28`（月选择/年选择/validRange 钳制同语义） |
| Select 下拉 | 浮层内距 4、圆角 8；选项行 32、padding `5px 12px`、14/22；选中项底 `#E6F4FF`、加粗 600、字色 colorText；悬停底 `rgba(0,0,0,.04)`；年选项 20 个（value±10）、月选项 1..12（validRange 边界年钳制） |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 单状态**：采用官方「value 即视图」；删除 viewMonth/viewYear 独立状态与
  上/下月/今天导航；`SetView(y,m)` 改为测试/审计注入口（把 Value 固定到该月 1 日）。
- **D2 页头**：年/月用 `widgets.Select`（基座补齐 antd 触发行：高 32、内距 11、
  chevron 12、hover 边框 `colorPrimaryHover`、展开边框 `colorPrimary`；浮层圆角 8/
  内距 4/选中项 `#E6F4FF`+600）；月 Select 仅月模式渲染；模式组新增
  `widgets.RadioButton`（antd Radio.Button outline 语义 + wave-quick，Radio 基座
  同一波源），组由 Calendar 组合持有。
- **D3 网格**：日期面板恒 6 行 × 7 列 = 42 格（含上/下月日期，灰置 `colorTextDisabled`、
  可点）；周一首（zh）。点击相邻月日期 → source=date，Value 更新 → 视图跟随。
- **D4 年面板**：3 列 × 4 行、月值 `1月…12月`、单元格几何同日期格（116 高）；
  点月 = 选中该月日期（day 按 dayjs clamp），**保持年模式**，不自动回月面板。
- **D5 回调分流**（照 `generateCalendar.tsx`）：
  - `OnSelect(date, source)`：每次点选都发；source ∈ `date` / `month` / `year`；
  - `OnChange(date)`：仅当日期（年月日）变化；
  - `OnPanelChange(date, mode)`：面板月/年变化（date 面板月份变 / 年面板年份变）与
    模式切换（`onPanelChange(Value, newMode)`）；模式切换不发 OnChange/OnSelect。
- **D6 默认值**：Value 零值 → 初始化今天（`Now` 注入点保留）。
- **D7 validRange**：范围外灰置禁用（not-allowed、点击无效果）；年 Select 选项 =
  范围年（无范围 = value±10 共 20 项）；月 Select 在边界年钳制选项；年选择结果
  在边界年钳月份（dayjs clamp）。
- **D8 宽度**：`Width>0` 固定宽；`Width<=0` 填充父宽（官方 100%）；行/格用 flex
  等分（`SetFillWidth`/`SetFlex(1)`），date 数字右对齐用 `MainEnd`，不依赖 Build
  期总宽。
- **D9 悬停**：非选中格 date 盒底 `FillHover`（rgba(0,0,0,.04)）；选中格保持
  `#E6F4FF`（antd 同等特异性后者胜）；禁用格官方源码未排除 hover（选择器特异性
  4>2 生效）——如实照抄（hover 有灰底、点击无效果、not-allowed 光标）。
- **D10 内容区溢出**：固定 86 高裁剪；antd 为 overflow-y:auto（逐格滚动杆）——
  不做，台账标注（示例内容量控制）。
- **D11 不支持清单（台账如实标注）**：`fullscreen=false` 迷你卡片、`showWeek`
  周数列、`headerRender` 自定义页头、`locale`（固定 zh 周首）、农历/节假日、
  键盘方向键面板导航、ReactNode 富内容（wg 以 ui.Widget 等价）。
- **D12 性能**：100 实例 mount/首帧/稳态 P95 按 §6A 把关；单实例节点量级
  ~42 格 × 3 节点 + 页头，避免每格定时器。

### 差异 → 任务映射

| # | 差异 | 任务 |
|---|---|---|
| 1 | 页头三按钮 vs 官方年/月 Select + 模式组 | T1/T3 |
| 2 | 独立视图状态 vs value 即视图 | T1/T2 |
| 3 | 默认未选 vs 默认今天 | T2 |
| 4 | 当月空格 vs 42 格含相邻月 | T1/T2 |
| 5 | 回调不分流、无 source、模式切换发错回调 | T2 |
| 6 | 年面板点月切面板 vs 保持年面板 | T2 |
| 7 | 选中实底白字 vs 浅蓝底主色字 | T3 |
| 8 | 格子 52 高一字居中 vs 116 高（数字右对齐+内容区 86） | T3 |
| 9 | 周表头样式 | T3 |
| 10 | validRange Select 层钳制缺失 | T2 |
| 11 | 无 MonthCellRender | T1/T4 |
| 12 | 示例自创语义、spec 固化错误视觉 | T4 |
| 13 | 台账「对齐」与事实不符 | T0/T5 |
| 14 | §6A 无 Calendar 探针 | T7 |

### 工程约束

- 先 RED 后实现；每轮跑聚焦回归，T8 全量门禁。
- 不引入第三方依赖；不改无关组件；Select 基座只动触发行/浮层几何/选中项样式。
- 审计必须真实路径：真 Select 下拉点击、真日期格点击、真模式切换。
- 验收优先数值/几何证据（官方 UMD 对照），不以截图作判定。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | 本文件、matrix、progress；parity 改「部分」 |
| T1 | P0 | 结构重写：页头 Select/Radio 组 + 42 格网格 + 填充宽 | T0 | calendar.go、select.go（触发行）、control.go（RadioButton） |
| T2 | P0 | 交互语义：value 即视图/三回调/source/相邻月/年面板 | T1 | calendar.go、calendar_test.go |
| T3 | P1 | 视觉像素：选中/hover/今天/禁用/年面板/下拉浮层 | T2 | calendar_visual_test.go |
| T4 | P0 | 示例与 spec 重写（官方 demo 映射） | T2/T3 | examples/calendar/ |
| T5 | P1 | 文档与台账同步 | T4 | parity、coverage、对齐卡、datecellrender、README |
| T6 | P0 | 单测矩阵补齐（含 Select 基座回归） | T3 | calendar_test.go、select_test.go |
| T7 | P1 | §6A 性能与压力 | T4 | 探针 calendar-perf-100 |
| T8 | P0 | 全量门禁（build/vet/deps/test、diag、110 audit、四目标） | 全部 | gate 报告 |
| T9 | P0 | 任务收口（verify→run→close）+ 真窗复验 + 提交停点 | T8 | task.json CLOSED / 提交 |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线
- 基线：`go test ./wg/widgets -run TestCalendar` 全绿；
  `go run ./wg/examples/calendar --audit` → pages=18 elements=16 failed=0。
- 矩阵四域（功能/外观/示例验收/API）逐项 `已覆盖/部分/缺失/N/A`。
- parity Calendar 行改「部分」。

### T1 · 结构重写
1. `calendar.go` 重写 Build：
   - 根列：`FillWidth`（Width>0 时固定）、底 Surface、Hit `calendar`；
   - 页头：Flex 高 32、`MainEnd`、padding 12 0；年 Select +（月模式）月 Select
     （左边距 8）+ 模式 Radio.Button 组（左边距 8）；
   - 面板：顶部 1px Split 边；body padding 8 0；
   - 星期行：7 列 flex 等分、th 高 22（行高 18 + padding-bottom 4）、padding-right
     12、右对齐、Text；
   - 日期行 ×6：42 格，每格 flex 1、高 116；date 盒 FillWidth + 水平内距 8、
     顶内距 4、顶边 2（今天 Primary / 默认 Split）、数字行（MainEnd、行高 24）+
     内容区（高 86、左对齐）。
2. `select.go`：单行触发高 32、内距 11、文字 12px 左距、chevron-down 图标 12
   TextPlaceholder 右 11、hover 边框 PrimaryHover、展开边框 Primary；浮层圆角 8、
   内距 4、选项行 32/padding 5 12、选中底 InfoBg+字 Text+600、悬停 FillHover；
   `MaxHeight` 语义 = 列表视口高（antd listHeight 256）。
3. `control.go`：新增 `RadioButton`（antd Radio.Button：46×32 由文本定宽、
   padding 0 15、行高 30、组圆角/边框重叠由使用方指定 First/Last、选中白底主色边
   与字、hover 主色字、checked hover PrimaryHover、active PrimaryActive、disabled
   #F5F5F5/#BFBFBF、wave-quick）。
- RED：结构断言（42 格/页头控件/默认今天）先红。

### T2 · 交互语义
- Value 即视图；默认今天；年/月 Select 变更 → triggerChange（source year/month）；
  日期格 → source date；年面板月格 → source month（保持年模式）。
- 三回调分流；validRange 钳制（年选项范围、边界年月选项、年选择钳月）；
  dayjs clamp（月长度钳日）。
- RED：重复选同日只 OnSelect、模式切换只 OnPanelChange、年面板点月保持年模式、
  相邻月点击视图跟随、validRange 点击无效——逐条先红。

### T3 · 视觉像素
- 像素断言：选中底 `#E6F4FF`、选中数字 `#1677FF`、今天顶边 `#1677FF`、hover 底
  `rgba(0,0,0,.04)`、非本月数字 `rgba(0,0,0,.25)`、日期格高 116/内容区 86、
  页头按钮/Select 触发行高 32。
- 年面板：3×4、月值文本、选中月底。

### T4 · 示例与 spec 重写
- 官方 demo 映射：basic（默认月历+onPanelChange 记录）、notice-calendar
  （DateCellRender + MonthCellRender 双域）、select（受控值 + Alert 展示 +
  onSelect/onPanelChange 同步）、validRange（能力演示，非官方 demo）。
- week/customize-header/card/component-token/lunar → 台账标注不支持。
- spec 用例（真实链路）：页头年/月 Select 文案；42 格/30 个当月；选 15 日底色
  InfoBg；月 Select → 12月 + 31 个当月格；年 Select → 2027年；模式切换 → 12 月格
  + 点 11月 保持年模式 + 选中月底；今天态；validRange 禁用；Badge/MonthCellRender。
- `--audit` 全绿；真窗手测由用户按官方 demo 复验。

### T5 · 文档与台账
- parity Calendar 行改「对齐」并重写；coverage-audit Calendar 行；
  `alignment-cards/calendar.md` 新增（结构/度量/回调/不支持清单）；
  `datecellrender.md` 同步 MonthCellRender；README 示例表描述。
- demo What/API 行与 spec 段名/用例数一致。

### T6 · 单测矩阵
- 见 T2 RED + Select 基座（高 32/浮层几何/选中项样式不回归）。
- 像素用例 3–5 条（BGRA32 采样）。

### T7 · §6A
- `calendar-perf-100`：100 实例（每实例当月 42 格）mount、首帧、稳态帧 P95；
  注册 `wg-gate probe`（gateprobe 标签），临时探针验证后清理。

### T8 · 全量门禁
- `go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps`
- `go test -count=1 ./wg/...`
- `wg-diag` 全矩阵；全功能窗 `--audit`（=110/110，含 calendar）；四目标交叉编译；
  `git diff --check`。

### T9 · 收口
- verify → `wg-gate run` → close → 重暂存 wg/tasks → 等真窗复验与提交授权
  （双仓提交：lcl + 根仓库 docs）。

---

## 3. 实现契约（要点）

```
Build:
  if Value zero { Value = Now 日 }
  root = Flex(Vertical,0).FillWidth(Width<=0) | Width(Width>0)
  head: Flex(H,0).MainEnd.padding(12 0)
    yearSel: Select{Options: 2016年..2035年 | validRange 年, Selected: 当前年}
    if Mode=="month": monthSel: Select{Options: 1月..12月(边界年钳制), Selected: 月-1}
    modeBtn ×2: RadioButton{月, 年}.Checked = Mode
  panel: border-top 1 Split; body padding 8 0
    weekday row: 7 × Flex(1) { th: MainEnd, pad-right 12, pad-bottom 4, 14 Text }
    if Mode=="month": 6 行 × 7 格（起始 = 月首 - offset，42 天）
      cell(date): dateBox = 2border + 4pad-top + 8pad-x + value(24, MainEnd) + content(86)
        选中→底 InfoBg / 数字 Primary
        今天→顶边 Primary / 数字 Text
        非本月→数字 TextPlaceholder
        范围外→数字 TextPlaceholder + Hit.Disabled(not-allowed)
        hover（非选中）→ 底 FillHover
        down → select(date, "date")
    else: 4 行 × 3 格（12 月）
      monthCell: 值 = shortMonths[m-1]；今天月→顶边 Primary；选中→底 InfoBg+字 Primary
      down → select(clampDay(value.Y, m, value.D), "month")；Mode 不变
select(date, source):
  if !sameDate:
    if (Mode=="month" && !sameMonth) || (Mode=="year" && !sameYear): OnPanelChange(date, Mode)
    Value = date; OnChange(date)
  OnSelect(date, source)
modeSwitch(m): Mode = m; OnPanelChange(Value, m)   // 无 OnChange/OnSelect
```

## 4. 明确不做 / 已知差异（写进文档）

1. fullscreen=false 迷你卡片形态、showWeek、headerRender、locale、农历。
2. 键盘方向键面板导航（rc-picker 键盘）不做。
3. 内容区溢出滚动杆不做（固定 86 高裁剪）。
4. ReactNode 富内容 → ui.Widget；dateFullCellRender/monthFullCellRender 整格替换不做。
5. 官方 yearSelect 的 getPopupContainer 定位差异（wg overlay 统一 root 浮层）。

## 5. 每轮命令

```bash
go test ./wg/widgets -run 'TestCalendar|TestRadio|TestSelect' -count=1
go run ./wg/examples/calendar --audit
```

收口（T8）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 6. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 发现新差异按 `OPEN-*` 记 issues.md，确认后归入任务，不临时扩轮；
- 用户真窗复验在 T4 后，按官方 demo 逐项操作。
