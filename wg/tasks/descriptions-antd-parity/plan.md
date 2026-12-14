# Descriptions antd 对齐（网格重写）· 组件开发计划

> 状态：NEW（审计完成，未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/descriptions.go`
>
> 示例：`wg/examples/descriptions/{main.go,spec.json}`
>
> 台账：`docs/wg-engine/antd-parity.md`、`coverage-audit.md`、
> `alignment-cards/descriptions.md`（新）
>
> 基准：**antd 5.29.3** `components/descriptions/{index.tsx,Row.tsx,
> Cell.tsx,Item.ts,hooks/useRow.ts,hooks/useItems.ts,constant.ts,
> style/index.ts}` + 官方 demo 12 条（basic/border/text/padding/size/
> responsive/vertical/vertical-border/style/jsx/component-token/block）。
> 全部数值以官方 UMD（antd@5.29.3 + React18 + dayjs + reset.css，
> file://）真实计算样式实测复证（2026-12-13）。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/descriptions.go`（现状：逐行 Flex 近似 + 固定行高
   34/30/24 + label 灰字冒号/灰底格）；
3. `wg/examples/descriptions/{main.go,spec.json}`；
4. `wg/theme/theme.go`（ColorTokens；本轮新增 `FillAlter`）；
5. `docs/wg-engine/alignment-cards/card.md`（格式样板）；
6. 官方源码缓存 `E:\app\workspace\.cache\antd-descriptions\`
   （`measure.html` 多形态实测页；`H:\Temp\antd-desc\` 为源码）。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 布局模型 = 表格网格显式求解**（Build 期算列宽/行分组，
  行用 Flex 流式布局、高度随内容）：
  - 行分组照抄官方 `getCalcRows`：span 行尾截断（超出 column 告警并
    截断）、**行尾最后一个 item 拉伸补满整行**、`span='filled'` 提前
    断行；
  - 横向无边框：网格 m=column，每 item 一格（colSpan=span），格内
    label+冒号+content（content flex 填满）；
  - 横向带边框：网格 m=2×column，每 item 两格（label 格 1 列 +
    content 格 2×span−1 列）；
  - 竖排（两种）：m=column，每逻辑行物化为**两行**——label 行 +
    content 行，各自 colSpan=span。
  - 列宽 = CSS 表格 auto 模型近似求解：单元格 min/max 内容宽
    （文字换行 min=最长不可断段、max=单行；Widget 记 0），跨列单元
    按 CSS 2.1 均摊差额，再按 min→max 比例解到目标宽；分隔线 1px
    计入网格（span 格吸收内部线宽）。
- **D2 内距与视觉**（UMD 实测）：
  - bordered 三档：default `16 24`、middle `12 24`、small `8 16`；
    无边框只有行底距变化：`16/12/8`，另有 UA 1px 顶/左内距（照录
    td 默认 padding），行内右距 16（行末格 0），末行底 0；
  - 分割线/外框 = `colorSplit`（wg `Color.Split`），外框径向 8；
  - label 底色 = `colorFillAlter`（实测 rgba(0,0,0,.02)/dark
    rgba(255,255,255,.04)）→ 主题新增 **`Color.FillAlter`**（半透明
    Fill 系列，叠任何底色正确）；左上/左下角格底色取内半径 7 圆角；
  - label 字色：bordered `colorTextSecondary`（wg TextMuted）、
    无边框 `colorTextTertiary`（wg TextDescription）；content `.88`
    （wg Text）；
  - 冒号仅无边框显示：`::after ":"` 左距 2、右距 8（content 前）；
    bordered（含竖排 bordered）`display:none`。竖排无边框**有冒号**。
- **D3 行高内容驱动**：label/content 文字 14px、行盒 22
  （lineHeight 1.5714）；换行/多行 `\n`/Widget 内容自然撑高；同一行
  各格等高（CrossStretch）；**不再有固定 34/30/24 行高**。
- **D4 标题区**：header 高随内容、底距 20（fontSizeSM×lineHeightSM）；
  title 16/24/600（`SemiBold`，雅黑落 700 实档）/`Color.Text`；
  extra 右对齐（flex spacer），14 `.88`。
- **D5 API**：保留现有字段；新增 `Filled bool`（antd `span='filled'`）
  与 `Colon *bool`（antd colon 默认 true）。`Item.Extra` 保留为
  **wg 扩展**（官方无 item 级 extra，对齐卡如实标注）。删除无。
- **D6 默认列数 = 响应式**（antd DEFAULT_COLUMN_MAP，按视口宽）：
  ≥768 → 3、≥576 → 2、其余 1；`Columns<=0` 时生效（官方默认）。
  示例仍显式给 Column 保证审计确定性。
- **D7 Widget 内容**：content 格内自然排版（宽度=格内容宽），行高由
  Widget 自然高参与；Widget 不参与列宽 auto 求解（记 0，文档标注）。
- **D8 命中锚**：`descriptions` / `descriptions-title` / `desc-label`
  （label 格）/ `desc-value`（content 格）/ `desc-extra`（扩展格）。
  格子树含文本，审计定位不变。
- **D9 已知近似/不支持**（写进对齐卡）：bordered auto 列宽在极端内容
  区间（总 max 宽 > 容器、需要 Chrome 特定比例收缩）与浏览器非逐
  像素一致；响应式 span 对象（`span={{xs:..}}`）不支持；styles/
  classNames/labelStyle/contentStyle 不支持（无 CSS 体系）；
  `span='filled'` 的浏览器告警（span 不齐列）无对应告警。
- **D10 无动效**：官方无动画；不引入定时器。

### 差异 → 任务映射（审计结论）

| # | 差异（官方 → 现状） | 任务 |
|---|---|---|
| 1 | 行分组：行尾拉伸/filled/列宽 auto → 缺失（仅截断） | T1/T2 |
| 2 | bordered 内距 16/24 三档 + labelBg .02 + Split 线 + 外框圆角 → 灰底 FillHover/19 内距/无外框 | T2 |
| 3 | 无边框 1px UA 顶左距 + 底 16/12/8 + 右 16 → 无、固定行高 | T2 |
| 4 | 行高内容驱动（换行/多行/Widget） → 固定 34/30/24 截断 | T2 |
| 5 | vertical 列网格（label/content 双行、随 column 分列） → 全宽纵排 | T3 |
| 6 | 冒号 2/8 间距、bordered 隐藏、竖排可见 → 字符串拼接无间距、竖排显隐错 | T2/T3 |
| 7 | title 16/600 + header 底距 20 → 16/400 无底距语义 | T4 |
| 8 | 默认 column 响应式（3/2/1） → 固定 2 | T4 |
| 9 | filled/Colon 缺失；API 台账称 item extra=antd → T4/T7 | T4 |
| 10 | 示例/spec 固化旧视觉（固定行高、灰底 #F5F5F5） | T5 |

### 工程约束

- 先 RED 后实现；每轮聚焦回归，T9 全量门禁。
- 数值证据优先（UMD 实测表存 `progress.md`）；不新增定时器/依赖。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与基线 | 无 | 本文件、coverage-matrix、progress、parity 行改「部分」 |
| T1 | P0 | 行分组与列宽求解器（纯函数） | T0 | `descriptions_grid.go` + 单测 |
| T2 | P0 | 横向布局重写（plain/bordered×size） | T1 | descriptions.go + 单测 |
| T3 | P0 | 竖排重写（plain/bordered） | T1 | descriptions.go + 单测 |
| T4 | P0 | 标题区/默认列/Colon/Filled/API | T2/T3 | descriptions.go + 单测 |
| T5 | P0 | 示例与 spec 重写（官方 demo 全映射） | T2–T4 | `wg/examples/descriptions/` |
| T6 | P1 | 像素回归（bg/线/圆角/间距） | T2–T4 | `descriptions_visual_test.go` |
| T7 | P1 | 文档与台账 | T5 | parity/coverage/对齐卡 |
| T8 | P1 | §6A 探针（100 实例） | T5 | gateprobe 测试 + probe 注册 |
| T9 | P0 | 全量门禁与收口 | 全部 | diag/110 审计/四目标/verify/close |

## 2. 任务详情（要点）

### T1 · 行分组与列宽求解器

- `descRowPlan(items, cols)`：纯函数返回行（每格 start/span/filled）。
- `solveColumns(m, cells, target)`：CSS 2.1 min/max 均摊 + 比例求解；
  RED：行尾拉伸、filled 断行、span 截断、跨列均摊、min>target 兜底。

### T2 · 横向布局

- plain：行 = Flex {格 Box：pad 1/16/底距，label 文本 + 冒号(2,8) +
  content（MaxWidth 预算=剩余宽，flex 填满）}；末格右距 0。
- bordered：外框 Box（Border Split 1 / Radius LG / Padding 1）+ 行
  Flex [格,线,格,…]；label 格 Fill=FillAlter、字 TextMuted、无冒号；
  线 1px Split CrossStretch；行间横线；角格 Corners 7。
- size 三档内距；换行/多行/Widget 撑高；RED 先写固定行高/裁剪用例。

### T3 · 竖排

- 每逻辑行两组物理行；label 行（text/TextDescription 或 bordered
  TextMuted+bg）与 content 行；列宽共享；末 content 行底距 0。

### T4 · 标题/默认列/API

- header：title SemiBold 16/24 + spacer + extra；底距 20。
- Columns<=0 → viewport 断点（768/576）。
- Colon *bool、Filled bool；描述注释更新。

### T5 · 示例与 spec

- demo 映射：基本/带边框/垂直/垂直带边框/自定义尺寸（Radio 真切换）/
  整行(filled)/复杂文本(多行+Table Widget)/长文本换行(定宽 600 Col2)/
  扩展（冒号关闭 + Item.Extra）→ 官方 12 条中 responsive/style/jsx/
  component-token 记 N/A（理由入卡）。
- spec：结构 9 段；用例覆盖行尾拉伸几何、bordered 行高 54±、labelBg
  占比、竖排 label 在 content 上、filled 整行宽、长文本行高 ≥44、
  Colon=false 无冒号、size 三档行高、Widget 内容存在。

### T6 · 像素

- bordered：外框/线色 Split、label 底色（FillAlter 合成）、圆角外
  透背景；plain 无底色；行底距数值析出。

### T7 · 文档

- antd-parity.md Descriptions 行重写；coverage-audit.md 更新；
  新 `alignment-cards/descriptions.md`（含 UMD 实测数值表与已知差异）。

### T8 · §6A

- 100 实例（混合 bordered/plain/vertical/size）1200×900：mount+首帧、
  稳态帧 P95、单实例失效重绘；注册 `wg-gate probe`。

### T9 · 门禁

- build/vet/checkdeps/test、wg-diag 全矩阵、110 窗 --audit、
  四目标编译、`git diff --check`；verify→run→close，等提交授权。
