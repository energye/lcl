# local-dirty-runtime 进度

## T0 方案审计与立项（完成）

- 只读审计结论：现有局部脏能力仅覆盖绘制阶段；组件运行时仍只有根组件
  Build（`ui.Base.MarkDirty → InvalidateRoot`），结构与布局变化仍走
  `needLayout → InvalidateAll`；浮层/按钮局部通道为特例。
- 方案审核：在 `plan.md` 冻结职责边界与 D0–D11 契约，按 T1 场景局部
  布局/结构伤害 → T2 Slot 透明性原型/迁移清单 → T3 Slot 运行时与作用域
  资源/浮层 → T4 全组件/示例迁移与特例收敛 → T5 探针文档 → T6 全量门禁
  分批推进。
- 缺口补齐：根页面壳/RootSlot 边界、Slot 布局透明性原型与父级后置装饰
  清单、浮层内容 Slot 化清单、特殊渲染路径局部伤害矩阵、状态源清单、
  诊断与白名单退出门禁均已写入 plan.md。
- 立项：`wg-gate task new --id local-dirty-runtime`（NEW）。

## T1 场景层局部布局与结构伤害原语（完成）

- 场景伤害升级为多矩形集合：`scene/damage.go` 新增 `DirtyRects()`（含
  `selfDirty` 子树范围 + 旧位置/旧伤害记录）、`LayoutDirty(rootConstraints)`
  局部布局入口与带上限的合并/压缩策略（`DirtyRect()` 保留为外包兼容）。
- 有效布局边界：`MarkNeedsLayout` 在显式边界、双轴紧约束或自身固定宽高
  处停止冒泡；改变自身外部布局属性（宽高/边距/flex/fillWidth/span/定位）
  的 setter 走上行传播，避免固定尺寸节点拦截父级重排。
- 结构/几何旧新伤害：`Add/Remove/RemoveAll/ReplaceChildrenPaint` 记录
  被移除子树的旧绘制范围（含已记录伤害）；`SetSize/SetVisible/SetOpacity/
  SetTransform/SetClip/SetText/SetBox/SetPaintOverscan` 等变更前抓旧范围，
  避免缩小/隐藏/移出后的旧像素残留。
- 容器帧管线：`layoutAll` 全量重排（D0 白名单）继续整屏失效；局部布局脏
  改走 `scene.LayoutDirty` 并只按 `scene.DirtyRects()` 逐矩形提交（不再
  `needLayout → InvalidateAll`，也移除 `sceneDirty.Any() → InvalidateAll`
  兜底）；无像素伤害的脏帧清脏避免空转。
- 合成器扁平 `Draw` 路径同步改为逐脏矩形清屏/裁剪回放；`frame.Stats`
  增加 `DamageRects` 诊断字段并在容器填充。
- 回归：`go test -count=1 ./wg/scene ./wg/composite ./wg/frame ./wg/ui
  ./wg/overlay ./wg/widgets ./wg` 全 PASS；新增场景多矩形/结构伤害/局部
  布局计数/旧新位移/越界与滤镜阴影包围盒测试、容器局部改色与布局/结构/
  变换阴影像素 oracle 测试、合成器多矩形裁剪测试。
- 下一步：T2 Slot 透明性原型 + 父级后置修改/状态源清单与布局 A/B。

## T2 Slot 透明性原型与迁移清单（完成）

- 新增 `scene.KindSlot`（封闭节点 15→16，`wg/scene/slot.go`）：透明单子挂载、
  无绘制无裁剪、默认 HitDeferToChild；`Slot(child)` 上提内容根面父布局装饰，
  Slot 盒属性经显式设置位 + `activeSlotBox` 透传并进入布局缓存键；父级不可见/
  固定尺寸/Scroll.contentExtent/命中路径均按 Slot 透明处理。`03-ENGINE.md`
  节点表同步补 `SlotNode`。
