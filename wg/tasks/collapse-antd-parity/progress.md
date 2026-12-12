# Collapse 对齐进度

## 2026-12-12 · 审计（T0）

- 官方源码：`components/collapse/{Collapse.tsx,CollapsePanel.tsx,style/index.ts,index.zh-CN.md}`
  + `rc-collapse@3.9.0`（Collapse/Panel/PanelContent/useItems）+ 官方 demo（basic/size/
  accordion/borderless/ghost/custom/noarrow/extra/collapsible/mix）全量精读。
- 官方 UMD 实测（antd@5.29.3 + React18 + dayjs，reset.css，本地 file://，
  `.cache/antd-collapse/umd/measure.html`，9 组变体一次 evaluate）：
  - 根：bg rgba(0,0,0,.02)、border 1px #D9D9D9、radius 8、padding 0、border-box；
  - 表头：flex / nowrap / align-items flex-start、padding 12 16、14/22、色 .88、
    cursor pointer、transition all .3s visibility 0s、高 46；icon 盒 24×22（12 图标
    + pad-right 12）、箭头 12×12 色 .88、open 时 svg rotate(90deg)、transition .3s；
    标题 flex auto，起 x=41（相对根）；
  - 内容：bg #FFF、border-top 1px #D9D9D9、content-box padding 16；展开态高 55；
  - 项：border-bottom 1px #D9D9D9、首项顶角 8、末项无底边+底角 8；
  - 手风琴：初始全收起（aria-expanded=false，content 不渲染）、role=tablist/tab；
    多开：activeKey 数组追加序；
  - small：表头 8/12/8/8 高 38、icon margin-start 4、content-box 12；
    large：项 16/24、表头 16/24/16/16 高 57.14（unitless 1.5714 行高）、
    icon margin-start 8 高 24、content-box 24；
  - borderless：根无边框、项 1px 线（末项 0）、内容透明无顶线、content-box 4/16/16；
    ghost：根透明、项无线、内容透明、content-box 12/16；
  - collapsible：header=标题/图标各自 role=button；icon=仅图标；disabled 色 .25、
    not-allowed、tabindex −1；自定义 expandIcon 替换图标本体（外盒不变）；
  - icon-position-end：icon order=1、pad-right 0、pad-left 12。
- token 对照：colorFillAlter→`SurfaceSunken`、colorBorder #D9D9D9→`Border`、
  colorTextHeading .88→`Text`、contentBg #FFF→`Surface`、colorTextDisabled .25→
  `TextPlaceholder`。
- 现状基线：`go test ./wg/widgets -run TestCollapse` 全绿（旧结构）；
  `go run ./wg/examples/collapse --audit` pages=2 elements=0 failed=0 droppedInput=2。
- 差异 12 项 → 任务映射（plan.md §0）；决策 D1–D11 冻结。

## T1 · Collapse 重写（2026-12-12）

- `display.go`：删除 Open/Multiple/OpenSet；新 API `Accordion`/`ActiveKeys []int`/
  `OnChange([]int)`（数组序=激活先后）；`Collapse.toggle` 手风琴独占+点已开全收、
  多开追加/移除保序；根 Box（SurfaceSunken/Border 1/Radius LG）+ padding 1；
  项间 1px 线；表头 46（padding 12/16 + 22 行盒 + icon 盒 24×22）、标题 flex 1、
  箭头 `Icon{right}` 12×12 + Transform 旋转 90°；内容盒（Surface、末项 Corners
  BL/BR=8）+ 1px 顶线 + 16 内距；关闭不构建内容；表头 Tab 聚焦 + 仅 Enter；
  hover 空回调零重建。
- 动效：open/arrow 双 Controller（0.2s/0.3s Motion.EaseInOut），`ctx.Ticker`
  布局前逐帧改内容高/透明度与箭头 transform；中断/反向当前值重定向；
  ReduceMotion/无帧驱动直达终态；自然高按组宽 `Layout(固定宽,自然高)` 实测；
  动画期不做整树 Build；收起落定 MarkDirty 移除内容。
- `wg/examples/app` 跟随 API（ActiveKeys=[0]）；`wg/compat` 无需改动。

## T1 测试（RED→GREEN）

- `display_test.go`：TestCollapseDefaultMulti（追加序 [0]→[0 1]→[1]）/
  Accordion（独占+全收）/ ActivationOrder（[0 2]）/ KeyboardEnter（Enter 切换、
  Space 不触发、焦点链 3）/ Geometry（46/41/12×12@17/内容 43@47/全收 142/
  根 fill+描边/箭头 0°90°）/ LastContentCorners（末项 BL/BR=8、首项无）/
  Animation（Ticker 桩：中间帧=natural×easeInOut(0.5)+透明度、落定、收起移除、
  注销）/ ContainerAnimation（RunManual 真帧泵）/ ReduceMotion / HoverNoRebuild。
