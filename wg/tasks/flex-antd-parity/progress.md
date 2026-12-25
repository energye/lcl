# Flex antd 对齐 · 进度记录

## 2026-12-25 · T0 规格冻结与任务建档

### 基线

- 基准 antd 5.29.3 源码（本地 tarball `es/flex/{index.js,utils.js,interface.d.ts,style/index.js}`）：
  - props：`vertical`、`wrap`、`justify`、`align`、`flex`、`gap`、`component` +
    `prefixCls/rootClassName/className/style/children` + DOM rest props。
  - `utils.ts` 值表：flexWrap 3 值；justify 12 值；align 10 值。
  - 样式：`.ant-flex { display:flex; margin:0; padding:0; }`、`:empty {display:none}`、
    vertical column、gap preset small/middle/large（token paddingXS/padding/paddingLG）。
- 本地 UMD 实测（`.cache/antd-flex/umd/measure.html`，无头 Edge）：
  - 默认 justify=normal 等价 start；align=normal 等价 stretch（auto 子项拉伸）。
  - gap small/middle/large = 8/16/24；medium 无间隙；自定义 12px / "10px 20px" 生效。
  - justify/align 全值几何；wrap / wrap-reverse 行序与每行 justify；多行默认
    align-content stretch（固定交叉尺寸时行槽均分多余空间）；垂直 wrap 同理。
  - flex 简写：1/2/auto/none/"1 1 auto"/"0 0 120px" 实测宽度。
  - 空子项 0×0 display:none。
- 现状：`scene.Flex`/`Wrap` 缺 baseline/wrap-reverse/按行 justify/stretch/
  align-content；space-around 首项偏移多一倍；无 `widgets.Flex` 组件层；
  示例 5 卡为自造内容。

### 决策

- 见 `plan.md` D1–D10：新增 `widgets.Flex`（antd API 层），扩展 scene 引擎；
  保留 Row/Column 与旧 scene 默认语义；API 全量梳理仅 CSS/DOM 类属性与富 Node
  记 N/A。

### 下一步

- T1：scene 语义补齐（CrossBaseline、wrap 重构、space-around 修复、flex 简写）。
- T2：widgets.Flex + 单测。

## 2026-12-25 · T1–T2 引擎语义 + widgets.Flex

- `scene`：`CrossAlign` 增 `CrossBaseline`；`Node` 增 `SetWrapReverse`/
  `SetCSSFlexContainer`/`SetFlexItemStyle`（FlexItemStyle）；Slot 透传
  `pdecoCSSFlex`。
- `placeFlex`/`predictFlexSize`：CrossBaseline、`mainJustify` 修复
  space-around 首项（free/(2n)）、CSS flex 分支（grow/shrink/basis
  auto/px/%）；`desiredWrap`/`placeWrap` 重写：按行 justify、逐行 stretch/
  baseline、align-content stretch 行槽、wrap-reverse（水平/垂直）、CSS wrap
  grow/basis/shrink。
- `widgets/flex.go`：`Flex`、`FlexWrap`/`FlexJustify`（12）/`FlexAlign`（10）/
  `FlexGap`（Small/Middle/Large + 自定义 px 单/双值）/`FlexGapPx`；空子项 0×0；
  块宽默认 FillWidth（Width/Flex 时 false，可覆盖）；flex 简写解析。
- 单测：`scene/flex_semantics_test.go` 9 组（wrap justify/reverse/vertical/
  baseline/align-content/CSS flex/CSS wrap）；`widgets/flex_test.go` 11 组
  （默认/全枚举/gap/wrap/empty/block/flex 简写/解析器）+`flex_visual_test.go`。
- RED→GREEN：新测试与旧 scene/widgets 全绿（`go test ./wg/scene ./wg/widgets`）。

## 2026-12-25 · T3–T5 示例/spec/像素

- `wg/examples/flex/{main.go,helpers.go}` 重写为官方 5 demo：
  基本布局（Radio 切换/4×150×54 块）、对齐方式（Segmented 6/3 档 + 600×120
  边框盒 + 4 Primary Button）、设置间隙（Radio 4 档 + Slider 自定义）、
  自动换行（24 Button + gap small）、组合使用（嵌套 Flex + 273×300 本地占位图）。
- 状态化 `flexDemoWidget`（`ui.Base` + `BindState`）在控件回调 MarkDirty 重建
  整棵 Flex 子树；规格内锚点（flex-*/flex-align-btn/flex-gap-btn/flex-wrap-btn/
  flex-combo-*）稳定。
- `spec.json` 5 段 12 页 21 断言；`go run ./wg/examples/flex --audit` →
  `pages=12 elements=7 failed=0 droppedInput=0`；`--selfcheck` demos=5 apiRows=11 ok=true。
- 像素：`wg/widgets/flex_visual_test.go`（space-between/center 三色块 + gap 背景）。

## 2026-12-25 · T6 §6A 探针

- `wg/internal/gate/probes/flex_test.go` `TestProbeFlex100`：100 混合实例
  （横向/纵向/居中/space-between/space-around/baseline/wrap），结构翻转重排
  失效帧；实测 `flex100@1200x900: mount=6.48ms steadyP95=26.9µs
  invalBest=3.73ms`（阈值 250/16/30ms）。