- A/B oracle：`wg/scene/slot_test.go` 覆盖 Flex 份额/fillWidth/margin/
  CrossStretch、Grid span/min-max、Stack 定位/keepSize、文本换行、固定+min/max+
  ratio、Scroll 视口/内容/偏移、隐藏子节点；`wg/slot_ab_test.go` 覆盖混排页面
  逐字节像素 diff=0、命中默认穿透/包裹局部坐标一致、真实 Table（14 行 + 父级
  flex 装饰）与 Calendar（定宽 480）逐字节 diff=0；Slot 压力例布局开销
  computes 1362→2082（1.53×，nodes 362→562）。
- 迁移清单写入 `t2-inventory.md`：
  - 父级后置修改共 131 处 / 30 文件：SetPositionKeepSize 42、SetStackPosition 38、
    SetMargin 21、SetHit 27、SetScrollBar 2、SetHitLabel 1；全部为布局装饰/
    命中包裹/滚动标记，跨 Slot 视觉样式修改为 0。
  - 状态源清单：MarkDirty 132 处/37 文件、事件绑定 97 处/39 文件、uiPost 13 处/
    8 文件、AfterLayout 5 处、Ticker/SetAnimating 各 8 处、Overlay.Show 27 处/
    20 文件、直接节点 API 与示例根壳状态逐类映射到 D2/D3/D4/D8/D9/D10 落点。
- 回归：`go test -count=1 ./wg/scene ./wg` 相关用例 PASS；既有场景/容器测试全量
  PASS（见本轮命令记录）；未提交、未 push。
- 下一步：T3 Slot 运行时（`BuildContext.Build`/Slot 脏队列/RootSlot/作用域资源/
  浮层 Slot 宿主）。

## T3 Slot 运行时与作用域资源（完成）

- `wg/ui/slot.go` 新增运行时 `Slot` 与 `SlotRuntime`：
  - `BuildContext.Build(w)` 按 Key/位置复用或创建子 Slot，`scene.Slot` 节点身份
    稳定；同实例子组件在父页壳重建时只复用 Slot，不重建内容；新 widget/
    值变化只替换该 Slot 内容；
  - `BindState`/controlBase.attach/`Slot` 自动将组件 `MarkDirty/SetState`
    绑到所属 Slot（`InvalidateRoot = slot.markDirty`），只入脏队列 + 请求帧；
  - 作用域资源（`AfterLayout`/`Ticker`/`SetAnimating`/`ReportIMECaret`/
    `ReportCaret`）按 `slotScopeKey{slot,owner}` 绑定，Slot 重建/释放时先回收
    旧登记再重绑；旧内容子树 `ForgetTree`，浮层锚点 `RetargetAnchors` 跟随；
  - `Slot.RefreshTemplate` 刷新根构建模板（主题/DPI/视口/ReduceMotion 全局
    语义）；`Dispose` 递归释放子槽位资源。
- `wg/container.go`：新增 `rootSlot` 与帧首脏槽位队列（去重、按深度由浅到深、
  `ConsumeDirty` 跳过已带走/失效槽位）；`MountWidget` 以 `NewRootSlot` 挂载根
  槽位；`rebuildDirtySlots` 局部重建后全局清扫 Dispatcher/Focus 残留；
  主题/DPI/视口/动效偏好走 `dirtyAllSlotsLocked` 全槽位重建（D0 全局语义）。
- `wg/scene/node.go` 新增 `ReplaceChild` 原子替换单子内容（先挂新子再标布局脏，
  避免空窗把脏标记冒泡到祖先，旧/新伤害按实际包围盒记录）。
- `wg/overlay/host.go`：新增 `ContentSlot` 接口与 `Entry.ContentSlot`，Show/
  Refresh/SetTheme/Close 支持槽位托管内容（内部状态只重建对应浮层 Slot，
  Refresh 不触发页面根，Close 释放槽位资源）。