- 坑：rig 下根 Box 收缩到内容宽（点击 x 按实际宽）；motionEaseInOut(0.5)≈0.5168
  （中间帧期望按 token 曲线计算）。

## T2/T3 · 示例与 spec（2026-12-12）

- 示例 3 卡：基础多开（ActiveKeys=[0]）/ 手风琴（Accordion）/ 开关回显
  （OnChange 真实渲染 `ActiveKeys = %v`）；API 5 行。
- spec 3 段 17 用例：根色 #FAFAFA/描边、表头 46、标题 Δ0=41、箭头 12×12 Δ0、
  内容白底+顶线、正文顶 Δ0=64、多开保留、手风琴互斥、全收、回显数组序。
- 坑：文档 What 文案含 "ActiveKeys" 被 locate 先命中 → 改用唯一子串
  `ActiveKeys =`（首跑 failed=2 复现）。

## T4 · 像素回归（2026-12-12）

- `collapse_visual_test.go`：根圆角外透页背景、顶边 Border 实色、表头 fillAlter、
  内容顶线/白底、项间线、底边中点白底。
- 坑：末项内容底角与根描边内弧 AA 重叠（1px 环带）像素无区分度 → 改结构断言
  Corners{BL,BR}=8（TestCollapseLastContentCorners）+ 根圆角外透背景。

## T5 · §6A 探针（2026-12-12）

- `collapse-perf-100`（gateprobe）：mount 15.7ms / 稳态 P95 0.53ms /
  失效重绘 best 10.0ms / 开合动画帧 P95 10.0ms（阈值 250/16/30/16ms）；
  已注册 `wg/gate.probes.json`（covers：display.go、display_test、
  collapse_visual_test、collapse 示例、app 示例、probes/collapse_test.go）。

## T6 · 台账/文档（2026-12-12）

- `antd-parity.md` Collapse 行重写（现有 API 收口 + 缺口清单）；hover 未迁移
  清单标注 Collapse 已迁移。
- 新增 `alignment-cards/collapse.md`（实测基线/映射/差异/坑）。
- `coverage-audit.md` 第一百八十七轮 + 数据展示条目更新。
- README 示例描述更新。

## 待办（T7–T9）

- T7：聚焦审计已 PASS（pages=4 failed=0，27 findings）；等待用户真窗复验
  （`go run ./wg/examples/collapse`，对照官方 collapse-cn 的 basic/accordion）。
- T8：用户复验通过后跑全量门禁（`go run ./wg/cmd/wg-gate run`，含
  build/vet/checkdeps/test、diag 全矩阵、全窗真窗审计、§6A 探针）。
- T9：`wg-gate task verify → run → close`，等提交授权（停点）。

## 反馈轮（2026-12-12）：表头宽度 + 官方 demo 全集

- 用户反馈：窗口只见 3 种用法；官方还有没实现的；API 列表空；展开/折叠后
  header 宽度不正确（默认最小宽，文本显示不下）。
- 根因：
  1) 文档舞台 `demoCard` 是横向收缩容器（row 不撑宽），Collapse 根未声明块级
     宽度，根随内容收缩；标题 FlexTight 在无内容驱动时收缩到最小宽——收起后
     内容不再撑宽，表头被裁。
  2) 上轮范围只收口现有 API（2 demo/5 API 行），官方 demo 未覆盖。
- 修复：
  - 根 `SetFillWidth(true)`；标题 FlexTight 增长（把 extra/末尾图标顶右）；
    示例 `doc.StageWidth` 定宽包装（块级演示的既定 helper）。
  - spec 增「根撑满舞台宽 936」「开合后第三节表头宽 ≥900」。
  - 新增 Size/Borderless/Ghost/Carded/ExpandIcon/ExpandIconPosition/
    Collapsible + 面板级 Extra/ShowArrow/Collapsible；官方 demo 全集 10 卡
    （component-token 不建卡，ConfigProvider 组件级 token 不可移植）。
- 验证：
  - 单测新增：FillWidth/Sizes/IconEnd/ShowArrowFalse/ExtraDoesNotToggle/
    CollapsibleModes/Variants/ExpandIconCustom（+ 既有 9 组，全绿）。
  - 像素新增：Borderless（无描边/透明内容/项线）、Ghost（透明/无线）、
    Carded（白根/fillAlter 卡片/间距白底）。
  - `--audit`：pages=24 failed=0，67 findings（10 卡结构 + API 12 行 +
    根宽 936 + 表头 46/38/57 + 缩进/箭头/内容 Δ0 + 变体严格色断言 +
    触发区域三模式 + disabled-no-op）。
  - §6A 复跑：mount 16.6ms / 稳态 P95 0.52ms / 失效 12.0ms / 动画帧 P95 13.0ms。
