# Alert antd 对齐（API/视觉/关闭动画）· 组件开发计划

> 状态：NEW（人工对比已出差异，尚未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/feedback.go`（Alert 段）
>
> 关联：`wg/theme/theme.go`（语义色板）、`wg/widgets/icon.go`（图标集）、
> `wg/widgets/control.go`（controlBase hover）、`wg/ui/animation.go`
> （Controller）、`wg/examples/alert/`、`docs/wg-engine/antd-parity.md`、
> `docs/wg-engine/coverage-audit.md`、`docs/wg-engine/alignment-cards/`
>
> 基准：**antd 5.29.3** `components/alert/Alert.tsx` /
> `style/index.ts` 与官方 demo（basic / style / closable / description /
> icon / banner / action / smooth-closed / custom-icon）；官方 token 由
> `theme.getDesignToken()`（antd 5.29.3）实测。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/feedback.go` 的 Alert 段（现状：错误视觉 + 仅回调不关闭）；
3. `wg/theme/theme.go` ColorTokens（缺状态边框/图标色 token）；
4. `wg/widgets/control.go`（tapHandler 的 Enter/Leave hover 差分）；
5. `wg/ui/animation.go` + `wg/widgets/ui_post.go`（Controller/uiTimer 动画原语）；
6. `wg/examples/alert/{main.go,spec.json}`；
7. `docs/wg-engine/antd-parity.md` Alert 行。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 API 命名对齐官方**：`Title` → `Message`（antd message）；保留
  `Description`；`Type` 零值改为「未指定」（antd `type` undefined）：
  `AlertAuto`（banner→warning，否则 info），显式 `AlertInfo` 仍为 info；
  `ShowIcon *bool`（undefined 语义：banner 默认 true，否则 false）；
  新增 `Banner`、`Icon`（自定义图标名）、`CloseIcon`（关闭图标名）、
  `CloseText`（antd 已废弃但保留）、`Action ui.Widget`、`AfterClose func()`；
  保留 `Closable/OnClose/Width`。`Width` 是 wg 布局必需（antd 块级宽度
  来自父级），文档标注 wg 侧差异。
- **D2 调色板**：底色 `InfoBg/SuccessBg/WarningBg/DangerBg`；
  边框 `InfoBorder/SuccessBorder/WarningBorder/DangerBorder`（新增 token，
  antd 5.29.3 实测值）；图标前景 `Info/Success/Warning/Danger`。
- **D3 视觉（官方 token 数值）**：
  - 根：flex 行、默认 `align-items:center`；有描述 `align-items:flex-start`；
    小内距 `8px 12px`，有描述 `20px 24px`；`border-radius:8`；
    `border:1px solid colorXxxBorder`。
  - 内容列 `flex:1; min-width:0`（引擎文本按分配宽重排换行）；
    message 色 = `Text`（antd colorTextHeading==colorText），
    字号默认 `SizeBase(14)`，有描述 `SizeLG(16)` 且 `margin-bottom:8`；
    description 色 = `Text`，字号 `SizeBase(14)`，仅描述时显示。
  - 图标：默认 `14`（antd fontSize）、有描述 `24`（fontSizeHeading3）、
    语义色、`margin-inline-end` 8/12。
  - 关闭：`12`（fontSizeIcon）、`margin-inline-start:8`、
    `colorIcon`（新 token）→ hover `colorIconHover`（新 token）。
  - 操作：`margin-inline-start:8`，位于内容之后、关闭之前（antd DOM 序）。
- **D4 关闭行为**：组件自持 closed 状态；点击关闭 → `closing=true` +
  `OnClose()` 立即一次 → 320ms（`ctx.Motion(th.Motion.Slow)`）高度
  1→0、上下内距 1→0、透明度 1→0（Controller + uiTimer(16ms) +
  `ctx.SetAnimating`）；动画结束 `AfterClose()` 一次并渲染 0 高空节点
  （antd 卸载语义）。减少动效/时长 0 → 瞬完 + 同帧回调。
- **D5 Banner**：无边框、radius 0；未指定 type 时 warning；未指定
  showIcon 时显示图标。
- **D6 Hover**：关闭按钮悬停色 `Icon` → `IconHover`（controlBase hover
  差分重建；无自开定时器）。
- **D7 图标形态**：antd 用 Filled 圆图标；wg 图标集全局定位是
  outline 近似（`icon-extended` 决策），Alert 沿用 `info-circle` /
  `check-circle` / `warning-circle` / `close-circle` / `close`，
  文档如实标注形态近似。
- **D8 主题修正**：新增 `InfoBorder/SuccessBorder/WarningBorder/
  DangerBorder/Icon/IconHover`；同时把暗色四个状态底与亮色 `DangerBg`
  修正到 antd 5.29.3 实测值（现值与官方存在漂移，属同一语义 token）。