- 回归（`wg/slot_runtime_test.go`，全 PASS）：
  - 子组件 `MarkDirty`：根/兄弟 Build 次数不变，仅目标 Slot 重建；父子同帧
    脏合批去重；未脏节点身份与子树录制缓存 `ReusedSubtrees>0`；局部伤害面积
    收敛到子 Slot（≤120×120 vs 整屏 300×180）；
  - RootSlot：子交互不重建根；根状态重建页壳但复用子 Slot；主题/视口变化
    重建全部依赖槽位；像素随主题切换变化；
  - 资源域：AfterLayout/Ticker 重建后不叠加旧登记、停止登记后不再执行、
    `Animating()` 收敛 false；IME/插入符锚点随局部重建重绑并在停止上报后清理；
  - 焦点/键盘/泄漏：焦点所有者与焦点树稳定（1000 次子槽位重建后焦点子节点
    仍为 1），Dispatcher 焦点重绑新节点，键盘事件持续送达，handler 数量不随
    1000 次重建增长；
  - 动态列表：KeyedList 场景下单项重建不影响兄弟，删除中间项保留同 Key
    Slot/内容复用，新项只构建自身，移除项 hook 不残留；
  - 浮层槽位宿主：内部脏只重建浮层 Slot；触发框重建后锚点改锚；Refresh 只
    重建浮层内容；Close 释放槽位资源且页面不重建。
- 验证：`go test -count=1 ./wg ./wg/ui ./wg/input ./wg/scene ./wg/composite
  ./wg/frame ./wg/overlay ./wg/widgets` 全 PASS；`go vet` 与 `checkdeps` PASS。
- 下一步：T4 全组件与示例迁移（`ctx.Build`/父级装饰迁 Slot/特例通道删除）。

## T4 全组件/示例迁移（进行中：第一批完成）

- 组合调用全迁移：
  - `wg/widgets/**` 非测试源码 `.Build(ctx)` 调用 158 处 → 0（统一 `ctx.Build(w)`）；
  - `wg/examples/**` 非测试源码 `.Build(ctx)` 调用 370 处 / 58 文件 → 0（保留
    2 处注释说明）；`doc/page.go` 的 `d.Build(ctx)` 字段回调手工修正为
    `ctx.Build(d.Build(ctx))`。
  - 运行期 Slot 新增 `InheritSlotContentProps`：内容根构建后把 fillWidth/
    flex/margin/定位/keepSize/span 上提到 Slot（父级后置装饰优先保留），修复
    嵌套组件宽度约束丢失（Collapse 嵌套高度恢复）；`Node` 新增 `parentDeco`
    显式位区分父级装饰与内容自带装饰。
- 特例通道删除（第一批）：
  - `controlBase.onHoverVisual`/`setHoverVisual` 及全部分支删除；Button/Input/
    Menu/Drawer 悬停视觉回归 Build 状态驱动；无悬停视觉触发起改用
    `tapHandlerPassive`（Avatar/Collapse）。
  - DropdownButton 分角圆角从父级 `SetBox` 后置修改迁到 Button 组件 props
    （`cornerLeft/cornerRight`），不再越过 Slot 改子根视觉。
  - 浮层宿主：`overlay.Options.Slotize` 由容器注入，`Entry.Build` 闭包在
    真实容器统一包装为 `ui.Slot`（Refresh/SetTheme/Close 走槽位
    RebuildNow/Dispose 生命周期）；独立 overlay 单测保持旧路径。
  - 输入 Slot 透明：`Dispatcher.fire` 对 Slot 祖先上的 Pointer 处理器按
    “旧合并到目标节点”语义逐个调用（目标处理后仍执行），Slot 级处理器跨子
    内容重建保持；Dropdown 等不再跨节点手工合并旧 handler。
  - Scroll 固定层：固定项登记按 Key 原地更新、子槽位局部重建后在
    `settleFixed` 同步固定内容节点；容器槽位重建后的 Dispatcher/Focus 清理
    移到布局钩子之后（避免固定内容临时未挂树时误删 handler）；纯滚动 blit
    在该帧发生布局重排时禁用。
- Slot 运行时补充：
  - `BuildContext.Build` 在父槽位重建中发现子 widget 脏位（`Dirty()`）时
    同步重建子内容（父组件更新池化子组件 props 后生效），支持 Transfer
    池化 Scroll/Checkbox/Input/Button、Anchor Affix 等场景。
  - `ui.NewSlotFromTemplate`/`WidgetFunc` 与 `Slot.refreshTemplate` 支持浮层
    包装与全局语义刷新。
