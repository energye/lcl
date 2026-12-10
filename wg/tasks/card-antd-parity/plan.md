# Card antd 对齐（现有实现收口）· 组件开发计划

> 状态：CLOSED（2026-12-10；T0–T9 全部完成，门禁 PASS tree `f5b03d0f`，
> audits=110/110；等待提交授权，未 commit/未 push）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/display.go`（Card）
>
> 关联：`wg/examples/card/{main.go,spec.json}`、
> `docs/wg-engine/antd-parity.md`（Card 行）、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/card.md`（新）
>
> 基准：**antd 5.29.3** `components/card/{Card.tsx,Meta.tsx,Grid.tsx,index.tsx}`、
> `components/card/style/index.ts` 与官方 demo（basic/border-less/component-token/
> flexible-content/grid-card/in-column/inner/loading/meta/simple/tabs）；
> 关键数值用官方 UMD（antd@5.29.3 + React18 + dayjs）本地真实 DOM 实测复证
> （2026-12-10，Windows Chromium，reset.css + 计算样式 + getDesignToken）。

---

## 0. 新会话先读

1. 本文件 + `progress.md`；
2. `wg/widgets/display.go` Card 段（现状：分段结构 head→cover→body→actions）；
3. `wg/widgets/card_test.go`、`card_visual_test.go`（度量/像素回归）；
4. `wg/examples/card/{main.go,spec.json}`（6 demo / 26 用例）；
5. `docs/wg-engine/alignment-cards/card.md`（对齐卡：决策与差异清单）。

### 官方实测基线（2026-12-10，antd@5.29.3 UMD 计算样式）

| 项 | 实测值 |
|---|---|
| 卡片盒 | 300×213（title+3p）；`border:1px solid #F0F0F0`、`radius:8`、bg `#FFF`、**无阴影**、padding 0 |
| 分段让位 | 头/正文坐标从**边框内侧**起算（border-box）：head x=1 w=298 |
| 头部 | h=56、`padding:0 24`、`border-bottom:1px #F0F0F0`、`margin-bottom:-1`、字 16/25.14/600、色 rgba(0,0,0,.88)、wrapper 垂直居中（内容盒 55 内居中） |
| 标题 | x=25（1+24）、inline-block flex:1 ellipsis |
| extra | margin-inline-start auto、字 14/400、色 rgba(0,0,0,.88) |
| 正文 | `padding:24`、radius `0 0 8 8`、y 从 head 底 −1 起算（内容顶=80.08） |
| actions | ul `border-top:1px #F0F0F0`、bg #FFF、radius `0 0 8 8`、**h=47**（border 1 + 内容 46） |
| actions li | `margin:12px 0`、h=22、w=298/3=99.33（等分 100/n%）、textAlign center、色 rgba(0,0,0,.45) |
| actions span | display block、min-width 28、14/22、cursor pointer、hover 色 #1677FF；li:not(last) 竖线 1px #F0F0F0（高=22，不含 margin） |
| cover（有头） | 全面宽（298+左右 -1 出血=300）、y=56（头 56 −1 互叠）、margin `-1px -1px 0` |
| cover（无头） | y=0（顶部 -1 覆盖顶边框） |
| 无边框 variant | 无 border、`box-shadow: 0 1px 2px rgba(0,0,0,.03), 0 1px 6px -1px rgba(0,0,0,.02), 0 2px 4px rgba(0,0,0,.02)`（三层）；头内距 0 24、正文 x=24 |
| small | 头 38 / `padding:0 12` / 字 14/22/600；正文 padding 12 |
| type=inner | 头 bg `rgba(0,0,0,.02)`、头题字 14；正文 `padding:16px 24px` |
| loading | 正文替换 Skeleton(active, 4 行, 无 title)，actions 保留；`overflow:hidden`、body user-select none |
| tabs | tabList 有值时头部扩为 Tabs（head h≈97.14、title/extra padding-top 16、tabs margin-bottom -25、bar 底 1px #F0F0F0） |
| hoverable | cursor pointer；hover 边框转透明 + `box-shadow: 0 1px 2px -2px rgba(0,0,0,.16), 0 3px 6px 0 rgba(0,0,0,.12), 0 5px 12px 4px rgba(0,0,0,.09)` |
| Grid | w 33.33%、padding 24、5 组 1px #F0F0F0 投影线；hoverable hover 转 cardShadow |
| Meta | margin `-4px 0`、flex；avatar padding-inline-end 16；detail flex:1；title 16/600/heading/ellipsis；description .45 |
| token 对照 | colorBorderSecondary `#F0F0F0`（dark `#303030`）= wg `Color.Split`（同值）；colorTextHeading .88 = wg `Color.Text`；colorTextDescription .45 = `Color.TextDescription`；colorFillAlter `rgba(0,0,0,.02)` |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 分段结构**：外层 Box（底/圆角/描边或阴影）+ 内列 `head → cover → body →
  actions`；各段自带内距与通栏线，不再用「外层 padding + 负 margin」模拟。
