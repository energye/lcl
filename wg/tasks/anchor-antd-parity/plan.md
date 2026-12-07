# Anchor antd 对齐（真实滚动/墨条/嵌套）· 组件开发计划

> 状态：NEW（2026-12-06 立项；官方 5.29.3 源码 + UMD 计算样式 oracle 已取数）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/anchor.go`
>
> 关联：`wg/ui/scroll_scope.go`、`wg/widgets/scroll_scope.go`、`wg/widgets/basic.go`、
> `wg/widgets/affix.go`、`wg/container.go`、`wg/examples/anchor/`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/alignment-cards/anchor.md`
>
> 基准：**antd 5.29.3** `components/anchor/{Anchor.tsx,AnchorLink.tsx,style/index.ts}`、
> `_util/scrollTo.ts`、`_util/getScroll.ts` 与官方 basic / horizontal / static /
> onClick / customizeHighlight / targetOffset / onChange demo。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节 + `issues.md`；
2. `wg/widgets/anchor.go`（现状：注入式高亮，无真实滚动/无嵌套/墨条几何简化）；
3. `wg/ui/scroll_scope.go`（ScrollScope/FixedItem）与 `wg/widgets/scroll_scope.go`；
4. `wg/widgets/scroll_fixed.go`（AfterLayout 结算范式）与 `wg/widgets/affix.go`；
5. `wg/examples/anchor/{main.go,spec.json}`（现状 3 个假滚动 demo）；
6. `docs/wg-engine/alignment-cards/anchor.md`（旧卡，待整卡重写）。

### 已确认的规格边界（2026-12-06 已拍板）

- **D1 容器**：最近 `Scroll` 祖先（与 Affix D1 一致）。官方 `getContainer`/window
  对应页面 `Scroll`（doc pane），嵌套 `Scroll` 即官方 target 容器；非祖先容器不支持。
- **D2 引擎契约**：`ui.ScrollScope` 扩展
  `ScrollOffset() float32` / `ScrollTo(y float32)` / `ViewportBoundsInRoot() geom.Rect`。
  Anchor 不再接受 `ScrollPos` 注入；`SectionTop` 保留为 DOM
  `getElementById(href.slice(1))` 的等价通道：`func(href) (rootTop float32, ok bool)`，
  返回区块 `BoundsInRoot().Min.Y`（布局落定后调用），Anchor 自己减视口顶。
- **D3 高亮公式**（照抄 `getInternalCurrentAnchor`）：
  - 阈值 `base = TargetOffset（已设）否则 OffsetTop||0`，判定
    `区块视口顶 <= base + Bounds`；
  - 候选里取 top 最大者（相等取先出现的）；无候选 → active = ""（ink 隐藏）；
  - 初始第一帧在 AfterLayout 结算（避免 Build 期几何未定），不在首次设定时回调。
- **D4 点击滚动**（照抄 `handleScrollTo`）：
  1. 先 `OnClick(href)`（官方 onClick 在 scrollTo 之前，且 preventDefault 不影响滚动）；
  2. `SetCurrentActive(href)`：显示高亮 = `GetCurrentAnchor(href) ?? href`，
     `OnChange(href)` 仅在计算值变化时触发；
  3. `SectionTop` 缺失 → 不滚动；存在则目标
     `offset = ScrollOffset() + (rootTop - viewportTop) - base`，钳制 [0,max]；
  4. **450ms easeInOutCubic**（`theme.EaseInOut`，antd 默认 450ms）逐帧动画；
     动画期暂停滚动高亮同步（官方 `animating`）；ReduceMotion 时长归零直落。
- **D5 Affix 默认**：`Affix *bool`，nil 同 true。true 时内部用现有 `widgets.Affix`
  包裹整个 Anchor（`OffsetTop=OffsetTop`），无 Scroll 祖先时同 Affix 惰性。