- 验证（本批）：
  - `go test -count=1 ./wg ./wg/widgets ./wg/input ./wg/overlay ./wg/ui
    ./wg/scene ./wg/composite ./wg/frame ./wg/examples/doc` 全 PASS；
  - `wg/widgets` 既有交互/像素用例全过（含 Dropdown 菜单/键盘/受控、Drawer
    悬停、Collapse 嵌套/悬停、Transfer 滚动持久、Anchor 视觉）。
- 仍待完成（T4 后续 + T5/T6）：
  - 删除剩余组件内 hover 手工 `SetBox` 原地通道：autocomplete、calendar、
    cascader、colorpicker、display(breadcrumb menu)、menu、select、table、
    timepicker、tree（共 12 文件，需配合各自浮层/列表状态驱动重建）；
  - 浮层组件内手工 `panelNode.RemoveAll/Add`、`panelNode.MarkNeedsLayout`
    刷新路径彻底迁到 Slot 局部重建（datepicker/colorpicker/cascader/
    treeselect/autocomplete 等）；
  - 示例根壳状态进一步落到子 Slot（当前示例已全部 ctx.Build 组合，页面级
    回调状态仍需 T4 尾项审计）；
  - T5 探针/文档同步、T6 全量门禁（110 浅色+15 暗色审计、diag 全矩阵、§6A、
    交叉编译）。

## T4 尾项（完成）

- examples 直接 `.Build(c)/.Build(nil)` 全部改为 `ctx.Build(w)`：
  avatar/card/divider/modal/notification/popover/progress/qrcode/splitter/
  statistic/tag/watermark、`launcher/zoombar.go`（`sub.Build(z.child)`，子模板
  继承折减视口）、`widgets/display.go`（AvatarGroup 尾项 `gctx.Build(tail)`）。
  watermark 内容改为 `doc.Node` 闭包内构建；`tag` 剩余直接 Build 全部迁移。
- doc 页与根壳状态落到子 Slot：
  - `doc/page.go` 新增 `demoSlot` 槽位包装：`Demo.Build` 在独立槽位上下文执行，
    预构建（Demo.Build 内 `ctx.Build`）与 `Node` 闭包均落该 Demo Slot，页面根壳
    重建复用/隔离各 Demo 槽位；新增 `doc.StatusLabel`（`SetText` 只重建自身 Slot）。
  - `animation`（`RefreshSlot` 替代 `InvalidateRoot` 重画/文案同步）、
    `canvas-editor`（`BindState`）、`collapse`（tap 回调改 `StatusLabel`，删除
    tapIcon `InvalidateRoot`）、`drawer`（basic/form 状态改 `StatusLabel`，删除
    submit 根失效与 basic 按钮 MarkDirty）、`tag`（`closableDemo` 用 `BindState`）。
  - 回归：`wg/examples/doc/page_slot_test.go`（Demo/Build/根壳 Build 次数、
    直接返回与预构建两种 Demo 子组件局部重建）。
- D11 残留清理：
  - `scene.ReplaceChildrenPaint` 定名为通用 `ReplaceChildren`（旧子树伤害 +
    重挂旧父记账；overlay 宿主/场景单测同步）。
  - 删除 colorpicker/datepicker/treeselect/dropdown/cascader 浮层 `panelNode`
    与无槽位原地 fallback；浮层面板刷新/悬停/主题唯一走浮层 Slot
    （`panelCtx.InSlot`）；`TestDatePickerPanelFollowsTheme` 改写为真实容器
    槽位主题切换路径。
  - TimePicker 面板：删除 Build 内 `SetBox/SetTextPaint` 原地改样式，选中/悬停
    全部由 Build 按 `selIdx/hoverCol/hoverIdx` 状态渲染；浮层 Slot 局部重建；
    新增 `TestTimePickerPanelStateDrivenLocal`（hover/点选状态、槽位身份保持、
    页面根 Build 不变、触发框文本局部更新）。
  - 状态驱动 hover 原始节点补稳定 Key（controlBase `instanceKey` 统一实例前缀）：
    calendar（日/月格）、cascader（tag×/clear/item/check/search row）、colorpicker
    （clear/preset）、timepicker（cell/触发框）、dropdown（panel/item/sub）、
    select（option）、autocomplete（row）、menu（sub item）、table（cell）、tree
    （row）、display（breadcrumb menu/panel、AvatarGroup hidden row）、carousel
    （root/arrow/dot）、rate（star）、image（tool，实例前缀）、datepicker（nodeKey
    用 instanceKey）、group（Radio.Button 实例键避免 attach 覆盖）。