- **D9 明确 N/A**：`role/aria-*`、`style/className/rootClassName/prefixCls`
  （无 CSS 类体系）、DOM `<button>` 焦点语义、ReactNode（wg 用
  string/ui.Widget）、loop-banner（外部库）、error-boundary（React）、
  component-token（主题级已覆盖）。
- **D10 示例**：重写为官方 demo 形态——基本 / 四种样式 /
  含有辅助性文字介绍 / 图标 / 顶部公告 / 操作 / 平滑地卸载。
- **D11 动画基础**：不新增引擎原语；复用 Controller/uiTimer/PostUI/
  SetAnimating；headless 单测直接驱动 tick（与 TextArea dragScrollTick
  同法）。
- **D12 性能**：100 实例 mount/首帧/稳态/失效重绘/关闭动画帧预算按
  §6A 把关；纯静态 Alert 滚动帧零回退。

### 差异 → 任务映射

| # | 差异 | 任务 |
|---|---|---|
| 1 | 标题用语义色（antd 为 colorTextHeading） | A2/A4 |
| 2 | 描述用 TextMuted（antd 为 colorText） | A2/A4 |
| 3 | 边框 `fg.WithAlpha(60)`（antd 为 colorXxxBorder） | A1/A2 |
| 4 | 内距 8/4、radius 6、图标 16（antd 8/12 与 20/24、radius 8、14/24） | A2 |
| 5 | 关闭不隐藏、无动画、无 AfterClose | A2/A3 |
| 6 | 无 banner/action/icon/closeIcon/closeText | A2/A4 |
| 7 | Type 零值无法表达 undefined（banner 默认 warning 做不到） | A2 |
| 8 | 示例仍是旧形态、spec 固化错误视觉 | A4 |
| 9 | 台账/卡片缺 Alert 语义与已知差异 | A5 |

### 工程约束

- 先 RED 后实现；每轮跑聚焦回归，A7 跑全量门禁。
- 不加新定时器原语；不引入第三方依赖；不改无关组件。
- 验收优先数值/几何/像素证据（borderWidth/borderColor/colorRatio/
  geometry/text/absent），不以截图作判定。
- 每轮把结果追加到 `wg/tasks/alert-antd-parity/progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| A0 | P0 | 规格冻结与任务建档 | 无 | 本文件、coverage-matrix、issues、progress |
| A1 | P0 | 主题 token 扩展与修正 | A0 | `wg/theme/theme.go`、`theme_test.go` |
| A2 | P0 | Alert 组件重写（API/视觉/动画） | A1 | `wg/widgets/feedback.go` |
| A3 | P0 | Alert 单测（几何/颜色/交互/动画） | A2 | `wg/widgets/alert_test.go` |
| A4 | P0 | 示例与 spec 重写 | A2 | `wg/examples/alert/`、app 示例、usage 测试 |
| A5 | P1 | 文档与台账同步 | A4 | parity、coverage、对齐卡、README |
| A6 | P1 | §6A 性能探针 | A3 | gateprobe + 注册 `alert-perf-100` |
| A7 | P0 | 全量门禁与任务收口 | 全部 | diag 矩阵、110 审计、四目标、task close |

---

## 2. 任务详情

### A0 · 规格冻结与任务建档

**目标**：把 D1–D12 落档；建立验收矩阵与问题单；生产代码零改动。

**步骤**

1. 建 `coverage-matrix.md`（功能/外观/示例/API 四域，逐项标
   `已覆盖/部分/缺失/错误/N/A` 与证据归属）。
2. `antd-parity.md` Alert 行暂改「部分」并写明缺口。
3. `issues.md` 记录实现中发现的 OPEN 项，确认后归入对应任务。

**验收**：矩阵无空白项；基线命令输出存档。

### A1 · 主题 token 扩展与修正

**目标**：Alert 需要的语义 token 在主题层一次性对齐 antd 5.29.3。

**步骤**

1. `ColorTokens` 新增（亮/暗）：
   - `InfoBorder #91CAFF / #15325B`
   - `SuccessBorder #B7EB8F / #274916`
   - `WarningBorder #FFE58F / #594214`
   - `DangerBorder #FFA39E / #5B2526`
   - `Icon`（light rgba(0,0,0,.45)→#8C8C8C；dark #7E7E7E）
   - `IconHover`（light #1F1F1F；dark #DBDBDB）
2. 修正暗色状态底到 antd 5.29.3 实测：
   `InfoBg #111A2C`、`SuccessBg #162312`、`WarningBg #2B2111`、
   `DangerBg #2C1618`；亮色 `DangerBg #FFF2F0`。
3. `theme_test.go` 黄金值补齐。

**RED**：先加黄金值断言（引用未定义 token 编译失败）。

**验收**：`go test ./wg/theme -count=1` 全绿。

### A2 · Alert 组件重写

**目标**：官方 API 语义 + 官方视觉 + 关闭动画，组合复用 Icon/Label/Button。

**步骤**

1. API（D1）：`Message/Description/Type(AlertAuto)/ShowIcon *bool/Banner/
   Icon/Closable/CloseIcon/CloseText/Action/OnClose/AfterClose/Width`。