- **D6 API**（破坏性，示例/单测/spec 全重写）：
  - `AnchorItem{Href, Title string, Children []AnchorItem}`（去掉 Key；
    官方 key 仅供 React 列表，wg 用 Href 作身份）；
  - `Anchor{Direction, Affix *bool, OffsetTop float32, TargetOffset *float32,
    Bounds float32(默认 5), GetCurrentAnchor func(string) string,
    OnChange func(href string), OnClick func(href string),
    ShowInkInFixed bool, SectionTop func(href) (float32,bool)}`；
  - 删除 `ActiveKey/Width/ScrollPos`；`ActiveHref() string` 只读查询（wg 扩展）；
  - `direction=horizontal` 忽略 `Children`（官方 dev 警告；文档标注）。
- **D7 视觉**（5.29.3 计算样式 oracle，2026-12-06 实测，见 progress.md）：
  - 行高 22（14px × 1.5714）、标题 block、active 主色、其余 colorText；
  - 垂直：根左内距 2 + 左轨 2px `colorSplit`（浅 #F0F0F0/深 #303030，主题新增
    `Color.Split`）；link 内距 `4px 0 4px 16px`；嵌套 link `2px 0 2px 16px`；
    有子项的标题 margin-bottom 3；嵌套层级每级再 +16；
  - 垂直 ink：宽 2、高=标题高、y=标题顶（top+一半再 -50%）、无圆角、primary；
  - 水平：根 flex 横排、首项无左内距、其余 16、上下 4；底部 1px split 线；
    ink 高 2 贴底，left/宽=active 标题的 x/宽；溢出横向裁剪（隐藏滚动条）；
  - `showInkInFixed`：5.29.3 选择器
    `.ant-anchor-fixed .ant-anchor-ink .ant-anchor-ink` 嵌套笔误 → 实际从不隐藏，
    wg 复刻实测行为（ink 恒显示），文档标注官方 bug。
- **D8 结构**：垂直 = `Stack[Box(padding-left=2, 内容列), 轨, ink]`；
  水平 = `Stack[水平 Scroll(隐藏条，内容=Stack[行, ink]), 底线]`；
  轨/ink 为定位叶，AfterLayout 用标题 `BoundsInRoot` paint-only 落位。
- **D9 命中**：标题节点整行（22 高、内容宽）可点，label `anchor-item`；
  ink/轨 label `anchor-ink`；根 label `anchor`。点击行内空白（padding）不触发
  （与官方 `<a>` 仅覆盖标题一致）。
- **D10 动画驱动**：点击置 `animating` + `SetAnimating(a,true)`；AfterLayout
  每帧按墙钟算 y 并 `ScrollTo`；结束关声明并精确落终值。无新定时器。
- **D11 GetCurrentAnchor**：只影响显示高亮与 ink；`OnChange` 仍回报计算值
  （官方注释明确）。
- **D12 已知差异**（写入文档）：无 `getContainer`/`href` 外部链接/`target`/
  `replace`（history 语义）、`style/className/rootClassName`；横向溢出时不做
  官方 `scrollIntoView` 自动横移（只在可视区高亮）；无 `maxHeight` 裁剪；
  `SectionTop` 为 DOM id 等价注入。
- **D13 性能**：结算 O(链接数)/帧；无 Anchor 的纯滚动帧零回退；100 实例进 §6A。
- **D14 5.29.3 行为事实**：点击时 onClick 先于 scrollTo；preventDefault 不阻止
  滚动；动画 450ms；`onChange` 在点击置 high-light 时先触发（若变化）。

### 差异 → 任务映射

| # | 差异 | 任务 |
|---|---|---|
| 1 | 无真实滚动容器绑定 | T1/T2 |
| 2 | 点击不滚动、无动画 | T2 |
| 3 | 高亮公式非官方（连续扫描/自维护 ActiveKey） | T2 |
| 4 | 无嵌套 children | T3 |
| 5 | 行距/墨条/轨/颜色与官方不符 | T3 |
| 6 | 无 affix 默认包裹/offsetTop 语义 | T2/T3 |
| 7 | 无 getCurrentAnchor/targetOffset/showInkInFixed | T2/T3 |
| 8 | 示例假滚动、无真实审计 | T6 |
| 9 | spec/台账固化旧行为 | T0/T6/T7 |

### 工程约束

