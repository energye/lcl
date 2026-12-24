# 组件级局部重建与场景局部渲染基座 · 引擎开发计划

> 状态：NEW（方案审计完成并补齐缺口，待评审/开工）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 目标：把“状态变化 → 根组件重建 → 整屏重绘”的默认路径，根治为
> “脏组件槽位局部重建 + 场景局部布局/结构伤害 + 局部光栅合成”，
> 让所有组件、图形、文字、阴影、滤镜、动画、浮层共用同一套局部脏机制。

---

## 0. 审计结论与适用范围（2026-12-23，只读审计）

当前引擎**不具备完整的脏/局部渲染能力**，只完成了“绘制阶段局部合成”半套：

- 已有：
  - 场景节点 `MarkNeedsPaint` / `DirtyRect` / `damageRects` /
    `PaintBoundsInRoot`（`wg/scene/node.go`）；
  - `Compositor.Invalidate(rect)` + 按脏矩形逐块清屏/回放
    （`wg/composite/compositor.go:279/380`）；
  - 少量特例通道：`SetBox/SetTextPaint/SetStackPositionPaint`、浮层
    `ReplaceChildrenPaint`、Button hover 原地刷新。
- 缺失：
  1. **组件运行时没有局部重建**：`ui.Base.MarkDirty` 只置根组件脏
     （`wg/ui/widget.go:238`），Container 只调用根 widget `Build`
     （`wg/container.go:619`）。37 个有状态组件、139 处 `MarkDirty/SetState`
     默认都会回落整棵根树重建。
  2. **结构/布局变化仍整屏重绘**：Add/Remove/`MarkNeedsLayout` 冒泡到根
     （`wg/scene/node.go:828`）；`SetLayoutBoundary` 只有标记，Container
     不按边界局部排版；`needLayout` 直接 `InvalidateAll`
     （`wg/container.go:2006`）。
  3. **根重建清空缓存**：`swapContent` 换整树并清 `picCache`
     （`wg/container.go:646/715`），未变化子树也无法复用层/子树缓存。
  4. **局部能力是特例**：`onHoverVisual` 只接了少数控件；其余 hover、
     勾选、展开、输入、滚动更新均走 `MarkDirty → 根 Build → 整屏重绘`。

**全局重绘白名单（D0）**：只允许三类——首帧/显式重挂载、主题/DPI/视口
尺寸变更、显式 `RequestFullRepaint`/平台清屏。其余交互、状态、结构、布局、
滚动、动画、浮层、输入都不得调用 `InvalidateAll` 或重建根组件。

---

## 1. 职责边界（冻结）

- **渲染引擎层**（`wg/scene`、`wg/composite`、`wg/raster`、`wg/container`
  帧管线）：回答“改哪块像素”——局部布局、结构/移动/尺寸旧新伤害、
  多矩形 damage、clip/阴影/滤镜/变换外扩、层/子树缓存复用、局部合成。
- **组件运行时层**（`wg/ui` + 容器挂载/调度）：回答“重建哪个组件”——
  Slot 身份树、脏组件队列、局部 `Build`/节点替换、局部资源域
  （焦点/输入/布局钩子/Ticker/IME/浮层锚点）清理与重绑。
- **组件实现层**（`wg/widgets`、示例页壳）：只声明状态与 `Build`，
  通过统一 `ctx.Build(child)` 组合；不再为每个交互维护局部重绘特例。

---

## 2. 设计契约

### D1 透明 Slot 节点（scene）

- 新增透明挂载节点（`KindSlot` 或等价轻量节点）：单子内容、无自身绘制、
  无裁剪，命中默认 `HitDeferToChild`。
- 布局透明性必须逐语义证明：父约束（tight/loose/unbounded、min/max）原样
  传给内容并返回内容尺寸；覆盖 Flex 主轴份额/CrossStretch/fillWidth、
  Grid span、Stack 绝对定位/`keepSize`、Scroll 视口与内容、文本换行、
  `min/max/ratio/fixedW/H`。
- 父级写在 Slot 上的布局装饰（margin、flex/flexFit、fillWidth、显式
  width/height 约束、Stack 定位、命中包裹）由 Slot 持有并参与布局；
  视觉样式（Box 填充/边框/分角圆角/阴影/前景色）必须是组件 props 或
  Slot 外包装，禁止父级越过 Slot 改子组件根节点视觉。
- **T2 必须交付父级后置修改清单**：枚举 `wg/widgets` 中所有对
  `child.Build(ctx)` 返回节点再调用 `SetBox/SetCorners/SetWidth/SetHeight/
  SetMargin/SetFlex/SetFillWidth/SetHit/SetPosition*/SetKey` 的站点，
  逐条分类为“Slot 布局装饰”或“改为组件 props/包装”，清零跨 Slot 视觉修改。