- 坑：
  - 变体实例漏设 Borderless 曾因 tol 1 漏过（47 vs 46）——无顶线断言 tol
    收紧 0.5；borderless 顶缘/项线恢复严格断言（顶缘 color Δ≤4、线
    colorRatio 0.25）。
  - <1px 宽度 frac 取色得到空矩形（int 截断 → 全黑）——描边用 5–6px 窄带
    + colorRatio。
  - gapBetween 只测横向 X——纵向卡片间距改单测（24px）。

## 反馈轮 2（2026-12-12）：动效卡顿 + 半透明帧文字变粗

- 症状：真窗展开/折叠动效卡顿；动效过程中内容文字变粗，结束后恢复。
- 定位（headless doc 页 + RunManual 诊断）：
  1) 内容盒高度逐帧变化 → 内容层像素尺寸逐帧变化，层位图缓存全 miss，
     每帧重栅格化白底+文字；
  2) `Node.SetOpacity` 递增视觉签名（参与合成层缓存键）→ 透明度逐帧变化
     同样使缓存全 miss（两处叠加：动效帧重栅格化内容与文字）；
  3) 下方内容随高度平移 → 伤害覆盖视口大部分，软件光栅重画是大头
     （profile：filler+accumulate ≈53%、blendLCD 10%）。
- 修复：
  - 引擎：`SetOpacity` → `MarkNeedsCompositeProps`（组透明度仅合成期生效，
    不递增视觉签名；SetTransform/SetClip 仍递增）。
  - 组件：内容盒固定自然高（keepSize 定位子）+ 外层裁剪盒动画高度；
    透明度只改内容盒合成属性。文字仅首帧栅格化一次。
- 验证：
  - `TestOpacityDoesNotBumpSignature`、`TestOpacityChangeKeepsLayerRasterCache`
    （层版本不变 + LayerCacheHits>0）。
  - 动效帧逐像素：vs 理论 op 混合偏差 ≤2 级（DPI 1/1.25/1.5）。
  - 动效帧耗时（headless doc 页）：1080p avg 6.8ms/max 11ms；
    1440p avg 9.7ms/max 18ms。
  - 单测/像素/审计（pages=24 failed=0）/探针全绿。
- 剩余（OPEN-01，架构取舍停点）：下方内容整片重画仍是动效帧主要成本，
  大分辨率叠加真实窗呈现可能仍掉帧；候选：A 自动图块缓存（移动子树
  升可缓存层）/ B 平移伤害 blit / C 降低动效范围（非 1:1）/ D 接受现状。

## 反馈轮 3（2026-12-12）：B 方案 · 布局刚性平移 blit

- 用户拍板按 B（收窄版）根治动效帧下方整片重画。
- 场景层：
  - 布局放置统一走 `Node.moveTo`（根节点帧序号 `BeginMoveFrame`；记录帧初
    位置/尺寸；同帧多次移动标记 multiMoved）；
  - `TakeRigidMove`：顶层移动子树（父链无移动）同轴同整数位移、子树无
    selfDirty/damageRects/尺寸变化（终值 vs 帧初）/独立移动、无阴影/effect/
    overscan（PaintBounds≠Bounds）；旧∪新可见区按**祖先裁剪**收口；收集
    selfDirty/resized（自身绘制或自带裁剪）矩形；非移动绘制节点与搬运区
    交叠且非"不透明纯色整块覆盖"的一律并入重画（正确性优先）。
  - 单遍布局的中间尺寸试排不计为 resize（终值≠帧初才算）。
- 容器层：纯滚动判定之后、`TakeRigidMove` 通过时 `moveBlitLocked`：
  `ScrollBlit` 搬移 + `ExtendPresent` + 重建伤害（暴露条带 + 变化矩形）；
  `Options.DisableMoveBlit` / `WG_MOVE_BLIT=0` A/B 开关；scale≠1 回退。
- Collapse：动效高度量化到整数 DIP（`collapseAnimHeight`），落定帧用精确
  自然高（落定一帧回退，可接受）。
- 验证：
  - `wg/scene/moveblit_test.go`：接受 + 7 类拒绝 + 移出视口旧区覆盖；
  - `wg/moveblit_test.go`：A/B 逐帧整缓冲等价（关闭/展开/多开/关一）、
    含投影按钮的移动区回退全量；
  - `wg/examples/collapse/moveblit_oracle_test.go`：真页 10 demo × 10 段
    交互逐帧等价，A 命中 42 帧、B 0 帧；
  - 帧耗时（真页 headless）：1080p 5.2ms（全量 8.0）；1440p 逐帧 4–9ms
    （全量 13.3）；点击重建/落定帧 ~14ms 回退；
  - 审计 pages=24 failed=0、app 审计 failed=0、探针 P95 13ms（100 实例
    受结构开销主导，搬移命中 9/12 帧）。

