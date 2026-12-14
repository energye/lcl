# Divider antd 对齐（现有实现收口）· 组件开发计划

> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/basic.go`（`Divider`）
>
> 关联：`wg/examples/divider/`、`wg/widgets/widgets_test.go`、
> `wg/examples/app/main.go`、`wg/examples/multi-window/main.go`、
> `wg/widgets/formdemo.go`、`docs/wg-engine/antd-parity.md`、
> `docs/wg-engine/alignment-cards/divider.md`（新建）。
>
> 基准：**antd 5.29.3** `components/divider/index.tsx` / `style/index.ts` +
> 官方 demo（horizontal / with-text / size / plain / vertical /
> customize-style / component-token / variant）+ 官方 UMD 实测。

---

## 0. 规格冻结（官方实测基线，2026-12-14）

UMD 缓存：`.cache/antd-divider/umd/`（react18/react-dom/dayjs/antd.min.js/
reset.css + measure.html），测量页摆 25 个浅色变体 + 5 个暗色变体。

### 官方行为（实测值）

| 形态 | 值 |
|---|---|
| tokens | colorSplit light `rgba(5,5,5,.06)` / dark `rgba(253,253,253,.12)`；colorText=colorTextHeading `rgba(0,0,0,.88)` / `rgba(255,255,255,.85)`；margin=16、marginLG=24、marginXS=8、lineWidth=1；lineHeight=1.5714 |
| bare horizontal | 高 1、margin 24 0、border-top 1px solid、width/minWidth 100% |
| size bare | small marginBlock 8、middle 16、large（无类）=默认 24 |
| with-text | 高 25.14（16×1.5714）、margin 16 0、font 16/500/heading 色、span 内距 0 16 |
| with-text plain | 高 22（14×1.5714）、font 14/400、span 内距 0 **14**（1em 随字号） |
| with-text size | small marginBlock 8、middle 16、large 16（with-text 默认不动） |
| orientation center | 线段 : 线段 = 1:1（剩余宽） |
| orientation start/end（默认 5%） | 线段比 5:95 / 95:5（**作用于去掉 span 后的剩余宽**，弹性收缩实测） |
| orientationMargin=0/50（start/end） | 近端线段 0、远端 100%；span 近端 margin=0/50px；span 近端 padding=0（远端保留 16） |
| orientationMargin + center | 忽略（span 仍 16 内距、两段等分） |
| 线段竖向 | `translateY(50%)` quirk：1px 线顶边=容器垂直中线（跨中心偏下 0.5px） |
| vertical | 1×**0.9em**（14px→12.59）、marginInline 8、border-left 1px；children 不渲染 |
| dashed（1px） | Chrome 实测节奏 **3 实/2 空**（2px 宽 6/4 等比） |
| dotted（1px） | Chrome 实测 **1 实/1 空**（2px 宽 2/2） |
| variant 优先级 | dashed 与 variant 同时给出时，CSS 后序 dotted 覆盖 dashed |

### 决策（先冻结再实现）

- **D1 API 全量对齐（破坏性）**：删除 `Length`/`Thickness`/`Color`；新 API
  映射 antd props——`Vertical bool`（type）、`Text string`（children，富 Node
  N/A）、`Orientation DividerOrientation`（center=0/start/end；left/right 旧
  别名同值）、`OrientationMargin *float32`（px，仅 start/end，nil=未设）、
  `Plain bool`、`Variant DividerVariant`（solid=0/dashed/dotted）、`Dashed bool`
  （legacy）、`Size DividerSize`（unset=0/small/middle/large，large≡unset）、
  `Tokens *DividerTokens`（ComponentToken 三件：TextPaddingInline 默认 0=
  "1em 随字号"语义、OrientationMargin 默认 0.05、VerticalMarginInline 默认主题
  Space.MD=8）。
- **D2 CSS 类/DOM 属性 N/A**：className/rootClassName/prefixCls/style/
  restProps/role=separator（ARIA）——wg 无 CSS 类与 DOM 体系，逐项入卡。
- **D3 宽度语义**：horizontal 根 `SetFillWidth(true)`（CSS width:100%；
  父级无界时退化为自然宽——与全库 fillWidth 契约一致）；vertical 自然宽 1。
- **D4 间距**：block 外边距用 SetMargin 表达（bare 24、with-text 16，
  size 覆盖 8/16）；vertical marginInline 8（外层命中盒不含 margin）。
- **D5 文字度量**：行高按 antd lineHeight token 1.5714（22/14）本地复算——
  normal 25.14、plain 22；不改进全局主题 LineHeight（1.5）。
- **D6 线段绘制**：solid=1px 填充盒；dashed/dotted=CustomPaint 描边 +
  `render.Dashed`（3/2、1/1，见实测）；with-text 线段 1px 顶 margin 复刻
  translateY(50%)。
- **D7 颜色**：线=`Color.Split`（明暗实色等价）；文字=`Color.Text`
  （5.29.3 colorTextHeading≡colorText）；权重 500/400。
- **D8 命中锚**：根 `divider`、线段 `divider-line`、文字盒 `divider-text`
  （spec 几何/颜色断言用）；无交互语义（不设光标）。
- **D9 示例**：8 个官方 demo 中 customize-style（style 覆盖）N/A 标注；
  其余 7 个落地（component-token 仅组件 token 三件，全局 token 覆盖注明
  N/A）。demo 舞台给出显式宽容器（fillWidth 需要确定宽）。
- **D10 非目标（如实入卡）**：富 ReactNode children、CSS 样式覆盖
  （style/className）、ConfigProvider 全局 token 覆盖（margin/marginLG/
  lineWidth/colorSplit）、vertical 行内基线细节（top −0.06em/vertical-align:
  middle——wg 无行内文本流，用 Row CrossCenter 居中）、RTL（lg 无 RTL）、
  orientationMargin 非数值 CSS 串（%/em 等）。

### 差异 → 任务映射

| # | 现状差异 | 任务 |
|---|---|---|
| 1 | API 自定义（Length/Thickness/Color）且缺 orientation/plain/variant/size | T1 |
| 2 | 无 margin 语义（bare 24 / with-text 16 / size 8/16） | T1 |
| 3 | 带文字行高/字号/权重/内距与官方不符（旧 14/常规） | T1 |
| 4 | orientation 分栏/5%:95%/orientationMargin 缺失 | T1 |
| 5 | dashed/dotted 缺失；Chrome 节奏未复刻 | T1 |
| 6 | 竖线 32px 固定长（官方 0.9em）+ 无边距 | T1 |
| 7 | 示例仅 2 卡，无 spec/审计 | T2/T3 |
| 8 | 无像素/单测矩阵（旧测试固化错语义） | T1/T4 |
| 9 | 台账「对齐」名不副实 | T5 |

### 工程约束

- 先 RED 后实现（新 API 测试先行）；每轮聚焦回归，T7 全量门禁。
- 破坏性 API 仅示例/单测在用：同轮更新 app/multi-window/formdemo。
- 不改引擎布局/渲染语义（Divider 只消费既有 fillWidth/Flex/margin/
  CustomPaint 通道）；发现需要引擎改动先停（架构取舍点）。
- 数值证据优先；截图仅作 UMD 基准测量，不作验收。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 任务 | 依赖 | 主要产出 |
|---|---|---|---|
| T0 | 规格冻结与任务建档 | 无 | plan/progress/coverage-matrix；parity 行改「部分」 |
| T1 | 组件重写 + 单测 | T0 | `basic.go` Divider、`divider_test.go` |
| T2 | 示例重写（7 卡映射） | T1 | `wg/examples/divider/main.go` |
| T3 | spec + 真窗审计 | T2 | `spec.json`、`--audit` 绿 |
| T4 | 像素/契约测试 | T1 | `divider_visual_test.go` |
| T5 | 文档台账 | T3 | parity、alignment-cards/divider.md、coverage、README |
| T6 | §6A 性能探针 | T2 | `wg/internal/gate/probes/divider_test.go` + probe.json |
| T7 | 全量门禁与收口 | 全部 | verify→run→close |

---

## 2. 任务详情

### T1 · 组件重写 + 单测

- 新结构（见 D1–D8），删除旧字段；`NewDivider()` 保留默认构造。
- 单测矩阵：bare 高 1/margin 24、size 8/16/24、with-text 25.14/16/margin16、
  plain 22/14、start/end 剩余宽比、orientationMargin 0/50（span dx、
  padding 归零）、center 忽略 margin、variant/dashed 优先级、竖线 1×12.6+
  margin8、children in vertical 不渲染、fillWidth 宽度来源、Tokens 覆盖。
- RED：新 API 矩阵先落测试（旧实现编译失败即 RED）。

### T2 · 示例重写

7 卡：水平分隔线 / 带文字分隔线 / 间距尺寸 / 文字非标题样式(plain) /
竖直分隔线 / 线型变体 / 组件 token。每卡宽 560 容器；「何时使用」与 API
表同步（含 N/A 行）。

### T3 · spec

- structure.sections = 7 卡标题；apiRows 与实际一致。
- 用例：几何（宽 560、高 1/25.14/22、margin 24/16/8 用 YBottomAnchor 负
  delta、span dx 0/50、center/start/end 的 span 侧位）、颜色（线 Split、
  文字 Text、dashed/dotted 占比）、dotted/dashed 分段像素占比、连带
  text 内容。
- `go run ./wg/examples/divider --audit` PASS（多次重复防 flake）。

### T4 · 像素测试

- headless 合成：solid 线 1px 墨迹行色=Split；dashed 3/2、dotted 1/1
  节奏（沿行游程）；with-text 线在垂直中线；plain 内距 14。

### T5 · 文档

- `antd-parity.md` Divider 行重写（含 N/A 清单与实测值）；
  新建 `alignment-cards/divider.md`（props 全量表 + ComponentToken 表 +
  demo 映射 + 已知差异）；`coverage-audit.md` 补本轮；README 示例行更新。

### T6 · §6A

- 100 个混合 Divider（bare/with-text/plain/vertical/variant）：
  mount+首帧、稳态帧、整页失效重绘；阈值按既有组件口径；
  探针注册 `wg/gate.probes.json`（gateprobe 标签）。

### T7 · 全量门禁

`go build/vet/checkdeps/test ./wg/...`、wg-diag 全矩阵、110 窗真窗审计、
§6A、四目标交叉编译、`git diff --check`；`task verify → wg-gate run →
close`；停真窗复验/提交授权。

## 3. 明确不做（写进对齐卡）

富 Node children、style/className/rootClassName/prefixCls、role/ARIA、
ConfigProvider 全局 token 覆盖、vertical 行内 top/vertical-align 细节、
RTL、orientationMargin 非 px 串、CSS 过渡（Divider 本身无过渡）。