- 先 RED 后实现；每轮跑聚焦回归，T9 全量门禁。
- 禁止示例假滚动；滚动必须走真实 `widgets.Scroll`（滚轮/按钮 Offsets）。
- 不加新定时器、不引入第三方依赖、不改无关组件。
- 数值/几何证据优先；截图不作验收依据。
- 每轮追加 `progress.md`；新增问题先记 `issues.md`，不临时扩大当前轮。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与基线 | 无 | `progress.md`/`coverage-matrix.md`/`issues.md`；parity 改「部分」 |
| T1 | P0 | 引擎契约：ScrollScope 读写 + 视口几何 | T0 | `wg/ui/scroll_scope.go`、`wg/widgets/scroll_scope.go`、契约测试 |
| T2 | P0 | Anchor 重写：身份/高亮/点击滚动/动画/affix | T1 | `wg/widgets/anchor.go`、单测 |
| T3 | P1 | 视觉对齐（垂直/水平/嵌套/ink/轨） | T2 | 视觉像素/几何测试 |
| T4 | P0 | 命中/焦点/生命周期/重建 | T2/T3 | 交互测试 |
| T5 | P0 | 单元矩阵补全 | T2/T3 | `anchor_test.go` 全矩阵 |
| T6 | P0 | 示例与 spec 重写（真滚动） | T3/T5 | `wg/examples/anchor/` |
| T7 | P1 | 文档与台账同步 | T6 | parity/对齐卡/coverage/README |
| T8 | P1 | §6A 性能与压力 | T2/T6 | 100 实例探针 |
| T9 | P0 | 全量门禁与任务收口 | 全部 | diag 矩阵、110 审计、四目标、close |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

- 基线：`go test ./wg/widgets -run TestAnchor` PASS；
  `go run ./wg/examples/anchor --audit` → `pages=2 elements=0 failed=0`（旧 spec 只证明存在）。
- 用 antd 5.29.3 UMD 页面取计算样式（React18 + antd.min.js）：
  行高 22、link padding 4/16、嵌套 2/16、标题 margin-bottom 3、轨 2px
  rgba(5,5,5,.06)、ink 2×22、水平 ink 2px、wrapper 净零 margin/padding、
  affix fixed top=offsetTop、点击终点=区块顶-targetOffset、450ms 动画。
- 建矩阵；parity Anchor 行改「部分」。

### T1 · 引擎契约：ScrollScope 读写 + 视口几何

1. `ui.ScrollScope` 增加：
   - `ScrollOffset() float32`（纵向；单轴横向 = 该轴）；
   - `ScrollTo(offset float32)`（钳制 [0,max] 立即生效，走 view.SetScrollOffset
     + 滑块 paint + RequestFrame）；
   - `ViewportBoundsInRoot() geom.Rect`（Both 取外层可见视口，对齐 scrollViewport）。
2. `widgets.scrollScope` 实现三方法；`Scroll` 保存 `req`（Build 期 ctx.RequestFrame）。
3. RED：接口编译失败；GREEN：
   - 偏移读写/钳制/滚轮与 ScrollTo 同语义；
   - 视口矩形 = `scrollViewport().BoundsInRoot()`（Vertical/Both）；
   - ScrollTo 不改布局、不破坏纯滚动 blit（滚动帧 blit 用例）。
4. 主题：`Color.Split`（浅 #F0F0F0 / 深 #303030，antd colorSplit 实色等价）。

**验收**：`go test ./wg/ui ./wg/widgets -run 'TestScrollScope' -count=1`；
`-race` 覆盖。

### T2 · Anchor 重写：身份/高亮/点击滚动/动画/affix

1. 数据结构与 API 按 D6；flatten 嵌套 items（垂直）。
2. Build：
   - 捕获 `ctx.Scroll`（scope）与 `ctx.RequestFrame/SetAnimating/AfterLayout`；
   - `Affix==nil||true` 时构造内部 `Affix{Child: 内容构建器}` 并返回其 Build；
   - 注册 `AfterLayout(a, a.settle)`。
3. settle（每帧）：
   - 动画中：按墙钟 easing 求 y → `scope.ScrollTo(y)`；结束关声明；
   - 否则：官方公式求 active；变化 → 更新显示高亮/`OnChange`/`MarkDirty`；
   - 更新 ink/轨几何（D8，paint-only）。