- 浮层局部伤害根修（本轮新增）：
  - `overlay.Host.Relayout` 只对实际移动/尺寸变化或 NeedsLayout 的遮罩/内容
    重排并记旧新伤害；已开浮层的未变化遮罩/内容不再因页面局部布局变化整屏
    重绘（Drawer 100 深层局部失效帧 best 32–34ms → ≈3.1ms）。
  - `Host.Refresh` 分离遮罩/内容伤害（内容刷新不重绘全屏遮罩）。
  - `ui.Slot.RebuildTreeNow` + `Host.SetTheme` 对槽位托管浮层递归重建子槽位，
    修复主题切换时“同值子 widget 复用槽位停留旧主题色”；回归
    `TestOverlayUnrelatedLayoutKeepsMaskDamageLocal`、
    `TestOverlayThemeRebuildsNestedSlotChildren`。
- 验证：核心包 `go test -count=1 ./wg/scene ./wg/ui ./wg/overlay
  ./wg/composite ./wg/frame ./wg/input ./wg ./wg/widgets ./wg/examples/doc`
  全 PASS（含新增回归）；`go vet ./wg/...`、`go run ./wg/internal/checkdeps`
  PASS；`go test ./wg/examples/collapse ./wg/examples/canvas-editor` PASS。

## T5 诊断、探针与文档（完成）

- 新探针：`wg/internal/gate/probes/local_dirty_runtime_test.go`
  （`//go:build gateprobe`，`TestProbeLocalDirtyRuntime`）：
  - 110 个同类 Slot 组件 + App/Layout/List/FloatButton(+Group)/Rate 组合页；
    覆盖 scene Slot/Damage/Validate、ui.Slot 局部重建、未变化子树复用与
    KeyedList 复用、FloatButton 按压/点击、App.ShowMessage 浮层；
  - 断言：根/网格构建次数不增；单项伤害 ≤8000；不相邻双脏区 ≥2 矩形；
    110 实例批量脏帧 ≤50ms；局部/全量重绘逐字节一致；挂载布局计数
    ≤2×nodes+8（byKind 观测）；重运行数值：mount≈3–5ms、单项≈0.5–1ms、
    批量≈1.8–2.5ms、nodes≈282/slots≈130。
  - `wg-gate probe new --task local-dirty-runtime --id local-dirty-runtime`
    注册到 `wg/gate.probes.json`，covers 补齐缺口：`wg/scene/doc.go`、
    `validate.go`、`damage.go`、`slot.go`、`wg/ui/slot.go`、`wg/widgets/app.go`、
    `floatbutton.go`、`layout.go`、`list.go`、`rate.go`（+探针自身）。
- 受影响既有探针冒烟全 PASS：collapse100（mount≈17.9ms/steadyP95≈0.54ms/
  invalBest≈16ms）、colorpicker100（open≈12ms）、datepicker showTime/range、
  drawer AntdParity100（mount≈12–14ms、showP95≈1ms、firstP95≈32ms、
  refreshBest≈26ms、invalBest≈3.15ms、rebuilds=1）、dropdown100
  （mount≈12ms、open P95≈95µs、hover≈2.3ms）、layout fill-chain/calendar、
  timepicker disabled/format/range、theme-switch（暗/亮跟随、已开浮层重建计数、
  popover 内容根替换+暗色正文）、以及本任务新探针。中间发现并根修两项探针
  失败：ThemeSwitch 旧断言（槽位节点稳定 → 比较内容根节点替换）与
  Drawer 深层局部失效路径（`Host.Relayout` 整屏伤害 → 局部化，见上）。
