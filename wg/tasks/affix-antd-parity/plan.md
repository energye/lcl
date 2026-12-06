# Affix antd 对齐（真实固钉）· 组件开发计划

> 状态：NEW（人工对比已出 10 项差异，尚未动代码）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/affix.go`
>
> 关联：`wg/widgets/basic.go`（Scroll）、`wg/ui/widget.go`、
> `wg/container.go`、`wg/scene/node.go`、`wg/examples/affix/`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/alignment-cards/affix-*.md`
>
> 基准：**antd 5.29.3** `components/affix/index.tsx` / `utils.ts` /
> `style/index.ts` 与官方 demo（basic / on-change / target / debug）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/affix.go`（现状：语义视觉，无真实 fixed）；
3. `wg/widgets/basic.go` 的 `Scroll`（KindScroll + Stack(view, bar)）；
4. `wg/container.go` `FrameOnce`（布局段、`ov.Relayout`、滚动 blit 段）；
5. `wg/scene/node.go`（`SetStackPositionPaint`、`SetVisible`、`SetPositionKeepSize`、
   `SetScrollOffset`/`placeScroll`）；
6. `wg/examples/affix/{main.go,spec.json}`；
7. `docs/wg-engine/antd-parity.md` Affix 行、`alignment-cards/affix-offset-bottom.md`。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 目标容器**：`target` 落地为“最近的 `Scroll` 祖先”。官方 target demo 的
  Affix 就在滚动容器内，嵌套 `Scroll` 即等价；非祖先 target、`ConfigProvider`
  target 不支持（文档如实标注）。
- **D2 固定层位置**：固定内容绘制在 `Scroll` 自己的“视口固定层”（`Scroll` 根
  Stack 的兄弟层），在滚动内容之上、`BandPopup` 浮层之下；不引入新 Band。
- **D3 触发公式**（照抄官方 `getFixedTop/getFixedBottom`）：
  - 顶部：`占位视口顶 < 视口顶 + offsetTop` → 固定；
  - 底部：`占位视口底 > 视口底 - offsetBottom` → 固定；
  - `offsetTop/offsetBottom` 都是可选值（`*float32`）；都未设时顶部按 `0` 判定；
    只设 `offsetBottom` 时顶部不判定（官方 `internalOffsetTop` 语义）；
  - 顶部优先，未命中再看底部。
- **D4 固定几何**：宽 = 占位实测宽、高 = 内容自然高、x = 进入固定时刻的占位 x
  （官方 fixed 无 `left` → 水平滚动不跟随，是官方 FAQ 已知现状，不自行“修正”）；
  顶部 y = 视口顶 + offsetTop；底部 y = 视口底 - offsetBottom - 高。
- **D5 结构**：未固定 = 子内容在文档流正常绘制；固定 = 子内容移入固定层、原位
  返回等高占位节点（与官方 placeholder 结构等价）。切换由状态重建完成，不做同
  帧挪用。
- **D6 回调**：`OnAffixChange(bool)` 只在翻转时调用一次；`Affixed()` 随时可查。
- **D7 更新时机**：布局落定钩子每帧结算（不依赖父级重建）；滚轮/拖条/
  `SetScrollOffset` 走现有 RequestFrame 即触发结算；resize/重排由同钩子覆盖，
  替代官方 ResizeObserver。
- **D8 blit 契约**：固定项是滚动视口内的“免搬移区”。纯滚动 blit 后必须按固定项
  `PaintBoundsInRoot` 并集重画，且旧/新位置都进伤害；像素 oracle 拒绝拖影/残影。
- **D9 视觉**：完全无包裹装饰（无底色/边框/角标）；固定前后子元素外观不变，
  固定时浮起覆盖内容（z 在内容之上）。
- **D10 不做 window 监听**：wg 窗口没有 OS 级内容滚动，页面滚动就是 `Scroll`；
  无 `Scroll` 祖先时 Affix 惰性（文档标注），不伪造 window 事件。
- **D11 API 变更**（破坏性，仅示例在用）：删除 `ScrollOffset`/`BottomOffset`/
  `Width`/`Height`；`OffsetTop`/`OffsetBottom` 改 `*float32`；示例、单测、spec
  同步重写。
- **D12 子元素约束**：子内容必须是自适应组件（不能依赖固定外层宽高）；官方
  “Affix 内不要绝对定位”的说明保留在文档。
- **D13 性能**：结算 O(固定项数)/帧；无 Affix 的纯滚动帧 blit 行为零回退；
  100 实例滚动帧预算按 §6A 把关。

### 差异 → 任务映射

| # | 差异 | 任务 |
|---|---|---|
| 1 | 无真实 fixed/占位 | T2/T3 |
| 2 | 触发公式不是官方语义 | T2 |
| 3 | offsetTop 默认/单 offsetBottom 语义错 | T2/T3 |
| 4 | 依赖父级重建、无测量更新 | T1/T2 |
| 5 | target 容器缺失 | T1/T2（祖先 Scroll 等价） |
| 6 | 固定态自创底色/边框/角标 | T5 |
| 7 | 包装 200×48 非实测尺寸 | T5 |
| 8 | 示例用按钮假滚动 | T6 |
| 9 | onChange 示例不可见 | T6 |
| 10 | spec/台账固化错视觉、状态标「对齐」 | T0/T6/T7 |

### 工程约束

- 先 RED 后实现；每轮结束跑聚焦回归，T9 跑全量门禁。
- 禁止“示例假滚动”式验收；滚动必须是真 `widgets.Scroll` 状态。
- 不加新定时器；不引入第三方依赖；不改无关组件。
- 验收优先数值/几何证据，不以截图作判定（像素 oracle 除外）。
- 每轮把结果追加到 `wg/tasks/affix-antd-parity/progress.md`（T0 建）。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | `progress.md`、`coverage-matrix.md`；parity 改「部分」 |
| T1 | P0 | 引擎契约：布局落定钩子 + Scroll 作用域 | T0 | `wg/ui/widget.go`、`wg/container.go`、契约测试 |
| T2 | P0 | Scroll 视口固定层与结算 | T1 | `wg/widgets/basic.go`、`scroll_fixed_test.go` |
| T3 | P0 | Affix 重写（真实固钉） | T2 | `wg/widgets/affix.go`、`affix_test.go` |
| T4 | P0 | blit/伤害/命中/层级集成 | T3 | `wg/scene`、`wg/container.go`、像素 oracle |
| T5 | P1 | 视觉外观对齐（去装饰/实测几何） | T3/T4 | 视觉像素测试 |
| T6 | P0 | 示例与 spec 重写（真滚动） | T3/T5 | `wg/examples/affix/` |
| T7 | P1 | 文档与台账同步 | T6 | parity、对齐卡、coverage、README |
| T8 | P1 | §6A 性能与压力 | T4 | 探针 + `gateprobe` 测试 |
| T9 | P0 | 全量门禁与任务收口 | 全部 | diag 矩阵、110 审计、四目标、task close |

建议一次会话做一个 Tn；T4/T5 可并做；T7/T8 依赖 T6 的最终示例。

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

**目标**：把本文件的 D1–D13 写进 `progress.md`，盘点现测与缺口，不写生产代码。

**步骤**

1. 跑现状基线：`go test ./wg/widgets -run TestAffix -count=1`、
   `go run ./wg/examples/affix --audit`，记录结果。
2. 建 `coverage-matrix.md`：功能/外观/示例/API 四域逐项标
   `已覆盖 / 部分 / 缺失 / N/A`，每项给理由与验证手段。
3. 把 `antd-parity.md` Affix 行改成「部分」，缺口栏写明“真实 fixed/占位、
   触发公式、target、视觉待 T1–T5”。
4. 确认 `Scroll` 双轴、`SetVisible`、`SetStackPositionPaint`、
   `PaintBoundsInRoot` 的现有语义与测试覆盖，列出 T4 需要补的引擎能力。

**验收**：矩阵无空白项；基线命令输出存档；生产代码零改动。

### T1 · 引擎契约：布局落定钩子 + Scroll 作用域

**目标**：给“固定项结算”提供两个通用原语，Affix 不再依赖宿主注入/父级重建。

**步骤**

1. `ui.BuildContext` 增加：
   - `AfterLayout func(owner any, fn func())`：布局落定后回调，按 owner 覆盖登记；
   - `Scroll ScrollScope`：最近滚动视口作用域（接口含视口节点查询与固定项注册）。
   把 `FixedItem`（占位节点、内容节点、上下阈值、状态回调）定义在 `ui`，
   避免 `ui → widgets` 环。
2. `Container` 保存 `layoutHooks map[any]func()`；`FrameOnce` 布局段后、伤害计算
   前执行全部钩子（每次布局/滚动帧都跑；重复登记覆盖旧值）。
3. `Scroll.Build` 在 `buildChild` 前后保存/恢复 `ctx.Scroll`（嵌套 Scroll 最近者
   生效），并登记自身的结算钩子。
4. 生命周期：卸载后钩子自检退出 + 容器在整树替换时清空；headless rig 无
   `AfterLayout` 时提供显式 `settleForTest` 通道，保证单测确定性。

**RED**：注册后不执行/执行两次、嵌套 Scroll 取错作用域、卸载后仍回调、
headless 钩子缺失导致结算丢失——四类用例先红。

**验收**：`go test ./wg/ui ./wg/widgets -count=1` 全绿；`-race` 覆盖钩子登记/
执行；无新定时器。

### T2 · Scroll 视口固定层与结算

**目标**：`Scroll` 承载固定层，按官方公式结算，不再需要宿主注入。

**步骤**

1. `Scroll` 根 Stack 变为 `[内容, 固定层, 滚动条]`；固定层尺寸 = 视口，绝对定位
   子项 `SetPositionKeepSize(true)`，初始空。
2. 固定项结算（每帧布局后）：
   - 用 `占位.BoundsInRoot()` 与 `视口.BoundsInRoot()` 套 D3 公式；
   - 命中顶部/底部 → 计算 D4 位置，`SetStackPositionPaint` 落位（paint-only，
     垂直滚动不产生布局脏）；
   - 翻转时调用 `FixedItem.OnChange` 一次；未固定项不进固定层。
3. 默认语义：双 nil → 顶部 0；单 `offsetBottom` → 顶部不判定；双设顶部优先。
4. 目标嵌套：内层 Scroll 的固定项由内层视口结算；外层滚动时固定项随 `Scroll`
   整体移动（等价官方 targetRect 跟随）。
5. resize/重排：钩子重新测量占位，更新固定项宽高与位置。
6. 未固定项的激活监听：Affix 未固定时也登记“占位 + 阈值 + 回调”，内容节点为空，
   结算只做判定不占固定层。

**RED**：阈值边界（等于/跨过）、双 nil、单底部、双设优先级、嵌套作用域、
resize 重排、回滚还原、占位空间保持——先红后绿。

**验收**：`scroll_fixed_test.go` 全绿；几何断言用 `BoundsInRoot` 数值。

### T3 · Affix 重写（真实固钉）

**目标**：`Affix` 变成薄组件：官方 API + 状态机 + 占位/固定结构切换。

**步骤**

1. 新 API：`OffsetTop *float32`、`OffsetBottom *float32`、
   `OnAffixChange func(bool)`、`Affixed() bool`；删除注入字段与固定宽高。
2. 状态机：
   - 未固定：Build 返回子内容（正常流），同时向 `ctx.Scroll` 登记激活监听；
   - 固定：Build 返回等高占位（记录上次实测尺寸），子内容节点交给固定层；
   - 无 `Scroll` 祖先：只渲染子内容（惰性，文档标注）。
3. 固定切换时保持内容状态：子控件聚焦/输入态、hover 不因切换丢失（不可保持时
   在矩阵中如实登记并给出理由）。
4. `OnAffixChange` 只翻转调用一次；`Affixed()` 与回调一致。

**RED**：初始高滚动位置、上/下阈值、回滚、吸底、双阈值、重建保持、卸载、
无 Scroll 惰性、回调次数、占位尺寸与内容一致——逐条先红。

**验收**：`go test ./wg/widgets -run TestAffix -count=1` 全绿；示例真窗手测
（用户执行）。

### T4 · blit/伤害/命中/层级集成

**目标**：固定层与既有滚动 blit、伤害、命中、层缓存兼容。

**步骤**

1. `scene` 增加固定层标记（对齐 `SetScrollBar` 的“纯滚动豁免”语义）；
   `PureScrollDelta` 不因固定层自身静态而拒绝 blit。
2. blit 后按固定项 `PaintBoundsInRoot` 并集重画（含旧位置）；固定项移动时
   旧/新矩形都进伤害（`recordMoveDamage` 同款）。
3. 命中：固定项按 paint 位置参与命中，且优先于滚动内容；滚动条仍最上。
4. 层级：固定层在内容之上、浮层根之下（树序即 z，不开新 Band）。
5. 像素 oracle：滚动跨越阈值全序列（固定→滚动→回滚）逐帧对比整树重建 oracle，
   拒绝拖影/残影/文字重影；DPI 100%/125%/150% 各一组。

**RED**：先写“固定按钮在滚动帧被 blit 拖走”的像素用例（修复前 diff>0）。

**验收**：`go test ./wg ./wg/widgets -run 'TestAffix|TestScrollAffix' -count=1`
全绿；blit 预算探针不高于基线。

### T5 · 视觉外观对齐

**目标**：固定前后外观与官方一致。

**步骤**

1. 去掉 InfoBg 底、主色边框、“已固定”角标与 200×48 包装；固定项几何取实测。
2. 固定时仅“浮起”与覆盖：像素断言固定项区域内为子元素原样像素（与未固定
   帧同区域对比）。
3. 主题/DPI/禁用态：固定层内容沿用原组件绘制路径，不另着色。

**验收**：像素对比用例全绿；spec 中 `colorRatio InfoBg` / `affix-badge`
断言删除（T6 同步）。

### T6 · 示例与 spec 重写（真滚动）

**目标**：示例只演示官方真实形态，审计能证明固定发生。

**步骤**

1. 基本：页面（doc 的 `Scroll`）里上下两个 Affix；按钮把 `offsetTop/Bottom`
   +10（官方 basic 语义）；另加“滚到 300/回顶”按钮驱动**真实** `Scroll.Offset`
   （审计确定性），不再用假数字。
2. on-change：`OnAffixChange` 的状态文本真实渲染在页面上（替换只赋值不显示的
   `affixLog`）。
3. 滚动容器：内嵌 `Scroll{Height:100}` 内容 1000px，Affix 固定在该容器顶部。
4. spec 重写：
   - 固定前占位正常、兄弟位置不变；
   - 滚过阈值 → 固定项 `geometry` 顶 = 视口顶 + offsetTop，跨继续滚动保持不变；
   - 回滚 → 还原流内位置；
   - 吸底 → 视口底 - offsetBottom；
   - 容器场景 → 内层 `innerScroll` + 固定几何；
   - onChange 文本翻转一次；`overlay` 数量不受影响。
5. `--audit` 全绿；删除“模拟滚动后变色”的旧用例。

**验收**：`go run ./wg/examples/affix --audit` PASS；真窗手测由用户按官方 demo
逐项复验。

### T7 · 文档与台账同步

- `antd-parity.md` Affix 行改「对齐」并重写说明；
- 重写 `alignment-cards/affix-offset-bottom.md`（真实 fixed、祖先 Scroll 语义、
  与官方差异清单），新增 `affix-fixed-layer.md` 记录引擎契约；
- `coverage-audit.md` 补 Affix 条目；README 示例表描述更新；
- demo `What`/`API` 行同步（OffsetTop/OffsetBottom 指针、祖先 Scroll、惰性）。

**验收**：台账/卡片/API 行数/spec 用例数一致；`git diff --check` 干净。

### T8 · §6A 性能与压力

- 100 个 Affix 同屏滚动：结算 + 帧预算（P95 ≤ 16ms）；
- 固定态纯滚动 blit 使用率与无 Affix 基线对比（固定项区域重画后仍走 blit）；
- mount/首帧/稳态/失效重绘；探针注册到 `wg/gate.probes.json`（gateprobe 标签），
  临时探针验证后清理。

**验收**：全部阈值达标并记录数值；探针可重复执行。

### T9 · 全量门禁与任务收口

按 AGENTS.md 全量执行：`go build/vet/checkdeps/test ./wg/...`、`wg-diag` 全矩阵、
110 窗真窗审计、§6A、四目标交叉编译、`git diff --check`；
`wg-gate task verify → run → close`，等提交授权。

**验收**：audits=110/110、0 FAIL/TIMEOUT、文档台账同步、工作区差异复核完毕。

---

## 3. 引擎设计要点（实现契约）

```
Scroll.Build:
  prev := ctx.Scroll
  ctx.Scroll = s.scope           // 固定项注册入口（ui.ScrollScope）
  content := buildChild(ctx, s.Child)
  ctx.Scroll = prev
  root := Stack[content, s.fixedLayer, s.bars...]
  ctx.AfterLayout(s, s.settleFixed)