4. 点击：`activate(href)` 按 D4；起 450ms 动画；OnClick 先于滚动。
5. GetCurrentAnchor/TargetOffset/ShowInkInFixed/Bounds/OffsetTop 语义按 D3/D4/D11/D7。

**RED**：初始高亮、阈值边界（base/bounds）、候选取最大 top、无候选空、
点击目标 y、动画中高亮不抖、动画终点、GetCurrentAnchor 显示/回调分离、
无 SectionTop 不滚、无 Scroll 惰性、affix 默认包裹。

### T3 · 视觉对齐

- 垂直：根左 2 轨；link 4/16；嵌套 2/16 每级 +16；有子标题 +3；
  标题 22 行高、active primary；ink 2×22 贴标题顶；无圆角。
- 水平：首项 0 其余 16 左内距、上下 4；底线 1px split；ink 2px 贴底
  left/width=active 标题；溢出裁剪（隐藏滚动条）。
- `ShowInkInFixed` 实测恒显示（D7 官方 bug 复刻）。
- 像素测试：垂直/水平 active 前后、嵌套、深浅主题；ink 与标题几何 Δ≤1。

### T4 · 命中/焦点/生命周期/重建

- 点击标题触发 activate；padding 空白不触发；嵌套各自命中。
- 重建保持 active/ink/动画状态；Anchor 从树移除后 AfterLayout 不再回调
  （容器钩子重建即清）。
- Affix 固定后标题仍可点（固定层命中优先，Affix 已覆盖）。

### T5 · 单元矩阵补全

- Items 嵌套 flatten/horizontal 忽略 children；
- Bounds 默认 5；targetOffset 未设=offsetTop；Bounds/阈值边界（等于不翻转）；
- 滚动 → active 变化只回调一次；回滚；
- 点击同项不回调但仍滚动；
- GetCurrentAnchor 变更时显示/回调分离；
- SectionTop 缺项不参与候选、不滚动；
- 无 Scroll 祖先惰性（Affix 默认与 false 两种）；
- 动画墙钟：ReduceMotion=0 直落；动画期滚动不改变 active。

### T6 · 示例与 spec 重写（真滚动）

> 2026-12-07 真窗反馈后调整：基本/横向/自定义改为 demo 内自滚动 + 右栏锚点
> （页面不动、无文字重叠）；静态嵌套改为页面级，API 经 `doc.AnchorTarget`
> 指向本页真实 API 表。以 `progress.md` 最新一节与 spec 为准。

Demos（标题 = spec sections）：
1. **基本**：页面 `Scroll`（doc pane）内 Row：左侧 part-1/2/3 三个高块，
   右侧 160 宽 Anchor（默认 Affix，offsetTop 0）；状态文案显示 active/affix；
   点击 Part 3 → 页面滚到区块顶；审计 `yAnchor(scroll-both, 0)` Δ0。
2. **横向**：横向 Anchor（affix=false），三个区块；点击 Part 2 → 页面滚动；
   ink 几何断言（x=标题 x、宽=标题宽、高 2 贴底）。
3. **静态嵌套**：affix=false + 嵌套 children（API/Anchor Props/Link Props）；
   点击嵌套项 → 页面滚动；缩进几何（每级 +16）与 ink 位置断言。
4. **滚动容器**：内层 `Scroll` 320×160 + 800px 内容 + 默认 Affix；
   按钮驱动容器 Offset 0/300/400；断言容器内钉顶、active 翻转、点击回滚；
   GetCurrentAnchor 开关（强制高亮 Link Props，OnChange 不触发）；
   targetOffset=24 的点击终点（区块顶距容器顶 24）。

spec 关键断言：
- 页面滚轮/容器按钮 → active 文本翻转一次；
- 点击锚项 → `scroll` delta / 容器偏移 + 区块 `yAnchor`（Δ=targetOffset/0）；
- affix 钉顶 `yAnchor(scroll-both, 0)`；容器内 `yAnchor(inner, 0)`；
- ink 几何与 title 对齐；嵌套缩进；旧“模拟滚动”用例删除。

### T7 · 文档与台账同步

- `antd-parity.md` Anchor 行改「对齐」并重写；
- `alignment-cards/anchor.md` 整卡重写（API 直译、公式、5.29.3 实测数值、
  差异清单、测试/审计证据）；新增 `anchor-scroll-contract.md` 记录 ScrollScope 扩展；