- 文档：根仓库 `docs/wg-engine/03-ENGINE.md`（§2.4 Slot 局部重建契约 +
  §11 多矩形局部伤害/浮层 relayout 语义）、`coverage-audit.md`（第二百二十七轮）、
  `alignment-cards/dropdown.md`（`ReplaceChildren` 定名同步）；`task.json`
  补 specs/probes。待 T6 全量门禁。

## T4/T5 收尾与真窗根修（T6 前）

上一轮 task verify 后全量门禁 tree=be43d9e9 失败，按失败证据逐项根修：

- 示例/组件状态迁移收尾：
  - `examples/app`：`menu.OnClick` 切页同时 `a.pane.MarkDirty()` + `a.MarkDirty()`
    （此前只换字段，页面不切）；
  - `examples/calendar`：`calLunar.OnSelect` 引用 `lunarStatus` 的初始化环
    改到 `init()`；
  - `widgets/group.go`（CheckboxGroup）、`widgets/descriptions.go`：补
    `ui.Base` 嵌入 + `BindState`，池化子复选框按父状态同步并 `MarkDirty`。
- 真窗审计失败根修：
  - button（loading 旋转 diff=0）：审计模板 `spinner-spin` 点击重建后旧节点
    脱离场景树、`BoundsInRoot` 回落原点 → 点击后重新定位新节点（探针/审计
    侧修复，非引擎缺陷）；
  - cascader（多选清除标签 36 项失败）：`win32`/`lcl` `Binder.InvokeSync` 原为
    异步（只入队不等待），审计线程 `overlayCountUI` 立即读 0 → 改为真同步
    （队列闭包 `close(done)`，投递失败内联排空兜底）；另补搜索输入框
    Placeholder/Value/Width/Height 同步 + `clearSearchText()`；
  - mentions（键入 @ 变 "@@afc @@"）：池化 Input 子组件属性同步 + `pick()`
    更新 `m.input.Value` 并 `MarkDirty`；
  - dropdown（子菜单几何）：面板刷新后行节点被替换，子菜单锚点仍指旧节点 →
    `subAnchors[path]` 记录最新行节点 + `liveSubAnchor()`，`RetargetAnchors`
    支持按稳定 Key 在替换子树内重新定位锚点；
  - segmented（邻居切换帧 diff=0.0004）：池化 `segmentItem` 同步 `selected`
    并 `MarkDirty`（不放宽像素阈值）；
  - table（展开 caret 点击无反应）：按下触发行 hover 重建，Slot 节点身份
    稳定，新构建在同一节点上覆盖新 GestureDetector（未 arm），抬起按节点
    查表拿到新 handler → tap 丢失。根修：`Dispatcher.capture` 保存按下时
    路径 handler 快照，捕获期间 Move/Up/Cancel 沿快照分发（恢复旧路径
    "捕获路径旧节点 handler 保留"语义）；回归
    `TestCaptureSnapshotSurvivesHandlerReplace`。
- 探针回归根修（不改 §6A 门槛）：
  - `TestProbeCalendarBatch100`（~103ms>80ms）：日历根固定模式高度
    （月 791 / 年 537）使日历 Slot 成为布局边界；`paintFootprintInRoot`
    改单趟 DFS 带父矩阵；`RetainRoot`/`PruneDetached` 改按父链判定（不再
    全树建 map）；`SubtreeCache` 预遍历 `infos` 表跨帧按 epoch 复用。重跑
    mount+首帧≈216ms、稳态 P95≈3.6ms、点选≈47ms PASS；
  - `TestProbeTextArea10k`（滚动 P95≈51–53ms>16ms）：虚拟化滚入新行在
    `scrollPaintContent` 子树内新增节点 → 布局脏 → 纯滚动 blit 被禁。
    根修：`scene.LayoutDirtyConfinedToScrollPaintContent()` 判定布局脏全部
    限于已渲染的 scrollPaintContent 子树时仍走 blit；重跑 wheelP95≈3.5ms、
    longWheelP95≈2.7ms PASS。
- 真窗审计复跑：table failed=0；其余受影响窗（app/button/cascader/dropdown/
  mentions/segmented 等）逐窗复跑结果见 T6 全量门禁。