```

```
settleFixed（布局后，每帧）:
  vp := s.view.BoundsInRoot()
  for item in s.items:
    ph := item.placeholder.BoundsInRoot()
    if item.offsetTop != nil && ph.Min.Y < vp.Min.Y+*item.offsetTop:
        fixed at (vp.Min.Y+*offsetTop, x=item.anchorX(w 保持))
    else if item.offsetBottom != nil && ph.Max.Y > vp.Max.Y-*item.offsetBottom:
        fixed at (vp.Max.Y-*offsetBottom-ph.H(), x=item.anchorX)
    else: unfixed
    翻转 → item.onChange(fixed)
```

- 固定项位置用 `SetStackPositionPaint`（paint-only，命中随 offset 更新）；
- 固定层节点标记“纯滚动豁免”，blit 后按固定项包围盒并集重画；
- 固定项宽取占位实测宽、高取内容自然高；内容排版约束 = 占位宽 tight + 高自然；
- 结构切换（流内 ↔ 固定层）只在状态翻转后的重建帧发生，避免每帧搬树。

## 4. 明确不做 / 已知差异（写进文档）

1. 非祖先 `target`、`ConfigProvider` target：不支持（D1）。
2. window 级 scroll/resize/touch/pageshow/load 监听：wg 无 OS 滚动内容，
   等价能力 = `Scroll` 视口 + 布局钩子（D10）。
3. 水平滚动跟随：官方 fixed 无 left（FAQ 已知缺陷），我们同样不跟随（D4）。
4. `ref.updatePosition()`：wg 无命令式实例 ref，`SetScrollOffset`/重排已覆盖。
5. `style/className/rootClassName`、`prefixCls`：wg 无 CSS 类体系，不提供。
6. Affix 子元素绝对定位：官方禁止，wg 文档同样禁止（D12）。

## 5. 每轮命令与门禁

聚焦（按轮）：

```bash
go test ./wg/widgets -run 'TestAffix|TestScrollFixed' -count=1
go test ./wg ./wg/ui ./wg/scene -run 'Affix|Scroll' -count=1
go run ./wg/examples/affix --audit
```

收口（T9，全量）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 6. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 发现新差异按 `OPEN-*` 记录，确认后归入对应 T，不临时扩大当前轮；
- 用户真窗复验在 T3/T6 后各一次，按官方 demo 逐项操作。