- `coverage-audit.md` 补 Anchor 条目；`wg/examples/README.md` 描述更新；
- demo What/API 行同步（Href/Children/Affix/TargetOffset/GetCurrentAnchor/SectionTop）。

### T8 · §6A 性能与压力

- 100 个 Anchor（各 5 项）在真实 Scroll 中滚动：mount/首帧/稳态帧/
  纯滚动帧 P95 ≤16ms；settle 每帧 O(链接)；
- 探针注册 `wg/gate.probes.json` + `wg/internal/gate/probes/anchor_test.go`
  （gateprobe 标签）；临时探针验证后清理。

### T9 · 全量门禁与任务收口

按 AGENTS.md：`go build/vet/checkdeps/test ./wg/...`、`wg-diag` 全矩阵、
110 窗真窗审计、§6A、四目标交叉编译、`git diff --check`；
`wg-gate task verify → run → close`，停等真窗复验与提交授权。

---

## 3. 引擎设计要点（实现契约）

```
ScrollScope（新增）:
  ScrollOffset() float32
  ScrollTo(y float32)
  ViewportBoundsInRoot() geom.Rect

Anchor.settle（AfterLayout，每帧）:
  if animating:
      t := time.Since(start)/450ms; y := lerp(from, to, EaseInOut(t))
      scope.ScrollTo(y); if t>=1 { animating=false; SetAnimating(false); }
      return
  vpTop := scope.ViewportBoundsInRoot().Min.Y
  base := TargetOffset（已设）否则 OffsetTop
  best := ""; bestTop := -Inf
  for link in flatten(Items):
      top, ok := SectionTop(link.Href)
      if !ok { continue }
      rel := top - vpTop
      if rel <= base + Bounds && rel > bestTop {
          bestTop, best = rel, link.Href
      }
  if best != computed { computed = best; displayed = GetCurrentAnchor(best)||best; OnChange(best); MarkDirty() }
  updateInk()

Click:
  OnClick(href)
  if computed != href { computed=href; displayed=GetCurrentAnchor(href)||href; OnChange(href); MarkDirty() }
  top, ok := SectionTop(href); if !ok { return }
  from := scope.ScrollOffset()
  to := clamp(from + (top - vpTop) - base)
  animating = true; start=now; SetAnimating(a,true)
```

- 垂直 ink/轨落位使用标题 `BoundsInRoot` 差值，paint-only；
- 水平 Scroll 隐藏滚动条；ink 在滚动内容内随内容横移；
- affix 固定层的 blit/伤害已由 Affix 修复轮覆盖，Anchor 不新增层。

## 4. 明确不做 / 已知差异（写进文档）

1. 非祖先 `getContainer`、窗口级监听：最近 Scroll 祖先（D1）。
2. `href` 外部链接、`target`、`replace`/history：wg 无浏览器历史（D12）。
3. `style/className/rootClassName/prefixCls`：无 CSS 类体系。
4. 横向 `scrollIntoView` 自动横移：只保证裁剪 + 手动滚动（D12）。
5. `maxHeight: calc(100vh - offsetTop)`：wg 无 CSS maxHeight，内容溢出照常绘制。
6. 标题省略号：wg 文本无 "…" 绘制，单行裁剪（MaxLines=1），短标题无差异。
7. `showInkInFixed` 在 5.29.3 失效（选择器笔误），复刻实测恒显示（D7）。
8. 官方 `key`（React 身份）不需要；wg 用 Href（D6）。

## 5. 每轮命令与门禁

```bash
go test ./wg/widgets -run 'TestAnchor|TestScrollScope' -count=1
go test ./wg ./wg/ui ./wg/scene -run 'Anchor|ScrollScope' -count=1
go run ./wg/examples/anchor --audit
go run ./wg/examples/anchor --selfcheck
```

收口（T9 全量）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 6. 交接

- 每轮先读本文件 + `progress.md` 最新一节；
- 新差异记 `OPEN-*` 到 `issues.md`，不临时扩大当前轮；
- 真窗复验与提交前暂停，等用户确认。
