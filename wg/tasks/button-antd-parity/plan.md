# Button antd 对齐（现有实现收口）· 组件开发计划

> 状态：NEW（审计完成：官方 5.29.3 源码 + 真实 UMD DOM/token 实测；未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/button.go`（样式解析 `wg/ui/style.go`、`wg/theme/theme.go`）
>
> 关联：`wg/examples/button/{main.go,spec.json}`、
> `docs/wg-engine/antd-parity.md`（Button 对齐卡）、`docs/wg-engine/alignment-cards/button.md`、
> `docs/wg-engine/coverage-audit.md`
>
> 基准：**antd 5.29.3** `components/button/*`（button.tsx / buttonHelpers.tsx /
> style/index.ts / style/token.ts / DefaultLoadingIcon.tsx）与官方 demo；
> 关键数值用官方 UMD（antd@5.29.3 + React18）真实 DOM 与
> `theme.getDesignToken()` 实测复证（light/dark 双主题）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/button.go`（现状：type 五型 + danger/ghost/loading/block/shape/icon）；
3. `wg/ui/style.go`（ResolveStyle/StyleOf/MetricsFor 共用样式系统）；
4. `wg/theme/theme.go`（ColorTokens，本轮回填 5 个 antd alias token）；
5. `wg/examples/button/{main.go,spec.json}`（7 卡 24 用例）；
6. `docs/wg-engine/antd-parity.md` §L4 Button 对齐卡。

### 官方实测基线（2026-12-08，antd@5.29.3 UMD，Windows Chromium）

真实 DOM 计算样式：

| 项 | 实测值 |
|---|---|
| 阴影 | default/dashed/small/large/circle/round = `0 2px 0 rgba(0,0,0,0.02)`；primary = `0 2px 0 rgba(5,145,255,0.1)`；danger（solid/outlined/dashed）= `0 2px 0 rgba(255,38,5,0.06)`；text/link/ghost/disabled = none |
| 禁用 | bg `rgba(0,0,0,0.04)`(#F5F5F5)、fg `rgba(0,0,0,0.25)`(#BFBFBF)、bd `#D9D9D9`、shadow none；danger+disabled 同禁用灰（禁用胜） |
| 边框盒 | 所有类型含 text/link 均有 1px 边框（text/link 为 `solid rgba(0,0,0,0)`），宽=内容+2×padding+2 |
| 两字中文 | `确定` → span `确 定`（插入 1 个 ASCII 空格）；**`letter-spacing` 实测 normal**——0.34em 规则因 textContent 含空格永不触发（官方 quirk）；`autoInsertSpace=false` 不插；text/link 与带 icon 不插 |
| 圆钮 | `shape=circle`：padding-inline 0、min-width=控件高；"A" 圆钮实测 32×32；radius 50% |
| 圆角 | 32→6 / small 24→4 / large 40→**8**；round radius=控件高（视觉=半高胶囊） |
| padding | 15/7/15（=paddingContentHorizontal16−lineWidth1）；small 字号仍 14 |
| 图标 | 1em（14/14/16）随 currentColor（hover/active/disabled/ghost 全随前景） |
| 焦点环 | `:focus-visible` outline 3px `#91CAFF`(colorPrimaryBorder) offset 1（本轮不做，见 D11） |
| 点击波纹 | antd Wave 扩散环（本轮不做，见 D11） |

官方 token 实测（`theme.getDesignToken`）：

| token | light | dark |
|---|---|---|
| controlOutline（主色投影） | rgba(5,145,255,.1) | rgba(23,117,249,.31) |
| controlTmpOutline（默认投影） | rgba(0,0,0,.02) | rgba(255,255,255,.04) |
| colorErrorOutline（危险投影） | rgba(255,38,5,.06) | rgba(238,38,56,.11) |
| colorErrorBgActive | #FFCCC7 | #5B2526 |
| colorErrorBorderHover | #FFA39E | #7E2E2F |

### 已确认的规格边界（决策，先冻结再实现）

- **D1 范围**：只对齐现有 API（type/danger/ghost/loading/block/shape/size/
  icon/iconPosition/disabled）的官方语义与视觉。`color × variant`（14 预设色）
  与 `Button.Group` 属新 API/新子组件，本轮不做、台账如实标注。
- **D2 两字中文**：按官方实测落地——string 单子节点、无 icon、非 text/link、
  autoInsertSpace 开（默认）时插入 1 个 ASCII 空格；**不加 0.34em 字距**
  （5.29.3 实测 0.34em 规则对 string 子节点不生效）。新增 `AutoInsertSpace *bool`
  （nil=默认 true）。
- **D3 阴影**：新增 3 个 theme token（ControlOutline / ControlTmpOutline /
  ErrorOutline）；Button 映射 `scene.BoxSpec.Shadow{Dy:2, Blur:0, Spread:0}`；
  ghost/text/link/disabled 无投影。
- **D4 边框盒**：宽度恒按 1px 边框计算（text/link 边框透明，不绘制但占位）。
- **D5 圆钮**：paddingInline=0、minWidth=控件高；radius 取控件高/2
  （antd 50% 椭圆在宽>高时差异 <1px，如实标注）。
- **D6 danger 交互**（照官方 5.29.3）：
  - outlined/dashed：hover fg `colorErrorHover`、bd `colorErrorBorderHover`、底保持白；
    active fg/bd `colorErrorActive`、底白；
  - text：hover fg `colorErrorHover` + 底 `colorErrorBg`；active **fg 保持
    colorErrorHover**（官方 quirk）+ 底 `colorErrorBgActive`；
  - link：hover/active 仅 fg 变化；solid：hover/active 仅底色变化；
  - disabled 优先：danger+disabled 全形态走禁用灰（当前 dangerize 覆盖禁用色，bug）。
- **D7 disabled 底色**：`SurfaceDisabled` #F5F5F5（= colorBgContainerDisabled
  rgba(0,0,0,.04)），当前误用 SurfaceHover #FAFAFA。
- **D8 图标颜色**：一律取当帧解析后的前景色（ghost 白/主色、hover/active/
  disabled 全随）；当前 danger 恒 `Danger`、ghost 不随，bug。
- **D9 loading 扩展**：新增 `LoadingIcon *Icon`（官方 `loading.icon`）与
  `LoadingDelay time.Duration`（官方 `loading.delay`，uiTimer 延迟，展示前点击
  仍有效——官方语义）；loading 光标为默认箭头（非 NotAllowed）。
- **D10 尺寸**：large 圆角 8（borderRadiusLG）；small 字号仍 14。
- **D11 明确不做（台账标注）**：Wave 点击波纹；hover/active 200ms 颜色过渡
  （跨组件现状，全部件瞬时切换）；`:focus-visible` 焦点环（全局 FocusRing
  token 尚无组件使用）；href/htmlType/autoFocus（canvas 无锚点/表单语义，宿主职责）；
  `color×variant`/`Button.Group`（新 API）；linear-gradient demo（无 CSS
  className 机制，画布可用自绘渐变等价，不属组件 API）；multiple demo 的
  Dropdown.Button 属 Dropdown 组件。

### 差异 → 任务映射

| # | 差异 | 任务 |
|---|---|---|
| 1 | disabled 底误用 SurfaceHover | T1 |
| 2 | danger+disabled 被 dangerize 覆盖 | T2 |
| 3 | danger outlined/dashed hover 底/边框错 | T2 |
| 4 | danger text hover/active 缺底色、active fg 错 | T2 |
| 5 | 两字中文 0.34em 自排版 ≠ 官方插入空格 | T2 |
| 6 | 无 autoInsertSpace | T2 |
| 7 | 阴影缺失 | T1/T2 |
| 8 | 图标颜色不随状态 | T2 |
| 9 | large 圆角 6 ≠ 8 | T1（MetricsFor/StyleOf） |
| 10 | 圆钮宽度按内距算 ≠ minWidth | T2 |
| 11 | text/link 少 1px 透明边框（宽度-2） | T2 |
| 12 | loading 对象形态（delay/icon）缺失 | T2 |
| 13 | 禁例/危险态无回归断言 | T3/T4 |

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | plan/coverage/issues/progress；审计基线存档 |
| T1 | P0 | theme token + ui.Style disabled/large 修正 | T0 | `wg/theme/theme.go`、`wg/ui/style.go`、theme 单测 |
| T2 | P0 | Button 语义重写（D2–D10） | T1 | `wg/widgets/button.go` |
| T3 | P0 | 单测（语义矩阵 + 像素） | T2 | `wg/widgets/button_test.go`、`button_visual_test.go` |
| T4 | P0 | 示例与 spec（官方 demo 覆盖表） | T2 | `wg/examples/button/` |
| T5 | P1 | 台账与对齐卡 | T4 | parity 卡、`alignment-cards/button.md`、coverage |
| T6 | P1 | §6A 性能探针 | T3 | probe + gateprobe 测试 |
| T7 | P0 | 全量门禁与任务收口 | 全部 | diag 矩阵、110 审计、四目标、task close |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

- 跑现状基线：`go test ./wg/widgets -run 'Button' -count=1`、
  `go run ./wg/examples/button --audit`，记录结果。
- coverage-matrix 四域（功能/外观/示例/API）逐项标注。
- 生产代码零改动。

### T1 · theme token 与共用样式修正

1. `theme.ColorTokens` 新增（light/dark 双值，官方实测）：
   `ControlOutline / ControlTmpOutline / ErrorOutline / DangerBgActive / DangerBorderHover`；
   theme_test 黄金值断言。
2. `ui.ResolveStyle`：`disBg = SurfaceDisabled`；`StyleOf`：large → `Radius.LG`。
3. RED：token 值断言、disabled 底色断言、large 圆角断言先红后绿。

### T2 · Button 重写

1. 新增字段：`AutoInsertSpace *bool`、`LoadingIcon *Icon`、`LoadingDelay time.Duration`。
2. 样式链重排：StyleOf → dangerize（跳过 disabled）→ ghost（仅非 text/link）→
   loading opacity；图标/文字颜色统一取解析后前景。
3. 两字中文：插 1 空格、无字距；text/link/带 icon/autoInsertSpace=false 不插。
4. 几何：bw=1 恒占位；circle paddingInline=0 且 minWidth=控件高；
   round radius h/2；large 圆角 8（T1 已给）。
5. 阴影映射（D3）。
6. loading：LoadingIcon/LoadingDelay/loadingNow；光标 default；SetAnimating
   改跟随 effective loading。
7. danger 全交互态（D6）。

### T3 · 单测

- 语义矩阵：type×danger×ghost×disabled 解析色、两字中文四种組合、圆钮几何、
  边框占位宽度、图标色随态、loading delay/icon、Enter/Space/点击抑制。
- 像素（headless rig）：三档阴影条带、danger text hover/active 底色、
  禁用+danger 灰、large 圆角、圆钮 32×32。

### T4 · 示例与 spec

- 追加卡片（不动既有卡内的按钮数量，避免 index 位移）：
  - 「两字中文自动空格」：autoInsertSpace 关/开/ text 三钮（官方 chinese-space
    + chinese-chars-loading 的加载中形态合并）；
  - 「加载对象形态」：自定义 LoadingIcon、LoadingDelay 1s、iconPosition=end
    loading（官方 loading demo）；
  - 「危险禁用」：danger+disabled 三形态。
- spec 新用例：两字中文宽度差=空格宽、text 不插空格、loading 延迟后出现
  spinner、自定义图标、危险禁用为禁用灰、danger hover 边框 #FFA39E、
  danger text hover 底 #FFF2F0。
- 既有用例核对（禁用 token 改 SurfaceDisabled）。

### T5 · 台账与对齐卡

- 重写 `antd-parity.md` Button 卡：5.29.3 实测表、demo 覆盖表更新
  （chinese-space/loading 对齐；color-variant/legacy-group 缺失；linear-gradient N/A）、
  0.34em 字距勘误；
- 新增 `alignment-cards/button.md`（语义、数值、实现要点、验证）；
- `coverage-audit.md` 两行 Button 更新；示例 What/API 行同步。

### T6 · §6A 性能探针

- 100 个按钮 mount/首帧/稳态 P95 + hover 链路；注册 `wg-gate probe`
  （gateprobe 标签），临时探针验证后清理。

### T7 · 全量门禁与任务收口

按 AGENTS.md 全量执行：build/vet/checkdeps、`go test -count=1 ./wg/...`、
wg-diag 全矩阵、全窗真窗审计（110）、§6A、四目标交叉编译、`git diff --check`；
`task verify → wg-gate run → task close`，等用户真窗验收与提交授权（不 push）。

---

## 3. 工程约束

- 先 RED 后实现；每轮聚焦回归，T7 全量门禁。
- 颜色一律进 theme token，组件不写色值字面量（阴影色同）。
- 不改无关组件；`MetricsFor` 的 Gap 等死字段不动。
- 数值证据优先；截图不进会话。
- 每轮结果追加 `progress.md`。

## 4. 已知差异（写进台账）

1. Wave 点击波纹、hover 过渡、焦点环：全局未实现（D11）。
2. color×variant、Button.Group：新 API/子组件，另立任务。
3. 圆钮 50% 椭圆 vs 单一半径：宽>高时差异 <1px（D5）。
4. `loading` 的 icon 出现/消失宽度过渡（CSSMotion）：无中间动画（瞬时）。
5. href/htmlType/autoFocus/prefixCls 等 DOM 语义：不适用。

## 5. 每轮命令

```bash
go test ./wg/widgets -run 'Button|Theme|Style' -count=1
go test ./wg/theme ./wg/ui -count=1
go run ./wg/examples/button --audit
```

收口（T7）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```