- **D2 盒模型映射**：描边形态外层 padding=1（对应官方 border-box 内容盒
  内缩），cover 左右（无头时含顶部）margin=-1 出血；borderless padding=0。
  官方 head `margin-bottom:-1` 原样复刻（头线与后续段互叠 1px，正文顶=80）。
- **D3 Elevated 重映射**：`false`（新默认）=outlined（1px Split 描边、无阴影，
  与官方默认一致）；`true`=官方 `variant="borderless"`（无描边 + 阴影）。
  阴影取 `Elevation[0]` 单层近似官方三层 boxShadowTertiary（如实标注）。
- **D4 头部**：仅 Title 非 nil 时存在；行 min-height 55 + 通栏 1px Split 线
  = 56；行内距 0 24、垂直居中；标题字号/字重/颜色由标题组件自带（官方
  CSS 继承——wg 值组件模型无法强制，demo 用 Label 16/SemiBold 复现）。
- **D5 正文**：Padding 默认 Space.XXL=24（antd bodyPadding）；Content/Footer
  竖排 gap 8；Footer 为 wg 扩展（官方无 footer prop）。
- **D6 actions**：满宽容器 bg Surface + 分角圆角（底角 LG）+ 顶部通栏 1px
  Split 线；行 min 46（官方 li margin 12 0 + 行盒 22）；逐项 FlexTight 等分、
  项间 1px×22 竖线、项内容 Box Center、光标 Pointer；悬停转主色依赖官方
  CSS 继承，任意 widget 无法统一着色——由操作项组件自管（对齐卡标注）。
- **D7 cover**：顺序在头后、正文前；全面宽；内容不得设固定宽（官方
  `> * width:100%` 强制，wg 显式 fixedW 优先）；顶角圆角官方施加于子元素，
  wg 无分角裁剪原语、不施加（内容组件自查，对齐卡标注）。
- **D8 Label 增补 Weight**：`Label.Weight text.Weight`（零值=Normal）——
  卡头 16/600 需要值组件表达字重（最小增补，无行为变化）。
- **D9 对齐范围 = 现有 API**：Title/Content/Footer/Cover/Actions/Padding/
  Elevated。官方 `extra`/`size`/`hoverable`/`bordered`/`variant`/`styles`/
  `classNames`、`Card.Meta`/`Card.Grid`/`tabList`/`loading`/`type=inner`、
  ConfigProvider 组件级 token 覆盖 **不实现**，台账如实标注（D10）。
- **D11 文档顺序**：官方 source 顺序 head→cover→body→actions（非 cover 最顶）。
- **D12 示例宽度**：官方 demo 用 `style={{width}}`；示例用 doc.Node 定宽
  包装复现（300/240；多列行定宽 900 便于几何断言）。

### 差异 → 任务映射

| # | 差异（改前） | 任务 |
|---|---|---|
| 1 | 外层 padding 全体 12 + 负 margin 模拟通栏（非 border-box 语义） | T1 |
| 2 | 描边 `Color.Border #D9D9D9`（官方 colorBorderSecondary #F0F0F0） | T1 |
| 3 | 默认带阴影（官方默认 outlined 无阴影） | T1/D3 |
| 4 | 标题区无 min-height/无分段内距/线宽随内容、无头 56 形态 | T1 |
| 5 | 正文内距 12（官方 24） | T1/D5 |
| 6 | actions 40 高、SpaceEvenly、无竖线/无等分/无光标/无底角圆角、线色错 | T1/D6 |
| 7 | cover 在最顶（官方在头后）、负 margin=-pad、无出血语义 | T1/D11 |
| 8 | 示例无定宽、无 borderless/简单/多列形态 | T2 |
| 9 | spec 仅 3 段浅断言（无头高/内距/actions/多列几何） | T3 |
| 10 | 无像素回归（边框/分隔线/圆角/borderless） | T4 |
| 11 | 无 §6A 探针 | T5 |
| 12 | 台账 Card「部分」+ 描述过时（M9 期） | T6 |

### 工程约束

- 先 RED 后实现；聚焦回归每轮跑；T9 全量门禁。
- 不新增定时器、不引入第三方依赖、不修改无关组件。
- 验收以数值证据（token/几何/像素占比/耗时）为准，不用截图判定。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | 本文件、coverage-matrix、issues、progress；parity 行规划 |
| T1 | P0 | Card 重写（结构/度量/颜色）+ Label Weight | T0 | `display.go`、`basic.go`、`card_test.go` |
| T2 | P0 | 示例重写（官方形态 6 demo、定宽） | T1 | `wg/examples/card/main.go` |
| T3 | P0 | spec 重写（几何/颜色/存在断言） | T2 | `wg/examples/card/spec.json` |
| T4 | P1 | 像素回归（边框/线/圆角/borderless 阴影） | T1 | `card_visual_test.go` |
| T5 | P1 | §6A 探针 card-perf-100 | T1/T2 | `wg/internal/gate/probes/card_test.go`、probe.json |
| T6 | P1 | 台账/文档同步 | T2 | parity 行、coverage、对齐卡 card.md、README |
| T7 | P0 | 聚焦审计 + **用户真窗复验（停点）** | T1–T6 | audit 报告、progress |
| T8 | P0 | 全量门禁（build/vet/checkdeps/test、diag 矩阵、110 窗、四目标） | T7 | gate report |
| T9 | P0 | 任务收口 verify→close → **提交授权（停点）** | T8 | task.json CLOSED |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

