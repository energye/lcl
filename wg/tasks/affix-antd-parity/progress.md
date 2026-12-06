# Affix antd 对齐 · 进度记录

## 2026-12-06 · T0 规格冻结与现状基线

### 基线结果

- `go test ./wg/widgets -run TestAffix -count=1 -v`
  - `TestAffixOffsetBottom` PASS（0.03s）；现有 Affix 单测仅此 1 条。
- `go run ./wg/examples/affix --audit`
  - EXIT=0，`pages=1 elements=4 failed=0`；spec 共 5 用例。
  - 用例断言的是“InfoBg 底 + 主色边框 + 已固定角标”，即错误视觉被审计固化（E6）。
- 生产代码零改动；本任务仅新增计划/矩阵/进度。

### 决策冻结（与 plan.md D1–D13 一致）

- D1 target = 最近 `Scroll` 祖先；非祖先 target 不支持（文档标注）。
- D2 固定层 = `Scroll` 根 Stack 的兄弟层；内容之上、BandPopup 之下；不开新 Band。
- D3 触发公式照抄官方 `getFixedTop/getFixedBottom`（占位相对视口）。
- D4 几何 = 占位实测宽 + 内容自然高；x 取进入固定时刻占位 x（官方无 left，水平不跟随）。
- D5 未固定走文档流；固定时内容进固定层、原位返回等高占位；切换由状态重建完成。
- D6 `OnAffixChange` 翻转一次；`Affixed()` 随时可查。
- D7 每帧布局落定结算；滚轮/拖条/`SetScrollOffset` 均经 RequestFrame 触发；
  resize/重排由同一钩子覆盖（替代 ResizeObserver）。
- D8 blit 后按固定项包围盒并集重画；旧/新位置进伤害；像素 oracle 拒绝拖影。
- D9 视觉原样（无底色/边框/角标）。
- D10 不做 window 级事件监听；无 Scroll 祖先即惰性。
- D11 破坏性 API 调整：删注入通道与 Width/Height；Offset* 改 `*float32`。
- D12 子内容必须自适应；禁止子元素绝对定位。
- D13 结算 O(固定项)/帧；无 Affix 的纯滚动 blit 零回退；100 实例进 §6A。

### 引擎能力盘点（T4 依据）

- `widgets.Scroll`：单轴 = `Stack[KindScroll, Scrollbar]`；Both = 横向视口套纵向视口
  （两条嵌套 scroll），滚动条为 Stack 兄弟且 `SetScrollBar(true)`。
- `scene.Node.SetScrollOffset`：只重摆滚动内容（`placeScroll`），不整树重排；
  滚动条走 paint-only。
- `scene.Node.SetStackPositionPaint`：更新 position/offset + `recordMoveDamage`，
  只标绘制脏；命中随 offset 更新 → 固定项落位原语。
- `scene.Node.SetVisible`：不可见不画不命中、仍占布局空间 → 固定/占位切换可用。
- `scene.Node.PaintBoundsInRoot`：Bounds + 阴影外扩 → blit 后重画矩形来源。
- `scene.PureScrollDelta`：滚动条子树（`underScrollBar`）豁免“其它脏源”；
  `ScrollBarDirtyRect` 收集条带自身脏 → 固定层需同款豁免 + 新增“固定层矩形”重画通道。

### T4 需新增/验证的引擎能力（本次盘点新增结论）

1. 固定层标记 + `underScrollFixed` 豁免：纯滚动帧不因固定层静态判脏。
2. blit 后固定项矩形无条件重画（blit 会搬走固定像素，不能只依赖自身脏）。
3. 固定项旧/新位置伤害（`recordMoveDamage` 已有，补固定切换用例）。
4. 固定层命中优先于滚动内容、滚动条仍最上（命中顺序测试）。
5. `SetVisible`/`SetStackPositionPaint`/`PaintBoundsInRoot` 目前无直接单测，
   T1/T4 补最小回归。

### 下一步

- T1：实现 `BuildContext.AfterLayout` 与 `BuildContext.Scroll` 作用域契约（含 RED）。

## 2026-12-06 · T1 引擎契约：布局落定钩子 + Scroll 作用域

### 实现

- `wg/ui/scroll_scope.go`（新增）：`ScrollScope` 接口 + `FixedItem`
  （Placeholder/Content/OffsetTop/OffsetBottom/Affixed/OnChange）。
- `wg/ui/widget.go`：`BuildContext.AfterLayout(owner, fn)`（fn=nil 注销）、
  `BuildContext.Scroll`（最近滚动作用域）。