2. 结构（D3/D5）：根 Flex 行 = 图标 → 内容列（message/description）→
   action → 关闭；内容列 flex 1，文本按分配宽重排。
3. 调色板（D2）+ Banner 特例（D5）。
4. 关闭动画（D4/D6）：Controller + uiTimer；hover 差分换关闭色。
5. 命中标签：`alert`（根）/`alert-icon`/`alert-message`/
   `alert-description`/`alert-action`/`alert-close`（审计锚）。

**RED**：新 API 用例编译失败；旧视觉断言（语义色标题/无边框 token）
失败——先红后绿。

**验收**：`go test ./wg/widgets -run TestAlert -count=1` 全绿。

### A3 · Alert 单测

- 默认与 banner 语义（type/showIcon 的 undefined 组合）；
- 四类型 palette（底色/边框/图标色）；
- 几何：内距 8/12 与 20/24、radius 8、边框 1、message 14/16、
  description 14、图标 14/24、关闭 12、action 间距 8；
- 文本长文换行（内容列分配宽重排）；
- 关闭：OnClose 立即一次、动画中间帧高度/透明度单调、AfterClose
  一次、closed 后 0 高、减少动效瞬完；
- CloseText/CloseIcon 优先级、Action 渲染、hover 色、重建保持。

**RED**：逐条先红。

### A4 · 示例与 spec

1. 示例重写为官方 7 demo（D10），有状态实例包级持有；平滑地卸载
   用 `AfterClose` 切换“已关闭/重新显示”。
2. spec 重写：
   - 四类型底色（colorRatio）+ 边框色（borderColor）+ 边框宽（borderWidth）；
   - 基本：无图标（absent alert-icon）、message 色 Text、内距高度；
   - 含有辅助性文字介绍：20/24 内距几何、message 16、描述存在；
   - 图标：图标尺寸 14/24、语义色、带描述布局；
   - 顶部公告：无边框（borderWidth 0）、默认 warning 底、showIcon=false
     无图标、error banner；
   - 操作：action 按钮文本/存在；
   - 平滑地卸载：点击关闭 → 存在 → wait 后 absent + afterClose 文本 +
     重新显示按钮恢复。
3. app 示例与 `widget_usage_test.go` 的 Title→Message 同步。

**验收**：`go run ./wg/examples/alert --audit` PASS（failed=0）。

### A5 · 文档与台账

- `antd-parity.md` Alert 行改「对齐」并重写说明（含 D9 差异）；
- `coverage-audit.md` 计数与条目；
- 新增 `alignment-cards/alert.md`（API 直译、公式、数值、测试、差异）；
- `examples/README.md` Alert 行；
- demo 标题 = spec sections；apiRows 与 API 表一致。

### A6 · §6A 性能探针

- `wg/internal/gate/probes/alert_test.go`（gateprobe）：
  100 个 Alert（含图标/描述/关闭）mount + 首帧 + 稳态帧 +
  失效重绘 + 关闭动画帧 P95；注册 `alert-perf-100`。

### A7 · 全量门禁与任务收口

按 AGENTS.md：`go build/vet/checkdeps/test ./wg/...`、`wg-diag` 全矩阵、
110 窗真窗审计、§6A、四目标交叉编译、`git diff --check`；
`wg-gate task verify → run → close`；输出真窗复验清单，等待提交授权。

---

## 3. 官方数值依据（antd 5.29.3 实测）

| token | light | dark |
|---|---|---|
| colorInfoBg | #E6F4FF | #111A2C |
| colorInfoBorder | #91CAFF | #15325B |
| colorSuccessBg | #F6FFED | #162312 |
| colorSuccessBorder | #B7EB8F | #274916 |
| colorWarningBg | #FFFBE6 | #2B2111 |
| colorWarningBorder | #FFE58F | #594214 |
| colorErrorBg | #FFF2F0 | #2C1618 |
| colorErrorBorder | #FFA39E | #5B2526 |
| colorIcon | rgba(0,0,0,.45) | rgba(255,255,255,.45) |
| colorIconHover | rgba(0,0,0,.88) | rgba(255,255,255,.85) |
| padding（默认/带描述） | 8×12 / 20×24 | 同左 |
| borderRadiusLG | 8 | 8 |
| fontSize（默认/带描述 message） | 14 / 16 | 同左 |
| withDescriptionIconSize | 24 | 24 |
| fontSizeIcon（关闭） | 12 | 12 |
| motionDurationSlow（关闭动画） | 0.3s（wg Slow=320ms） | 同左 |

---

## 4. 每轮命令与门禁

聚焦（按轮）：

```bash
go test ./wg/theme -count=1
go test ./wg/widgets -run 'TestAlert' -count=1
go run ./wg/examples/alert --audit
```

收口（A7，全量）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 5. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 新差异按 `OPEN-*` 记入 `issues.md`，确认后归入对应任务；
- 真窗复验与提交是仅有的两个必须停下的点。