**步骤**：跑改前基线（`go test ./wg/widgets -run TestCard`、`--audit`）；建
coverage-matrix/issues/progress；写本文件。基线数字：

- 单测 `TestCard*` 全绿（旧结构）；审计 pages=4 elements=0 failed=0（旧 spec 3 段浅断言）。
- 旧实现：padding 12、线色 #D9D9D9、默认阴影、cover 最顶、actions 40/SpaceEvenly。

### T1 · Card 重写 + Label Weight

**步骤**：按 D1–D8 重写 `Card.Build/buildHead/buildActions`；Label 增 `Weight`。
**验收**：`card_test.go` 度量断言全绿（头 56/分隔线 y=56/标题 x=25/正文(25,80)/
actions 47/等分/竖线 1×22/cover 出血/ borderless 79 与阴影）。

### T2 · 示例重写

6 demo：三段式（300）/actions（300）/cover（240）/无边框（300）/简单（300）/
多列（行 900 三等分）。官方不支持的 demo（component-token/flexible-content/
grid-card/inner/loading/meta/tabs）不建卡，台账标注。

### T3 · spec 重写

26 用例：头高/标题缩进/正文顶/描边色/分隔线色/actions 高/等分/竖线 2/项居中/
cover 高与出血与 y/头像灰占比/无边框背景与头高与正文顶/简单卡几何/多列等宽与
间距与同顶线。`structure.sections` 与 6 demo 标题一一对应；apiRows=8。

### T4 · 像素回归

`card_visual_test.go`：描边行 #F0F0F0（实色 1px）、圆角外透页背景、头/actions
通栏线近色、borderless 顶缘 Surface 且边缘外有阴影压暗；近色扫描容忍分数坐标
AA（±8）。

### T5 · §6A 探针

`TestProbeCard100`：100 张混合卡（描边/actions/cover/borderless）mount≤250ms、
稳态 P95≤16ms、失效重绘 best-of-3≤30ms（整页重建 100 卡，avatar 同口径）。

### T6 · 台账/文档同步

parity Card 行改「对齐」+ D9 不支持清单；coverage 条目更新；对齐卡
`alignment-cards/card.md`；README 示例表描述；demo API 表 8 行。

### T7 · 聚焦审计 + 用户真窗复验

`go run ./wg/examples/card --audit` 全绿；**停点**：用户按官方 demo 逐项真窗
复验（basic/border-less/in-column/inner? 以现有 API 范围为准）。

### T8 · 全量门禁

`go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps`、
`go test -count=1 ./wg/...`、`wg-diag` 全矩阵、全窗 `--audit`（110）、§6A、四目标
交叉编译、`git diff --check`。

### T9 · 收口

`wg-gate task verify → run → close`；**停点**：等待本轮提交授权（不 push）。

---

## 3. 明确不做 / 已知差异（写进对齐卡与台账）

1. `extra` / `size`（small）/ `hoverable` / `bordered`·`variant` 显式枚举 /
   `styles`·`classNames` / RTL——不实现。
2. `Card.Meta` / `Card.Grid` / `tabList`（含 tabBarExtraContent/onTabChange/
   tabProps）/ `loading` / `type=inner`——不实现（官方 demo 对应不建卡）。
3. 阴影单层近似官方三层 boxShadowTertiary / boxShadowCard。
4. 标题/extra/actions 文字的字号字重颜色/悬停主色由内容组件自带（CSS 继承
   不可移植）；head-title 文本省略（textEllipsis）不由组件强制。
5. cover 子内容 `width:100%` 强制与 `border-radius: LG LG 0 0` 裁剪不施加
   （显式 fixedW 优先；圆角由内容组件自查）。
6. ConfigProvider `theme.components.Card` 组件级 token 覆盖 N/A（wg 整主题替换）。

## 4. 每轮命令与门禁

聚焦：

```bash
go test ./wg/widgets -run 'TestCard' -count=1
go test -tags gateprobe ./wg/internal/gate/probes -run '^TestProbeCard100$' -count=1
go run ./wg/examples/card --audit
```

收口（T8，全量）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 5. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 发现新差异按 `OPEN-*` 记录，确认后归入对应 T，不临时扩大当前轮；
- 用户真窗复验在 T7（实现+审计后）一次，按官方 demo 逐项操作。