- `wg/container.go`：
  - `layoutHooks`（owner → fn）+ `afterLayout/clearLayoutHooks/runLayoutHooks`；
  - `FrameOnce` 布局段后、伤害计算前每帧执行（纯滚动帧也执行）；
  - 重建前清空（未重登即失效）；`Mount`/`MountWidget` 换树时清空。
- `wg/widgets/scroll_scope.go`（新增）：`scrollScope.RegisterFixed` 收集到
  `Scroll.fixedItems`；`buildScopedChild` 安装/恢复作用域（defer），每轮
  Build 重置登记。
- `Scroll.Build` 与 `buildBoth` 改用 `buildScopedChild`（Both 双轴同样生效）。

### RED → GREEN

- RED：新契约用例编译失败（`ctx.AfterLayout`/`ctx.Scroll`/`ui.FixedItem`/
  `Scroll.fixedItems` 未定义），证明契约缺口。
- GREEN：
  - `TestAfterLayoutHookRunsAfterLayoutOncePerFrame`（布局后、每帧一次，
    钩子读到盒高 30 而非布局前 0）；
  - `TestAfterLayoutOwnerOverwrite`（同 owner 最后登记生效）；
  - `TestAfterLayoutDropsStaleAfterRebuild`（重建未重登即清除）；
  - `TestAfterLayoutClearedOnUnmount`（卸载不再回调）；
  - `TestScrollScopeNearestWinsAndRestores`（Vertical/Both 两形态：内层覆盖、
    兄弟回到外层、Build 结束恢复 nil、登记归属正确）；
  - `TestScrollScopeNoneWithoutAncestor`（无 Scroll 祖先 = nil，Affix 惰性依据）。

### 验收命令

```bash
go test ./wg ./wg/widgets -run 'TestAfterLayout|TestScrollScope' -count=1   # PASS
CGO_ENABLED=1 go test -race ./wg ./wg/widgets -run 'TestAfterLayout|TestScrollScope' -count=1  # PASS
go vet ./wg/... && go test -count=1 ./wg/...   # 全绿（含 examples/gates 272s）
gofmt -l <本轮文件>   # 无输出
```

### 备注

- 按计划把“Scroll 登记自身结算钩子 + 固定层”留在 T2；T1 只交付契约与
  生命周期（`fixedItems` 已可收集，尚无消费者）。
- 钩子执行采用“快照后锁外调用”，回调可标脏/请求帧；不得阻塞。
- 下一步：T2 Scroll 固定层与结算。

## 2026-12-06 · T2 Scroll 视口固定层与结算

### 实现

- `Scroll` 结构新增 `fixedLayer`（固定项绘制层，树序 = 内容 → 固定层 → 滚动条）
  与 `fixedX/fixedPos`（跨重建以 `FixedItem.Key` 绑定：进入固定时的水平锚点、
  上次落位；落位不变不重复搬移，保住纯滚动 blit）。
- 单轴与 Both 两形态都装配固定层；无滚动条但存在固定项时也走 Stack 形态。
- `wg/widgets/scroll_fixed.go`：
  - `buildFixedLayer`：内容节点 `SetPositionKeepSize + SetStackPosition(0,0) +
    SetVisible(false)` 后入层（**定位标记必须先于布局**，否则按非定位子节点
    被 0 尺寸约束压成 0——本轮实测坑）；
  - `settleFixed`（布局落定钩子，每帧）：
    - 官方公式：顶部 `占位视口顶 < 视口顶+offsetTop`；底部
      `占位视口底 > 视口底-offsetBottom`；
    - 双 nil → 顶部 0；单 offsetBottom → 顶部不判定；顶部优先；
    - 翻转仅 `OnChange` 一次；固定项 paint-only 落位（垂直滚动无布局脏）；
    - 未固定隐藏固定内容；水平锚点在进入固定时冻结（官方 fixed 无 left）。
  - `scrollViewport`：Both 取外层横向视口（可见区域），单轴取自身。
  - `registerLayoutHook`：Build 期登记 `AfterLayout`；重建自动重登记。

### RED → GREEN

- RED：6 组用例运行时失败（初始未固定、吸底 y=0 等）——结算尚不存在。
- GREEN（`wg/widgets/scroll_fixed_test.go`）：
  - 顶部阈值边界（等于不触发 / 越过触发 / 滚动中 y 不漂移 / 回滚还原）；
  - 底部吸底边界（占位底跨越视口底-offsetBottom / 滚过还原）；
  - 默认语义（双 nil 顶部 0、单 bottom 顶部关闭、双设顶部优先）；
  - 嵌套 Scroll（内层视口结算；外层滚动整体跟随）；
  - 占位与兄弟位置在固定/还原前后不变；
  - 视口 resize 后重新结算（替代 ResizeObserver）。