### D2 组件槽位树与稳定身份（ui）

- 新增 `BuildContext.Build(w ui.Widget) *scene.Node`：为子组件取得/创建
  Slot 并返回 Slot 供父级装饰和加入布局。
- Slot 记录 widget 实例、Key、当前内容根节点、父 Slot、Build 上下文、
  局部资源域。同父重建按 Key（无 Key 按位置）复用 Slot；内容重新 Build
  只替换 Slot 内部内容。
- `ui.Base.BindState`、`controlBase.attach` 把 `invalidate` 绑到**当前
  构建 Slot**，不再绑根；`SetState/MarkDirty` 仅登记该 Slot 脏 + 请求帧。
- 帧首只重建脏 Slot：`old := slot.child; new := w.Build(slotCtx)`，
  在 Slot 内替换内容；父 Slot/父组件不重建。同帧多脏 Slot 合批，嵌套脏
  Slot 去重到最小集合。
- 同一 Widget 实例被多处复用时，每处 Slot 独立登记，`MarkDirty` 使所有
  关联 Slot 脏（或由 Key/独立实例约束唯一）；动态列表复用沿用 Key 语义。

### D3 根页面壳与根 Slot

- 根组件挂在 `RootSlot`。**普通子组件交互/状态变化不得令 RootSlot 变脏**。
- 根组件自身 state 变化只允许重建 RootSlot 页壳；页壳必须轻薄，通过
  `ctx.Build` 复用 Key/位置未变的子 Slot，子组件内容不重建；页壳输出
  diff 只按实际变化节点记录局部伤害。
- 主题、DPI、视口尺寸变化可标记 RootSlot/全树重建，这是全局语义变更；
  `RequestFullRepaint` 只用于首帧/挂载/平台清屏。
- T4 排查全部示例与文档页根组件：交互状态（状态文本、选中值、展开、
  输入）必须落在子组件 Slot，不得通过根页面变量触发根 Build。

### D4 局部资源域

组件重建时的清理/重绑必须限定在脏 Slot 子树：

- Input Dispatcher 旧节点 handler 清理、新节点注册；
- Focus 旧节点替换、焦点保持与 `ReplaceFocus`；
- AfterLayout 钩子、Ticker/Anim claim、IME caret 锚点、ReportCaret；
- overlay `RetargetAnchors`/锚点跟随；
- 旧树释放与 `picCache`/层缓存只失效受影响节点，禁止全量 `Reset`。

Slot 重建前后记录旧/新子树的绘制外包盒，写入局部伤害。

### D5 场景局部布局（scene + container）

- 布局边界语义（参考 Flutter relayout boundary）：
  - 节点收到紧约束（宽高均由父确定）或自身固定宽高时，尺寸变化不向父
    冒泡布局，是有效布局边界；显式 `SetLayoutBoundary(true)` 继续支持。
  - Container 收集脏布局边界子树，按各自最后约束局部 `Layout`；
    不再 `scene.AnyDirty().Layout / needLayout → InvalidateAll`。
- 布局期伤害：帧首快照脏边界子树内全部节点旧根空间绘制外包盒；布局后
  对比新盒，旧∪新并入 damage（覆盖移动、改尺寸、重排）。
- 若边界自身尺寸变化且父依赖其尺寸，继续向上一层边界传播，直到有效
  边界；只有全屏级布局根变化才产生全屏（或全祖先区域）伤害。

### D6 结构/图形/效果通用伤害（scene）

- 通用子树旧/新伤害原语：`Add/Remove/ReplaceChild(ren)`、显隐、样式/
  文本/几何变更都在变更前抓旧包围盒，变更后取新包围盒。
- `SubtreePaintBoundsInRoot` 统一包含：阴影/发光/模糊 3σ、spread、
  transform、paintOverscan、越界绝对定位子节点；被祖先裁剪时允许保守
  向外扩，不得漏像素。
- 节点保留身份；替换/新增不导致整树重录或缓存清空。只失效变更子树及
  祖先的录制；未变化子树继续命中层/子树缓存。

### D7 多矩形伤害与局部合成（container + composite）

- 场景伤害从单一外包矩形升级为矩形集合（合并重叠/邻近矩形，上限与
  压缩策略防止碎片爆炸）；`Compositor.Invalidate` 按矩形逐个绘制。
- `host.Surface.Root().StructureDirty()` 只用于视口/平台画布结构变化；
  场景内节点增删不再触发 Surface 结构全屏失效。
- 不得因局部伤害集合外包变大而合并成整屏清屏；只清每个脏矩形。