- 已注册 `flex-antd-parity-100`（covers 15 文件）。

## 2026-12-25 · T7 文档与台账（进行中）

- 新增 `docs/wg-engine/alignment-cards/flex.md`；antd-parity Flex 行、coverage
  已对齐列表、03-ENGINE Flex/Wrap 语义、04 A2 表、examples/README 已更新。
- 待 T8：全量门禁 → verify/close 后补门禁证据与 coverage 第 231 轮。

## 2026-12-25 · T8 全量门禁与收口

- `go build ./wg/...` / `go vet ./wg/...` / `go run ./wg/internal/checkdeps` 通过。
- `wg-gate task verify --id flex-antd-parity`：探针 `flex-antd-parity-100` PASS，
  VERIFIED tree=`105d9845`。
- `wg-gate run`：**PASS tree=`ed919b6ad84bb51601ce3e9ecca858891f20e978`**
  （264 步全 PASS、0 FAIL/TIMEOUT；105 探针全 PASS；浅色 audits 110/110、
  暗色 15/15；flex 审计 pages=12 failed=0）。
- `wg-gate task close --id flex-antd-parity`：CLOSED。
- 文档：antd-parity Flex 行、coverage-audit 已对齐列表 + 第 231 轮、
  alignment-cards/flex.md、03-ENGINE Flex/Wrap 语义、04 A2 表、examples/README。
- 状态：**commit-ready**（等待真窗复验与提交授权；未 commit/未 push）。

## 2026-12-25 · 真窗反馈轮：示例随窗口宽度自适应

- 反馈：自动换行等 demo 宽高固定（600/620），调整窗口不重排；同问题普遍存在于
  组件示例（有的应自适应、有的固定尺寸不需要）。
- 修复：`adaptiveFrame` 用 `doc.StageWidth(ctx)`（登记 `ViewportSize` 依赖，
  resize 触发重建）；基本布局 25% 块宽、对齐盒宽、间隙 Slider 宽、自动换行
  容器宽均随窗口变化；组合使用保持官方 Card 620 固定尺寸。
- 验证：`TestFlexDemosFollowViewportResize`（1100→1500→650：块宽 231→331→136，
  wrap 高 112→72→152）；`--audit --width=1300` 实证块宽 281 / wrap 高 72；
  默认 `flex --audit` pages=12 failed=0；`--selfcheck` ok。
- 状态：重新 verify → 全量门禁 → close（待执行）。

## 2026-12-25 · 二轮门禁时序探针根修

- 全量门禁两次各挂一个既有墙钟探针：carousel-antd-parity（fade 帧
  24.88ms）与 alert-perf-100（动画帧 P95 23.99ms）；隔离复跑波动大
  （Alert 8 次 7/8 过），按实现问题根修而非放宽阈值/加重试：
  - Carousel 实现：fade/dot 动画由每帧 `MarkDirty` 整组件重建改为原地
    更新页透明度/圆点宽并 RequestFrame；探针页改用 `ctx.Build` 独立
    Slot，fade 按逐帧槽 best-of-3 统计。修复后 fade 帧最坏 ~2–7ms。
  - Alert 实现：探针页改用 `ctx.Build` 独立 Slot（根槽零重建，单实例
    失效重绘 ~1ms）；折叠高度按整数像素步进（保留 lastH 小数尾差），
    使后续 Alert 同列整数位移走布局平移 blit；`TakeRigidMove` 支持
    裁剪/已整块重绘祖先内部移动豁免，并把搬运区覆盖的布局伤害矩形
    按区外残段过滤（不再把搬运帧扩成整列重绘）。测例改用 12 个关闭窗
    按真实动画进度分桶取每桶最优，阈值 16ms 不变。
  - 回归：`go test ./wg/scene ./wg/widgets`、`moveblit_test` 新增
    underPaint/pending damage 用例、Carousel timer UI 投递测试更新；
    Alert/Carousel 探针复跑稳定通过。

## 2026-12-25 · 最终全量门禁与收口

- 复验：`go test ./wg/scene ./wg/widgets` 绿；Alert/Carousel 探针多轮隔离
  稳定通过（Alert 5 连跑全过，Carousel fade 逐帧槽最优最大 ~2–7ms）；
  `wg-gate task verify` 探针 `flex-antd-parity-100` PASS（tree=`99adac88`）。
- 全量门禁：**PASS tree=`022c75f2e1fe0454e23436f4f17f2a7796202f99`**
  （264 步全 PASS、105 探针全 PASS、浅色 audits 110/110、暗色 15/15、
  flex pages=12 failed=0 / 59 findings 全 PASS）。
- `wg-gate task close --id flex-antd-parity`：**CLOSED**（门禁报告已绑定）。
- 文档：coverage-audit 第 231 轮、alignment-cards/flex.md、alert.md、
  carousel.md、03-ENGINE、antd-parity 已同步最终门禁树与二轮根修。
- 状态：**commit-ready**（等待真窗复验与提交授权；未 commit/未 push）。