### 验收命令

```bash
go test ./wg/widgets -run 'TestScrollFixed' -count=1            # 6/6 PASS
CGO_ENABLED=1 go test -race ./wg/widgets -run 'TestScrollFixed|TestScrollScope|TestAfterLayout' -count=1  # PASS
go vet ./wg/... && go test -count=1 ./wg ./wg/ui ./wg/scene ./wg/widgets  # 全绿
go run ./wg/examples/scroll --audit   # pages=6 failed=0
go run ./wg/examples/affix --audit    # pages=1 failed=0（旧 Affix 行为未变）
```

### 留给后续轮

- T4：固定项与纯滚动 blit 的集成（当前滚动帧会搬移固定像素 → 拖影），
  固定层“纯滚动豁免”标记、blit 后固定矩形重画、旧/新位置伤害、命中层级；
- T3：Affix 组件按本契约重写（结构切换、指针阈值、占位尺寸）；
- 水平锚点冻结已有实现与 `Key` 契约，像素/几何专项用例放 T4/T5。

## 2026-12-06 · T3 Affix 重写（真实固钉）

### 实现

- `wg/widgets/affix.go` 重写：
  - API 对齐官方：`OffsetTop/OffsetBottom *float32`（undefined 语义）、
    `OnAffixChange`、`Affixed()`；删除 `ScrollOffset/BottomOffset/Width/Height`。
  - 状态机：未固定=子内容流内绘制 + 登记“激活监听”（Content=nil）；
    固定=内容交给 Scroll 固定层、流内返回等高占位；
    无 Scroll 祖先=惰性（并复位残留固定态）。
  - 流内实测尺寸经 AfterLayout 记录（lastW/lastH）；固定帧按流内宽锁宽
    排版（同宽换行一致），等高占位；布局后尺寸回写占位（字体/重排矫正）。
  - 结构切换由翻转回调 `MarkDirty` 触发下一帧重建（与 antd state 渲染同拍）。
- `wg/widgets/scroll_fixed.go` 修复重建落位：新内容节点必须使 `fixedPos`
  “落位备忘”失效（否则新节点沿用旧位置、停在 0,0）——由
  `TestAffixRebuildKeepsState` RED 暴露；只保留水平锚点 `fixedX`。
- 示例 `wg/examples/affix` 最小适配（真实页面滚动、offset ±10、状态文案），
  spec 暂为安全用例（真实固定几何断言留给 T6 重写）。

### RED → GREEN

- RED：固定态无关重建后落位 50 → 0（落位备忘跨节点误命中）。
- GREEN（`wg/widgets/affix_test.go`）：
  - 流内→固定→滚动保持→回滚还原，回调 `[true,false]` 一次；
  - 双 nil/单 bottom/双设顶部优先（指针语义端到端）；
  - 无 Scroll 祖先惰性；
  - 固定态重建：状态/回调/落位保持不变；
  - 子控件值 + **焦点**跨固定与还原保持（实测 Input 焦点三次全真）。

### 验收命令

```bash
go build ./wg/... && go test ./wg/widgets -run 'TestAffix|TestScrollFixed' -count=1  # PASS
CGO_ENABLED=1 go test -race ./wg/widgets -run 'TestAffix|TestScrollFixed' -count=1   # PASS
go vet ./wg/... && go test -count=1 ./wg/...   # 全绿（含 gates）
go run ./wg/examples/affix --audit      # pages=15 failed=0（3 安全用例，T6 重写）
go run ./wg/examples/affix --selfcheck  # ok
```

### 留给后续轮

- T4：滚动 blit 拖影/固定矩形重画/旧新伤害/命中层级 + 像素 oracle；
- T5：视觉像素与 DPI/主题验证；
- T6：audit 真滚动几何断言、target/debug demo、offset 默认/吸底演示补全；
- 决策偏差记录：无 Scroll 祖先时惰性（官方 window 恒存在）；祖先消失时
  静默复位固定态（不补发 false 回调）。

## 2026-12-06 · T3 补记：真窗“看不到固定元素”根因与修复

### 现象