### D8 浮层槽位化与局部领域

- 浮层宿主 `Entry.Build` 统一返回 Slot 挂载的组件树（或包装为
  `ui.Widget`）；浮层内部状态通过普通 Slot `MarkDirty` 局部重建，
  `Refresh/SetTheme` 只影响对应 Slot，不触发根组件 Build。
- 覆盖全部浮层生产组件：Dropdown/Dropdown.Button 及子菜单、
  Select/AutoComplete/Cascader/TreeSelect/Mentions、DatePicker/
  TimePicker/ColorPicker、Drawer/Modal、Tooltip/Popover/Popconfirm、
  Message/Notification 的内容/动作区；逐项列出并迁移。
- 焦点域、输入捕获、IME、锚点跟随、z 序、mask 与关闭策略保持；
  浮层 Slot 重建只在浮层内容旧/新矩形与底层暴露区域产生局部伤害。

### D9 特殊渲染路径局部伤害矩阵

所有快路径必须遵守 damage 契约，逐项实现并配像素/残影测试：

| 路径 | 局部规则 | 必测 |
|---|---|---|
| Box/Text/Image/Path 直属节点 | 旧/新 PaintBounds | 无残影/新内容完整 |
| Clip Rect/RRect/Path | 伤害裁到祖先裁剪交集，保留裁剪外旧像素 | 裁剪内外像素 |
| Opacity/Effect/Filter 离屏层 | 层 bounds 变化取旧∪新；成员脏只重绘层内区域 | 组透明/模糊/发光 |
| 阴影/边框/圆角/overscan | 3σ/偏移/spread/overscan 全纳入 | 分数坐标/DPI |
| Transform/缩放/旋转 | 旧∪新变换包围盒，缓存签名失效 | 移动/缩放/DPI |
| 滚动 blit/刚性移动/固定层 | 快路径只搬运不变量子集，其余局部重绘；禁止为省事 InvalidateAll | 长行/固定头/滑块 |
| CustomPaint/Canvas/Chart | 直接式节点复用节点级脏与局部伤害 | 曲线/画布重绘 |
| 文字/LCD/IME/光标 | 文字节点/光标旧新范围 + 字形缓存保留 | 输入/候选定位 |
| Ticker/动画/Wave | 只标动画节点自身脏；不关全局缓存 | 动画帧面积 |
| KeyedList 增删/重排 | 旧节点移除旧盒 + 新节点新盒；未动子树保留 | 残影/缓存命中 |
| 浮层/mask/箭头 | 旧∪新子树包围盒；关闭恢复底层 | 关闭像素恢复 |

任何快路径若暂不支持某类变化，只允许回退**该局部区域**为普通局部
重绘，不得回退整屏。

### D10 状态源清单与诊断

- 清点全部状态入口：`MarkDirty/SetState`、事件回调（OnClick/OnChange/
  输入/键盘）、浮层 Refresh/SetTheme、`uiTimer/PostUI`、Ticker/Anim、
  异步回调、直接节点 API；全部登记到 Slot 或场景脏，不漏回根脏。
- 帧诊断：根组件 Build 次数、脏 Slot 数、局部 Layout 次数、damage 矩形
  数与面积、缓存复用数、是否出现非白名单 `InvalidateAll`。
- 新基座探针：覆盖重页多组件/输入/浮层/滚动/动画/图形效果，断言根 Build
  不增长、DamageArea 收敛、像素平价、§6A 既有探针不超阈值。

### D11 特例通道收敛与退出门禁

- Slot 局部重建成为默认路径；`onHoverVisual`、组件内手工 hover
  `SetBox/SetTextPaint`、浮层手工 `ReplaceChildrenPaint` 先保留 A/B，
  迁移完成且全部探针/审计通过后删除，不留永久双轨。
- 增加测试/检查冻结 `InvalidateAll` 允许位置；交互帧出现整屏伤害、
  非全局语义触发根 Build 即失败。
- 全量门禁暴露的既有 flake 也按根因修复，不以重跑/豁免收口。

---

## 3. 分批计划与验收

### T0 审计与方案冻结（完成）

- 产出：本计划 + 立项 `local-dirty-runtime` + 能力矩阵/职责边界。
- 验收：方案缺口已补齐，评审通过。

### T1 场景层局部布局与结构伤害原语

- 范围：`wg/scene`、`wg/container.go`、`wg/composite`（伤害消费/缓存复用）。
- 验收：
  - 固定尺寸兄弟局部改文本/样式/结构：DamageArea 仅在目标子树；
  - 局部重排只调用脏边界子树 Layout，计数不超过受影响子树节点数；
  - Add/Remove/Move/Resize、阴影/滤镜/越界/变换：旧像素无残留、新像素
    完整，像素 oracle 对比；多不相邻脏区按多矩形提交。