- 复跑中新暴露的引擎级根因（已修 + 回归）：
  - table 展开 caret 点击（见上捕获快照）；顺带修 `TestDropdownSubmenu`
    断言取到 hover 重建后的旧行节点 bounds（改为重定位最新行节点）。
  - app 复选框 colorDelta 0.085<0.15：页面切换后位置复用槽位继承了旧组件的
    flex 装饰（复选框被拉宽 1144px）。根修 `scene.Node.ResetSlotDecorations()`
    + `Slot.buildChild` 换组件实例时清空父级布局/命中/显隐装饰；回归
    `TestSlotReuseResetsStaleParentDecorations`。
  - cascader 多选清除/标签 5 项失败：tag 换行触发框高 32→60，`ReplaceChild`
    把 Slot 当固定尺寸布局边界拦下冒泡，父级行仍按 32 裁回内容（清除钮被裁到
    框外点不到）。根修 `ReplaceChild` 新旧子树透传固定尺寸不同时
    `markNeedsLayoutUpward`，且 `markNeedsLayoutUpward` 越过 KindSlot 祖先
    不拦截；回归 `TestSlotContentFixedHeightChangeRelayoutsParent`。
  - 复跑结论：app/button/cascader/dropdown/mentions/segmented/table 真窗审计
    全部 failed=0；核心包测试、`go vet ./wg/...`、`checkdeps`、主探针
    （local-dirty-runtime/CalendarBatch100/TextArea10k）与 20 项既有探针冒烟
    全 PASS。

## 第一轮全量门禁失败根修（T6 前，第二轮）

第一轮全量门禁 tree=3552eb32 失败：audits 106/110（build/vet/checkdeps/test/
diag/probes 全 PASS）。四个失败窗逐项定位并根修：

- form（2 项）：`Form.Build` 池化 Input 同步 `Status` 后未 `MarkDirty`，
  Slot 复用同一实例时 `sameWidget` 为真不重建 → 错误/恢复态不刷新。根修
  `widgets/tree.go` 两处 `ch.MarkDirty()`。
- colorpicker（2 项）：`buildInputRow` 池化 rgb/hsb/hex/alpha Input 改写
  Value/Status 后未 `MarkDirty`。根修 `widgets/colorpicker.go` 四处
  `MarkDirty()`。
- calendar（5 项）：`buildHeader` 池化年/月/模式 Segmented 同步状态后未
  `MarkDirty`；示例 `lunarStatus` 初始文案取包级零值 `calLunar.Value` 越界。
  根修 `widgets/calendar.go` 三处 `MarkDirty()` + `examples/calendar/main.go`
  改用 `fixedNow()` 初始文案。
- anchor（6 项）：
  - `ForgetTree` 误清理仍挂在场景根内的活节点 handler：Affix 固定层 wrap
    接管子槽位节点 / Scroll 固定层重挂内容后，旧内容根 `Parent()!=nil`
    仍存活，但 `Slot.rebuildContent` 仍调用 `ForgetTree(old)` 把活节点
    handler 全部删除 → 锚项点击静默丢失。根修：`ui/slot.go` 仅当旧内容根
    `Parent()==nil`（真正卸载）才清理；`Dispatcher.ForgetTree` 增加
    `nodeAttachedTo(root, d.root)` 早退（子树根仍在场景根内不清理）。
  - 状态标签（显示/onChange/容器 offset）只在回调里 `SetText`，点击滚动
    动画期间未同步 → 示例改用 `ctx.AfterLayout` 每帧布局后派生同步
    （`examples/anchor/main.go` 四个 demo）。
- 复跑结论：form/colorpicker/calendar/anchor 逐窗审计 failed=0。
- 清理全部临时调试埋点（anchor/dispatch/spec.go 等 `[andbg]`/`[clickdbg]`
  与 `AUDIT_CLICK_DEBUG`），grep 确认 wg 内无残留；gofmt 无差异。
- 第二轮全量门禁 PASS tree=`8dd129922872f6fe3ac8d73d8732b1e68f1c76a8`
  （260 步全 PASS，audits 110/110 + 暗色 15/15，无 FAIL/TIMEOUT）；
  `wg-gate task close --id local-dirty-runtime` 已 CLOSED，等提交授权
  （未 commit、未 push）。