用户真窗运行 affix 示例：滚动后没有任何固定元素出现在可视区域。
此前 T3 的“通过”来自组件级与直挂 Scroll 的几何用例，未覆盖示例真实组合。

### 根因（两处）

1. **doc 页面组合缺口**：`doc/page.go` 先构建正文 col（Demo Build 在此执行），
   再交给页面 Scroll 的 `buildScopedChild`——Demo 内 Affix Build 时
   `ctx.Scroll == nil`，整页惰性。RED：`TestPageDemoBuildHasScrollScope`
   （ctx.Scroll=nil）。
   修复：正文延迟到 `pane.Child` 的 Build 闭包内构建（`buildContent`），
   页面滚轮/嵌套滚动容器的作用域覆盖全部 Demo。
2. **固定层首帧落位偏移**：新建固定层首帧尺寸 0，`BoundsInRoot` 返回空矩形
   使层原点算成 (0,0)，落位多出祖先 padding（示例为 24px，一帧后自纠）。
   修复：层原点改用 `AbsOrigin`（与尺寸无关），首帧即正确。

### 回归

- `wg/examples/doc/page_scope_test.go`（新增）：
  - Demo Build 必须拿到 `ctx.Scroll`，Affix 在 doc 组合中生效；
  - 真实滚轮滚动页面后，固定内容 y == 页面滚动视口顶 + offsetTop，且继续
    滚动不漂移（数值几何断言，非“看起来像”）。
- Affix/ScrollFixed 既有用例全绿；示例 `--audit` failed=0。

### 教训（已按反馈纪律修正）

- 组件级/直挂用例不能替代示例真实组合路径；涉及 Build 上下文能力（滚动
  作用域、投递、焦点）的组件必须在 doc 页面真实组合里留集成回归。
- 对“是否在视口内”的判定只认布局后的几何数值 + 真实输入路径，不用推断。

## 2026-12-06 · T4（功能先行版）：命中/层级/滚轮功能

> 用户决定：先完成功能，blit/像素类问题集中到最后修复轮；问题登记见
> `wg/tasks/affix-antd-parity/issues.md`。

### 实现

- 无需新增生产代码：固定层树序（内容 → 固定层 → 滚动条）已提供命中与
  z 优先级；滚轮事件沿命中路径冒泡到 Scroll 根 Stack 的滚轮处理器。
- 新增功能用例 `wg/widgets/affix_hit_test.go`：
  - `TestAffixFixedContentHitAndZ`：未固定基线点击 under 命中；固定后
    同一区域点击必须命中固定内容（固定层在内容之上），under 不误触；
  - `TestAffixWheelOverFixedScrolls`：指针停在固定内容上滚轮仍滚动视口。

### 延后到统一修复轮（issues.md）

- OPEN-AFFIX-BLIT-SMEAR：滚动 blit 搬移固定层像素（拖影）；
- OPEN-AFFIX-BLIT-EXEMPT：纯滚动豁免 + blit 后固定矩形重画；
- OPEN-AFFIX-DAMAGE-MOVE：翻转/重建/水平锚点变化的旧新伤害像素用例；
- OPEN-AFFIX-DPI-MATRIX：DPI 像素矩阵；
- OPEN-AFFIX-SPEC-REAL：T6 真实固定几何 audit 断言。

### 验收命令

```bash
go test ./wg/widgets -run 'TestAffix|TestScrollFixed' -count=1   # PASS
go test ./wg/examples/doc -run 'TestPage' -count=1               # PASS
```

下一步：T5（视觉像素验证可并入修复轮）与 T6（示例/spec 真实断言）。

## 2026-12-06 · T5 视觉外观对齐

### 实现

- 生产代码零新增：T3 重写已去除 InfoBg/边框/角标/200×48 包装；T5 用像素
  证据锁定“固定前后外观不变、无包裹装饰、几何取实测”。
- 新增 `wg/widgets/affix_visual_test.go`：
  - `TestAffixFixedPixelMatchesFlow`（light / light-disabled / dark 三组）：
    固定内容与“同主题同状态的流内同位置渲染”逐像素一致（0 diff），
    bounds 宽高与落位 y 一致；区域内非背景像素数 >20（防空图假通过）。
  - `TestAffixFixedPaintsAboveContent`：固定落位下方垫纯红，固定内容中心
    像素与流内渲染一致、内圈 0 diff（覆盖正常）；仅四角圆角混合像素允许
    差异（下方垫底与克隆背景不同，物理上必然不同）。

### 延后（issues.md）

- OPEN-AFFIX-DPI-MATRIX：DPI 100/125/150 像素矩阵（与 blit 修复同轮）。