### T2 Slot 透明性原型与迁移清单

- 范围：Slot 节点最小原型（不改全组件）；父级后置修改清单；状态源清单；
  布局 A/B oracle。
- 验收：
  - 代表性布局（Flex/Grid/Stack/Scroll/Table/Calendar/Text 换行/固定尺寸/
    百分比/flex 份额）新旧路径逐像素 diff=0；
  - 所有跨组件后置视觉修改有归属与改法；所有状态源有落点；
  - 原型证明 Slot 对布局/命中/记录/裁剪/滚动透明且成本可接受。
  - 若原型证明透明 Slot 无法覆盖某语义，先改契约再进入 T3，不带着例外开工。

### T3 Slot 运行时与作用域资源

- 范围：`wg/ui` Slot 运行时、`BuildContext.Build`/状态绑定、RootSlot、
  Container 帧首脏 Slot 队列、作用域资源清理/重绑、浮层 Slot 宿主改造。
- 验收：
  - 子组件 `MarkDirty`：父/根 Build 次数不增，仅目标 Slot 重建，Slot 外
    节点身份与缓存保持；同帧多脏合批、嵌套去重；
  - RootSlot 仅根 state/主题/视口变化触发；子交互不置 RootSlot 脏；
  - 文本/焦点/键盘/IME/AfterLayout/Ticker/Anim/overlay 锚点/动态列表
    在局部重建后行为不变；1000 次重建无泄漏/残留 handler。

### T4 全组件与示例迁移、特例收敛

- 范围：`wg/widgets/**` 组合迁 `ctx.Build`；跨组件后置装饰改 props/Slot；
  全部浮层内容 Slot 化；示例根壳与状态迁移；删除特例通道。
- 验收：
  - 全量单测与 110 浅色 + 15 暗色真窗审计 failed=0；
  - 全组件高频交互（hover/click/输入/选择/展开/滚动/菜单/弹窗/动画/
    画布图表）根 Build 次数不变、无整屏 Invalidate、像素不变；
  - `onHoverVisual` 等运行时特例清理完成，无双轨开关残留。

### T5 诊断、探针与文档

- 注册基座探针并覆盖全部改动路径（`wg/gate.probes.json`）；更新架构文档、
  对齐卡、coverage-audit；记录前后 Build/Damage/Layout 数值；现有
  drawer/cascader/calendar/button/table/dropdown 等 §6A 探针不超阈值。

### T6 收敛与全量门禁

- 每个批次独立回归，最终完整执行 `wg-gate run --timeout=20m`
  （build/vet/checkdeps/test/diag 全矩阵/110 浅色+15 暗色审计/§6A/交叉
  编译）；任何 FAIL/TIMEOUT 根修后重跑全量；全绿 `task close` 后停在
  提交授权，不主动 push。

---

## 4. 主要风险与防护

1. **Slot 影响布局语义**：Slot 必须严格透传约束/尺寸；T2 先做布局 A/B
   原型并覆盖表，不通过不迁移组件。
2. **父级后置装饰被无意保留/丢失**：T2 清单逐条归属；跨 Slot 视觉修改
   清零；布局装饰留在 Slot。
3. **局部清理漏项**：焦点/输入/钩子/Ticker/IME/锚点按 Slot 作用域统一
   登记回收；故意卸载/重建测试 + 泄漏科目。
4. **伤害漏算残影**：所有变更走旧/新子树 PaintBounds 统一抓拍；D9 矩阵
   每行像素级测试（底色对比无残影、新内容完整、分数坐标/高 DPI）。
5. **缓存误复用**：节点签名/key/内容身份保持；缓存命中与逐帧比较测试。
6. **浮层 raw Build 漏迁**：T2/T4 建立浮层组件清单逐项核销。
7. **迁移面大**：按 T1→T6 分批，基础控件→表单输入→数据展示→浮层复杂
   组合，每批独立回归，禁大爆炸切换。

---

## 5. 完成定义

- 普通子组件状态变化只重建对应 Slot，不触发父/根 Build；
- 场景结构/布局/绘制变化产出局部伤害，`needLayout`/结构变化不再整屏
  `InvalidateAll`（仅 D0 白名单全局事件除外）；
- 浮层、滚动、图形、滤镜、动画、文字、输入全部纳入 D9 矩阵且通过；
- 特例局部通道删除，无双轨开关；
- 全部单测、110/110 浅色审计、15/15 暗色审计、全部 §6A 探针 PASS；
- 文档/台账/诊断数据同步，任务 CLOSED，等待提交授权（不主动 push）。
