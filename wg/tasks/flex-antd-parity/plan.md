# Flex antd 对齐（现有实现收口）· 组件开发计划

> 状态：已完成（T0–T8 全绿；task CLOSED，等待真窗复验/提交授权）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：新增 `wg/widgets/flex.go`（`widgets.Flex`，antd Flex 组件层）；引擎
> `wg/scene/{constraints.go,node.go,layout.go,layout_single.go}`（Wrap/Flex 语义补齐）；
> 保留 `widgets.Row/Column` 与 `scene.Flex` 兼容
>
> 关联：`wg/examples/flex/{main.go,spec.json}`、`wg/widgets/flex_test.go`、
> `wg/widgets/flex_visual_test.go`、`wg/internal/gate/probes/flex_test.go`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/flex.md`（新增）、`wg/examples/README.md`
>
> 基准：**antd 5.29.3** `components/flex/{index.tsx,interface.ts,utils.ts,style/index.ts,demo/*}`
>（本地 tarball） + 本地 UMD（antd@5.29.3 + React18 + dayjs + reset.css，
> `.cache/antd-flex/umd/measure.html`，无头 Edge `--dump-dom` 实测，2026-12-25）。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/basic.go` 的 `Row`/`Column`；
3. `wg/scene/layout.go` / `layout_single.go` 的 `predictFlexSize`/`placeFlex`/
   `desiredWrap`/`placeWrap`；
4. `wg/examples/flex/{main.go,spec.json}`（旧 5 卡非官方 demo）；
5. `docs/wg-engine/alignment-cards/empty.md` / `divider.md`（API 全量对照卡样板）。

### 官方 UMD 实测基线（antd 5.29.3，light）

- 根：`display:flex; margin:0; padding:0`；`:empty → display:none`（0×0）；
  `vertical → flex-direction:column`；无自身视觉。
- 默认：`justify-content:normal` 实证等价 start；`align-items:normal` 实证
  等价 stretch（水平无 align 类，auto 交叉尺寸仍拉伸；vertical 加 stretch 类）。
- gap 预设（源码 `isPresetSize` 仅 small/middle/large；token paddingXS/padding/
  paddingLG）：**small=8, middle=16, large=24**；`medium` 非预设（无间隙）；
  自定义 numeric/string 进 inline style `gap`（12→12px；"10px 20px"→row10 col20），
  同时作用于主轴间隙与换行行距。
- justify 全值：normal/flex-start/start/stretch/left→起点；flex-end/end/right→
  终点；vertical 下 left/right 也为起点；center/space-between/space-around/
  space-evenly 按 CSS 分配（有 gap 先扣 gap；around 首端 free/(2n)，evenly
  free/(n+1)）。
- align 全值：normal/stretch→auto 交叉尺寸拉伸，固定交叉尺寸贴起点；
  flex-start/start/self-start→起点；flex-end/end/self-end→终点；center→居中；
  baseline→首行基线对齐（无基线项按边框盒底边）；vertical 下 start 系左、
  end 系右、center 居中、stretch 拉满宽、baseline 实证退化起点。
- wrap：默认/false/"nowrap"→nowrap；true/"wrap"→wrap；"wrap-reverse"→行序
  沿交叉轴反向（自动高时末行在上；垂直列换行时首列最右）；每行独立 justify
  与交叉对齐；align-items stretch 拉到**本行**交叉尺寸；多行容器默认
  align-content:normal 实证等价 stretch（多余交叉空间均分给各行槽：高 200、
  3 行各 30 → 槽各 66.67；wrap-reverse 首行最底槽）。垂直 wrap：高 120、
  五项 60×50 → 每列 2 项；宽 320 → 列槽 106.67，wrap-reverse 首列最右。
- flex 简写（根自身作为父 flex 子项）：`1|2` = grow n, shrink 1, basis 0%；
  `auto` = 1 1 auto；`none` = 0 0 auto；`"1 1 auto"` 占剩余；`"0 0 120px"`
  固定 120；`0` falsy 不写入（默认 0 1 auto）。
- component：React 元素类型（如 section）仅换 DOM 标签，样式仍 display:flex。

### 决策（先冻结再实现）

- **D1 `widgets.Flex` API**：`Vertical bool`；`Wrap FlexWrap`
  （Off/Wrap/Reverse）；`Justify FlexJustify`（全 12 常量，零值 Normal）；
  `Align FlexAlign`（全 10 常量，零值 Normal）；`Flex string`（CSS 简写）；
  `Gap FlexGap`（Small/Middle/Large 预设 + 自定义 px 单/双值）；`Children
  []ui.Widget`；wg 扩展 `Width/Height float32`、`FillWidth *bool`。
  N/A：component（DOM 标签/组件类型）、CSS 类/DOM 属性、富 Node、RTL。
- **D2 默认值**：Justify 零值→MainStart；Align 零值→CrossStretch（Normal/
  Stretch；vertical 同）。旧 scene.Flex 默认仍 CrossStart，旧布局零变化。
- **D3 justify**：LTR 下 flex-start/start/left/normal/stretch→MainStart；
  flex-end/end/right→MainEnd（vertical 下 left/right 也 Start）；center/
  space-* 直映射。修 scene space-around 首项因子（free/(2n)）与 wrap 按行对齐。
- **D4 align**：normal/stretch→CrossStretch；flex-start/start/self-start→
  CrossStart；flex-end/end/self-end→CrossEnd；center→CrossCenter；baseline→
  新增 `scene.CrossBaseline`（水平轴首行基线，无基线项取底边；垂直轴退化
  CrossStart）。
- **D5 wrap 引擎补齐**：Node 新增 `SetWrapReverse`；placeWrap 重写为按行
  测量→行槽（默认 align-content stretch）→行内 justify→行内 stretch/baseline/
  交叉对齐→reverse 反转行序与 cross-start/end；双向轴共用。
- **D6 gap 解析**：预设取主题 Space.MD/XL/XXL（8/16/24）；自定义支持数值/
  px 单值/px 双值（CSS "row column"；水平轴 main=column gap、run=row gap；
  垂直反之）；非 px 单位（em/rem/%/vw）记已知差异（wg DIP 布局无 CSS 单位）。
- **D7 空子项/块宽**：空子项→`scene.Empty().SetSize2(0,0)`（`:empty display:none`）；
  非空根默认 FillWidth=true（Width>0 或 Flex 非空时默认 false，可显式覆盖），
  等价块级 Flex 铺满父内容宽。
- **D8 flex 简写引擎**：Node 新增 CSS flex 项字段（Grow/Shrink/Basis/Auto/
  Percent）与容器 CSS 模式；仅 `widgets.Flex` 与显式 flex 项走 CSS 分支，
  旧 SetFlex 路径不变。单行/换行：基础尺寸→grow/shrink 分配→最终约束；
  主轴不定无 grow；percent basis 相对容器主轴内容尺寸。
- **D9 示例**：官方 5 demo → 基本布局（Radio 切换水平/垂直）/ 对齐方式
  （Segmented 切换 justify/align）/ 设置间隙（Radio + Slider 自定义）/
  自动换行（24 Button）/ 组合使用（Card + 本地占位图 + 嵌套 Flex）。
- **D10 不做**：component 元素类型、CSS 类/内联样式覆盖、富 ReactNode、RTL、
  ConfigProvider flex/direction 全局配置、非 px gap 单位、动效（Flex 无动画）。

### 差异 → 任务映射

| # | 现状差异 | 任务 |
|---|---|---|
| 1 | 无 widgets.Flex 组件 API；Row/Column 仅 5+4 对齐与 gap float | T1/T2 |
| 2 | 无 CrossBaseline / wrap-reverse / 默认 stretch | T1/T2 |
| 3 | wrap 不按行 justify/stretch、无 align-content stretch、无 reverse | T1/T2 |
| 4 | space-around 首项偏移多一倍；wrap 忽略 justify | T2 |
| 5 | 无 flex CSS 简写（grow/shrink/basis/auto/percent） | T1/T2 |
| 6 | 示例 5 卡为自造约束协商，无官方 5 demo / spec 交互 | T3/T4 |
| 7 | 无单测/像素/§6A 100 实例探针 | T5/T6 |
| 8 | 台账 Flex 行过简、无对齐卡 | T7 |

### 工程约束

- 先 RED 后实现；旧场景布局缓存/像素平价不得回归（全量门禁控）。
- 不改 scene.Flex 默认语义（避免 110 窗受影响）；新行为经显式字段/方法启用。
- 数值证据优先（UMD 计算值 + 单测几何 + 像素 + 真窗 audit）。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 任务 | 依赖 | 主要产出 |
|---|---|---|---|
| T0 | 规格冻结与任务建档 | 无 | task/plan/progress/matrix/issues；UMD 基线 |
| T1 | 引擎 Flex/Wrap 语义补齐 | T0 | scene CrossBaseline/wrap-reverse/按行 justify/stretch/align-content/flex 简写 |
| T2 | widgets.Flex 组件层 + 单测 | T1 | wg/widgets/flex.go、flex_test.go |
| T3 | 示例重写（官方 5 demo） | T2 | wg/examples/flex/main.go |
| T4 | spec 与真窗审计 | T3 | spec.json、--audit 绿 |
| T5 | 像素/几何契约测试 | T2 | flex_visual_test.go |
| T6 | §6A 性能探针 | T2 | probes/flex_test.go + probe 注册 |
| T7 | 文档与台账同步 | T4/T5 | parity/coverage/对齐卡/README |
| T8 | 全量门禁与收口 | 全部 | verify → gate run → close；停真窗复验/提交授权 |

---

## 2. 任务详情

### T1 · 引擎 Flex/Wrap 语义补齐

- constraints.go：CrossAlign 新增 CrossBaseline；justify 偏移 helper。
- node.go：SetWrapReverse、FlexItemStyle/SetCSSFlexItem/SetCSSFlexContainer、
  firstBaseline（内部递归取首个文本行基线，无基线取底边）。
- layout.go/layout_single.go：
  - placeFlex：baseline、CSS 分支（grow/shrink/basis/auto/percent），旧路径不变；
  - desiredWrap/placeWrap：按行 justify、逐行 stretch/baseline、align-content
    stretch、wrap-reverse、双向轴、CSS 分支；
  - 预测/放置约束一致；旧窗 layout-count 不回归。
- 回归：scene `flex_semantics_test.go`；旧 scene 测试全绿。

### T2 · widgets.Flex 组件层
- `widgets/flex.go`：常量/结构/解析/Build（空子项、轴、默认对齐、gap、wrap、
  flex 简写、Width/Height/FillWidth、命中锚 `flex`）。
- 保留 Row/Column；新增 `flex_test.go`（全枚举、gap、wrap/reverse、默认、
  块宽、空子项、baseline、flex 简写）。

### T3/T4 · 示例与 spec
- 官方 5 demo 卡；Radio/Segmented/Slider/Button/Card/Image 复用现有控件；
  组合使用用本地占位图（无网络 IO）。
- spec 分 demo 段：切换/几何/换行/间隙/组合；`go run ./wg/examples/flex --audit` 绿。

### T5/T6/T7/T8
- 像素/几何测试；§6A `flex-antd-parity-100`；台账/对齐卡；全量门禁收口。