### 验收命令

```bash
go test ./wg/widgets -run 'TestAffixFixedPixelMatchesFlow|TestAffixFixedPaintsAboveContent' -count=1  # PASS
go test ./wg/widgets -run 'TestAffix' -count=1   # PASS
```

下一步：T6 示例/spec 真实固定几何断言（target/debug demo 同轮）。

## 2026-12-06 · T6 示例与 spec（真实固定几何断言）

### 实现

- `wg/examples/affix` 重写为两个 demo：
  - **基本**：长页 + Affix top（offsetTop=100）+ Affix bottom（offsetBottom=100），
    内容块固定高 24px（几何断言稳定），状态文案 + 阈值 ±10 按钮；
  - **滚动容器**：内层 `Scroll{280×120}` + 800px 内容（antd target 形态），
    按钮真实驱动 `innerScroll.Offset`（300/400/回顶）+ “容器高 +40” resize。
- `wg/examples/internal/audit/spec.go` 新增垂直锚定断言：
  - `yAnchor`（target 顶 = ref 顶 + yDelta）、`yBottomAnchor`（target 顶 =
    ref 底 - yDelta），默认容差 1px（可被 tol 覆盖）。
- spec 重写为 9 个真实用例（按序累积状态）：
  1. 初始：bottom 吸底 `yBottomAnchor(scroll-both, 124)` Δ0 + top 未固定；
  2. 页面真实滚轮 -20 档（Δ960）：top `yAnchor(scroll-both, 100)` 实测
     124 = 24+100 Δ0；scroll Δ960；
  3. 再滚 -2 档（Δ96）：落位仍 124（不漂移）；
  4. 滚回顶部：状态还原未固定；
  5. 容器初始未固定；
  6. 容器滚到 300：`yAnchor(affix-inner-scroll, 10)` 实测 978 = 968+10 Δ0；
  7. 继续 400：落位仍 978（不漂移）；
  8. 容器回顶：还原；
  9. 容器高 120→160：`heightBetween 160` + 仍钉在顶 +10。

### 验收命令

```bash
go run ./wg/examples/affix --audit      # pages=17 elements=7 failed=0
go run ./wg/examples/affix --selfcheck  # ok（demos=2 apiRows=5）
go vet ./wg/... && go test -count=1 ./wg/...   # 进行中/待记录
```

### 备注

- audit 的 `clickPointIntoView` 会为屏外目标自动滚页面；断言全部用
  “相对 ref 的几何”（yAnchor/yBottomAnchor），不依赖页面绝对滚动量。
- blit 拖影等仍按 issues.md 留统一修复轮。

## 2026-12-06 · T7 文档与台账同步

### 文档

- `docs/wg-engine/antd-parity.md`：两处 Affix 行改为「**对齐**」并重写：
  真实固定层+占位、官方触发公式/指针 undefined 语义、target=最近 Scroll
  （页面/容器）、每帧重测、yAnchor 审计证据；差异如实标注（无 OS window
  事件 / 非祖先 target / 水平 left 不跟随）。
- `docs/wg-engine/coverage-audit.md`：已对齐 26→27（加入 Affix），部分
  36→35（移除 Affix 与旧 OffsetBottom 批次叙述）。
- `docs/wg-engine/alignment-cards/affix-offset-bottom.md`：按新语义整卡
  重写（API 直译、公式、示例/审计数值、测试、差异）。
- `docs/wg-engine/alignment-cards/affix-fixed-layer.md`（新增）：引擎
  固定层契约（作用域/登记/AfterLayout/结算/命中/像素/blit 待办/回归入口）。
- `wg/examples/README.md`：Affix 行更新为真实固定层+target 描述。

### 一致性核对

- demo 卡标题（基本/滚动容器）= spec sections；apiRows=5；spec 9 用例。
- `--audit` pages=17 failed=0；selfcheck demos=2 apiRows=5。
- `git diff --check`：无空白错误（仅存量 CRLF 提示）。

### 下一步

- 统一修复轮：issues.md 的 blit 拖影/豁免/伤害/DPI（含 §6A 探针与
  像素 oracle），随后 T8/T9 全量门禁收口。

## 2026-12-06 · 统一修复轮（issues.md 清零）

### 实现