## 反馈轮 4（2026-12-12）：三项反馈根修（第一百八十九轮）

- 问题 1 嵌套遮挡：内容盒改为宽钉死/高随内容（keepSize 无界测量），外层
  裁剪盒静止态 `SetHeightAuto()`、动画期固定高度（内容实测高兜底）。
  根因：内容高是 Build 快照，内层动画不重建父级导致父自然高过期。
  回归：`TestCollapseNestedContentTracksInner`。
- 问题 2 透明层文字发粗：`PaintText(opaqueDest)` + 字形 gray 维度；
  离屏组层/半透明指令走灰度 AA（Windows `NATURAL + ALIASED_1x1`），
  根帧保持 ClearType。回归：`TestPaintTextGrayOnTransparent`、
  `TestTextOpacityLayerUsesGrayAA`、示例动效帧灰阶断言。
- 问题 3 “−” 图标消失：`Matrix.MapRect` 退化矩形保留平移（只对反向矩形
  返回空）。回归：`TestMatrixMapRectDegenerate`、
  `TestStrokeDegenerateBoundsKeepsTranslation`、
  `TestCollapseMinusIconAfterScroll`。
- 复核：collapse 47 用例全绿（临时用例已清理，新增自定义 “−” 图标墨迹用例），`--audit` pages=24
  failed=0（68 findings）；§6A collapse-perf-100：mount 19.7ms /
  稳态 P95 0.50ms / 失效 15.0ms / 动画帧 P95 15.0ms。
- 审计稳定性：新增“展开态自定义图标墨迹”用例后连续 4 轮 `--audit` 全绿
  （pages=24 failed=0，droppedInput 0–224）。期间一次运行（droppedInput=287）
  出现“基础多开·首节保留”文本目标瞬时缺失，未能复现（后续 4 轮 + 恢复
  前 2 轮均绿），按审计期物理输入干扰记录观察；若 T8 复现将按审计时序根修。

## 反馈轮 5（2026-12-12）：动效文字最终收口（第一百九十轮）

- 用户复验：灰度 AA 版动效期文字变细（与静止态 ClearType 不一致）。
  完备性论证：文字进半透明离屏层后 LCD/灰度二选一——LCD 发粗、灰度变细，
  单 alpha 通道无法表达逐通道覆盖率，任何内容透明度渐变都不可避免。
- 决策：移除内容透明度渐变，Collapse 只做高度裁剪动画（WPF Expander /
  Qt 动画展开语义）。文字全程在不透明目标上按 LCD 绘制，动效帧与静止态
  逐像素一致；同时省掉动画面板离屏缓冲与逐帧合成。
- 代码：`buildContent` 不再 `SetOpacity(p)`；`tick` 只改裁剪盒高度/箭头。
- 回归：`TestCollapseAnimationTextStable`（borderless/carded/bordered 动效后段
  文字顶端整行 vs 落定帧逐字节相等）、`TestCollapseAnimation`
  （内容不透明度恒 1）。
- 复核：widgets Collapse 全绿；示例 47 用例全绿；`--audit` pages=24
  failed=0（68 findings）；§6A collapse-perf-100：mount 19.0ms /
  稳态 P95 0.52ms / 失效 best 13.0ms / 动画帧 P95 13–15ms（无透明度层）。
- 审计采样脆弱性修复：1px 顶线/项间线在亚像素滚动位置被 AA 拆两行，
  原单行 `color` 采样偶发只取到 0.1–0.2 覆盖率行（#F2F2F2 / 占比 0）。
  改为覆盖两行像素的窄带 + colorRatio（顶线纵向 frac -0.5..1.5、项线
  0.462/0.02）；真窗 `--audit` 三连绿（droppedInput 0/474/3）。
- T8 门禁加固（首跑两处检查与第一百八十八轮契约脱节）：
  ① `diag --layers cache-invalidates-on-change` 曾用 SetOpacity 当内容
  变化；改为“仅透明度栅格化 0 / 内容变化（SetBox）栅格化 1”。
  ② `cascader-antd-parity` 单发帧测量改 best-of-3 窗（打开/展开/勾选/
  搜索键入；不调阈值）。验证：layers 16/16、cascader 探针五连绿
  （各帧 11–12ms）。
- 已知差异：官方 height+opacity 的 opacity 段不实现（对齐卡已知差异 10）。