- `wg/scene/node.go`：
  - 新增 `scrollFixed` 标记（`SetScrollFixed/IsScrollFixed`）、
    `underScrollFixed()`；`PureScrollDelta` 的 layoutDirty/selfDirty 豁免
    扩展到固定层子树（对齐 scrollBar 契约）。
  - 新增 `ScrollFixedRect()`：固定层**可见内容**的 `PaintBoundsInRoot`
    并集 + 各节点 `damageRects`（旧/新位置）；层根视口尺寸不参与（否则
    整视口失效、blit 收益归零）。
- `wg/widgets/scroll_fixed.go`：固定层根 `SetScrollFixed(true)`。
- `wg/container.go` 纯滚动 blit 段：固定层两处重画——
  ① 原位（固定矩形 ∩ 视口）；② **blit 落点区**（矩形按 -delta 平移，
  清掉被搬过去的旧像素，含 Both 横轴）。二者都走 `damageBleed`。

### RED → GREEN

- RED：开/关 blit 第 10 帧（固定后继续滚动）差异 24875 字节，
  bbox=(0,10)-(149,37)——固定内容被搬到的落点区残留。
- 首版只补原位重画：差异降到 12468 字节（落点区仍在）；补落点区后清零。

### 回归

- `wg/affix_blit_test.go`：
  - 纵向 16 下/16 上（跨阈值固定→继续滚动→还原），Scale 1/1.25/1.5
    开/关 blit 全帧逐字节一致；Scale=1 断言出现 blit 小伤害帧（防退化为
    全量重画对比）。
  - Both 双轴：固定后横向前后滚动 8+8 档，全帧逐字节一致。
- `wg/scene/scroll_fixed_test.go`：固定层内部脏不拒绝纯滚动；
  移动旧/新位置都进重画并集；层根视口尺寸不混入。
- audits：affix pages=17 failed=0；scroll pages=6 failed=0；
  textarea pages=9 failed=0。
- 全量：`go vet ./wg/...` + `go test -count=1 ./wg/...` 全绿（含 gates）。

### issues.md

- BLIT-SMEAR / BLIT-EXEMPT / DAMAGE-MOVE / DPI-MATRIX 全部关闭，无 OPEN 项。

### 下一步

- T8 §6A 性能探针（100 实例滚动帧预算/blit 收益）→ T9 全量门禁收口。

## 2026-12-06 · T8 §6A 性能与压力

### 探针

- `wg/internal/gate/probes/affix_test.go`（build tag gateprobe）
  `TestProbeAffix100`：满屏 1900×1000，100 个 Affix（40px 间隔 + 页尾 1200），
  真实滚轮滚到底（100 个全部钉住）→ 退一档避开阈值边界 → 60 帧双向往返。
- 注册：`wg-gate probe new --id affix-perf-100`（任务 affix-antd-parity），
  命令 `go test -tags gateprobe ./wg/internal/gate/probes -run ^TestProbeAffix100$`。

### 实测（本机）

- mount+首帧（100 实例）：**5.1ms**（阈值 250ms）；
- 稳态滚动 P95：**2.2–3.0ms**（阈值 16ms）；
- 固定态最小伤害面积 154353 / 视口 1495200（≈10%）→ **blit 仍生效**，
  固定层按矩形补画而非整视口重绘；
- 稳态期固定翻转次数 = 0（探针断言，防阈值边界抖动打断 blit）。

### 备注

- 探针窗口刻意避开阈值边界（第 96 个实例在底部-600 处恰在边界，往返
  会合法翻转并打断 blit）——探针注释已固化，避免误判性能回归。

### 下一步

- T9：全量门禁（build/vet/checkdeps/test、diag 矩阵、110 窗审计、四目标
  交叉编译、diff 检查）→ task verify/close。

## 2026-12-06 · T9 全量门禁收口

- `go build ./wg/...` / `go vet ./wg/...` / `go run ./wg/internal/checkdeps`
  全部通过（C17 单向依赖无违规）。
- `wg-gate task verify --id affix-antd-parity`：探针 `affix-perf-100` PASS，
  VERIFIED tree=`7f2d6314`。
- `wg-gate run`：**PASS tree=fd774a2b，audits=110/110**
  （含 diag 全矩阵、§6A 探针、四目标交叉编译、全量 go test）。
- `wg-gate task close`：CLOSED；重新暂存任务证据后
  `check --tree da1acd25` **PASS**（仅任务证据漂移）。
- 文档（根仓库）：antd-parity 两处 Affix=对齐、coverage-audit 27/35、
  对齐卡两篇、examples/README；spec/demo/API 一致性已核。

状态：**commit-ready（lcl 32 文件 + 根仓库文档 5 文件），等待提交授权。**