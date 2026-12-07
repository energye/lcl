# Anchor antd 对齐 · 进度记录

## 2026-12-06 · T0 规格冻结与现状基线

### 基线结果

- `go test ./wg/widgets -run 'TestAnchor' -count=1`：PASS（4 条：初始/点击/滚动注入/横排）。
- `go run ./wg/examples/anchor --audit`：EXIT=0，`pages=2 elements=0 failed=0`；
  旧 spec 只断言“元素存在 + 模拟滚动日志”，滚动是注入的假数据。
- 生产代码零改动；本任务新增 plan/progress/matrix/issues。

### 决策冻结（与 plan.md D1–D14 一致）

- D1 容器 = 最近 `Scroll` 祖先；非祖先 `getContainer` 不支持。
- D2 `ui.ScrollScope` 扩展 `ScrollOffset/ScrollTo/ViewportBoundsInRoot`；
  `SectionTop(href) (rootTop, ok)` 是 DOM `getElementById` 等价。
- D3 高亮：阈值 `TargetOffset ?? OffsetTop` + `Bounds`；候选取最大 top；
  无候选 active=""；首帧 AfterLayout 结算。
- D4 点击：OnClick → 置高亮/OnChange → 真实滚动（450ms easeInOutCubic，
  动画期暂停高亮同步；ReduceMotion 归零直落）。
- D5 `Affix *bool` nil→true；内部复用 `widgets.Affix` 包裹。
- D6 Items 改 `{Href,Title,Children}`；回调/身份全部 href；删除
  `ActiveKey/Width/ScrollPos`，`ActiveHref()` 只读查询。
- D7 视觉按 5.29.3 实测（下方 oracle 数值）；`showInkInFixed` 官方
  选择器笔误 → ink 恒显示，复刻实测。
- D8 结构 = 垂直 `Stack[Box(padding-left 2, 内容), 轨, ink]`；
  水平 `Stack[横向 Scroll(隐藏条), 底线]`；轨/ink paint-only 落位。
- D9 命中仅在标题块（22 高、整行宽）。
- D10 动画由 AfterLayout + SetAnimating 驱动，无新定时器。
- D11 GetCurrentAnchor 只影响显示/ink，OnChange 回报计算值。
- D12 已知差异：外部 href/target/replace/style/横向 scrollIntoView/maxHeight/
  省略号（见 plan §4）。
- D13 settle O(链接)/帧；100 实例进 §6A。
- D14 官方行为事实：onClick 先于 scrollTo；preventDefault 不阻止滚动。

### antd 5.29.3 计算样式 oracle（本机 UMD 实测）

用 React18 + antd 5.29.3 UMD 渲染 vertical（嵌套）、horizontal、
affix=false（showInkInFixed true/false）、affix 默认与 targetOffset 变体，
`getComputedStyle`/`getBoundingClientRect` 取数（文件在系统临时目录，
未入库）。关键数值：

- 垂直根：`padding-left: 2px`；`::before` 左轨 `2px solid rgba(5,5,5,.06)`，
  高=内容高；根高 = 145（3+2 项嵌套示例）。
- link：`padding: 4px 0 4px 16px`；嵌套 link `2px 0 2px 16px`；
  子项相对父项再缩进 16（title x：18 → 34）。
- title：高 22（14px × 1.5714）；叶子 `margin-bottom: 0`，有子项 3px；
  非 active `rgba(0,0,0,.88)`，active `rgb(22,119,255)`。
- 垂直 ink：`width: 2px`、高 = 标题高 22、`top = 标题 offsetTop + 11`、
  `translateY(-50%)`（等效矩形 = 标题顶）、无圆角、primary。
- 水平：根 `display:flex; overflow-x:scroll`；首 link `padding: 4px 0`，
  其余 `4px 0 4px 16px`；wrapper 底部 `1px solid rgba(5,5,5,.06)`；
  ink `height:2px; bottom:0`，active 时 `left=标题 offsetLeft`（整 px）、
  `width=clientWidth`（整 px）。
- wrapper：`margin-top:-4; padding-top:4`（净零）；`max-height: 100vh`
  （有 offsetTop 时 `calc(100vh - offsetTop)`）。
- affix 默认：Affix 占位同高（149），固定容器 `position:fixed; top:30px`
  （offsetTop=30 实测），宽=占位宽。
- 点击：`onClick(href)` → 置高亮并 onChange → 动画；终点 `scrollY=区块顶`
  （targetOffset 未设）；`targetOffset=100` 时终点 = 区块顶 - 100。
- 动画：`_util/scrollTo` 450ms、`easeInOutCubic`。
- `showInkInFixed=false` 且 `affix=false`：编译 CSS 为
  `.ant-anchor-fixed .ant-anchor-ink .ant-anchor-ink{display:none}`（嵌套笔误），
  DOM 上 ink 实际可见——5.29.3 行为事实，按实测复刻。
- 挂载期官方 `onChange` 会先报 "" 再报首项（React effect 顺序）；wg 首次
  设定不回调，之后只报变化（差异登记在卡）。

### 引擎能力盘点

- `ui.ScrollScope` 目前只有 `RegisterFixed`，无偏移读/写/视口几何 → T1。
- `Scroll` 已有 `Offset`、`view.SetScrollOffset`、`bar.SetValuePaint`、
  `ctx.RequestFrame` 内部路径；`scrollViewport()` 已区分 Both → T1 直接复用。
- `AfterLayout` 每帧（含纯滚动帧）执行 + 重建即清 → Anchor settle 可挂。
- `SetStackPositionPaint/SetFixedSizePaint` 提供 paint-only 落位与伤害；
  `SetAnimating` + 墙钟满足 450ms 动画，无新定时器。
- 主题无 `colorSplit` 实色 token → T1 新增 `Color.Split`（浅 #F0F0F0/深 #303030）。

### 下一步

- T1：ScrollScope 三方法 + Color.Split（RED 先行）。

## 2026-12-06 · T1 引擎契约：ScrollScope 读写 + 视口几何 + Color.Split

### 实现

- `wg/ui/scroll_scope.go`：`ScrollScope` 增加 `ScrollOffset()/ScrollTo(offset)/
  ViewportBoundsInRoot()`。
- `wg/widgets/scroll_scope.go`：scrollScope 三方法委托（Viewport = 外层可见视口）；
- `wg/widgets/basic.go`：`Scroll.req`（Build 期帧请求）、`Scroll.ScrollTo`
  （钳制 `[0,max]`，与滚轮同一条 `SetScrollOffset` + 滑块 paint + RequestFrame）。
- `wg/theme/theme.go`：`Color.Split`（colorSplit 实色等价：浅 #F0F0F0 / 深 #303030）。

### RED → GREEN

- RED：契约测试编译失败（三方法不存在）。
- GREEN：`anchor_scope_test.go`：
  - ScrollTo 150/越界 9999→300/负值→0；视口内容偏移同步；
  - Vertical 视口矩形含祖先 padding（7/11/5/3）；Both 视口 = 外层 `scrollX`；
  - 主题 Split 双主题断言。

### 验收

```bash
go test ./wg/widgets -run 'TestScrollScopeOffset|TestScrollScopeViewport' -count=1  # PASS
go test ./wg/theme -count=1                                                        # PASS
CGO_ENABLED=1 go test -race ./wg/widgets -run 'TestAnchor|TestScrollScope' -count=1 # PASS
```

## 2026-12-06 · T2/T3 Anchor 重写与视觉对齐

### 实现

- API（破坏性，D6）：`AnchorItem{Href,Title,Children}`；`Anchor{Affix *bool,
  OffsetTop, TargetOffset *float32, Bounds, GetCurrentAnchor, OnChange, OnClick,
  SectionTop, ShowInkInFixed, Label}`；`ActiveHref()`；删 `ActiveKey/Width/ScrollPos`。
- 高亮：官方公式（`base = TargetOffset ?? OffsetTop` + Bounds，候选取最大 top，
  无候选清空）；只在偏移变化/首帧结算；`GetCurrentAnchor` 显示与 `OnChange`
  计算值分离（Build 期重算显示值）。
- 点击：OnClick → 置高亮/回调 → `ScrollTo(当前 + 区块视口顶 - base)`；
  450ms easeInOutCubic（墙钟，ReduceMotion 直落）；动画期暂停高亮同步；
  动画结束 `MarkDirty` 一次让宿主状态文案同帧。
- Affix 默认（nil 同 true）：内部复用 `widgets.Affix`；无 Scroll 祖先惰性。
- 视觉：22 行盒（受限重排默认行高 → 半行距上移复刻 antd 行盒）、link 4/16、
  嵌套 2/16（+16/级）、有子项标题 +3、左轨 2px Split、垂直 ink 2×22 贴标题顶、
  水平行 30/首项零左距/底线 1px/ink 2px 贴底对齐标题；轨/ink 定位叶按标题
  几何 paint-only 落位（局部矩形不变跳过，保 blit）。

### RED → GREEN（关键缺陷）

- 标题命中未设 `HitOpaque` → 真窗审计点击全部落空（首次 audit 31 FAIL）：
  补 `Behavior: scene.HitOpaque`。
- 示例按钮标签用 `SetHit` 覆盖了 Button 的 HitOpaque/处理语义 → 改用
  `SetHitLabel`；Scroll 根同理。
- 动画声明未在每轮 Build 续声明 → `pruneClaims` 清掉 60Hz 声明（动画停摆）；
  Build 中 `SetAnimating(a, a.animating)`。
- 重建换代后 `lastRailH/lastInk` 沿用旧值 → 新轨/ink 停在 0；三处 Build 重置。
- 宿主状态文案在 Anchor.Build 前构建 → 强制高亮显示值晚一帧；示例改为先建
  容器/锚点再建状态文案。
- 垂直 ink 宽度误取标题宽（282）→ 固定 2；垂直 ink x=0（贴轨，与官方一致）。
- 动画结束不重建 → 容器 offset 文案停在点击时值；结束 MarkDirty。

### 单元/视觉矩阵

- `anchor_test.go`（14 条）：初始/滚动翻转、阈值边界（等于触发/越出清空）、
  targetOffset 覆盖 offsetTop、缺失区块、点击动画（首帧不跳变/中点不翻转/
  终点/释放声明）、同项点击不回调仍滚动、GetCurrentAnchor 显示回调分离、
  默认 Affix 固定/回滚、无 Scroll 惰性（affix 两种）、嵌套缩进/行高/根高、
  横排几何/切换、横向溢出滚轮、零值 Bounds=5。
- `anchor_visual_test.go`：明暗主题下墨条=Primary、轨=Split、行内空白=背景
  （无行底）、active 标题=Primary/普通=Text。

### 验收

```bash
go test -count=1 ./wg/widgets                    # PASS（含既有全组件）
go run ./wg/examples/anchor --selfcheck          # demos=4 apiRows=11 ok
```

## 2026-12-06 · T6 示例与 spec（真实滚动）

### 示例（4 demo / 11 API 行）

1. **基本**：页面 Scroll 内两栏（左 part-1/2/3 ×260、右 200 宽 Anchor，默认
   Affix）；状态文案显示 `ActiveHref/OnChange`；点击真实滚页。
2. **横向**：内层 Scroll 340×160、顶部横排 Anchor（默认 Affix）+ 3×200 区块；
   按钮 30/230/430/回顶 + 点击标题真实滚动；ink 贴底对齐标题。
3. **静态嵌套**：affix=false + 3 顶层项（API 下挂 Anchor Props/Link Props）+
   5×140 区块；嵌套缩进 16/级；点击滚到嵌套区块。
4. **自定义高亮与 targetOffset**：TargetOffset=24；按钮强制显示 Part 3
   （只改显示/墨条，不改 onChange）；点击真实滚动到区块顶-24。

### spec / audit

- 16 用例：页面滚轮切高亮（最大 top 规则）、点击终点 yAnchor Δ0、Affix
  钉顶 yAnchor Δ0、容器 targetOffset=24 Δ0、嵌套 xAnchor=16、innerScroll
  偏移、横排 ink xAnchor 标题 Δ0 + colorRatio Primary、强制高亮显示/回调分离。
- audit 新增通用断言 `xAnchor + xDelta`（06-SPEC §3 同步）；text 失败详情
  追加“实际文本”（诊断）。
- `go run ./wg/examples/anchor --audit` → `pages=13 elements=7 failed=0
  droppedInput=0`。

### 备注

- 多 demo 共用页面时按钮/标题文本必须全局唯一（“回顶”初版撞名导致点错
  demo 的按钮）；示例已改为“嵌套回顶/嵌套滚到 300”。
- 横向锚条内部使用 `scene.Scroll`（隐藏滚动条）实现溢出裁剪 + 滚轮 X。

## 2026-12-06 · T8 §6A 探针

- `wg/internal/gate/probes/anchor_test.go`（gateprobe）：
  100 Anchor × 5 链接真实 Scroll；mount≈15.2ms、稳态 60 帧 P95≈5.0ms、
  blit 生效（minDamage≈0.08×视口）、100 实例高亮末项。
- 注册 `wg/gate.probes.json` / 任务探针 `anchor-perf-100`。

## 2026-12-07 · T9 全量门禁与任务收口

### 第一轮门禁（FAIL，已定位根因并修复）

- `test` FAIL：`TestTextAreaPerfKeyLatency` 50k 行 P99=40.8ms > 32ms。
  空闲单独复跑 5 次全部 PASS（P99≈1ms）；该测试未加 gateprobe 标签，
  与 `go test ./wg/...` 的包级并行（gates 4.5min headless）共享 CPU，
  属既有调度噪声（Anchor 改动不触及 TextArea 热路径）。第二轮全量复跑通过。
- `audit:app/mentions/textarea` FAIL：**本轮引入的审计基建缺陷**——
  text 失败详情新增的 120 字符截断被 `nodeTextContains` 复用进了断言，
  长文本必然漏匹配。修复：`nodeTextAll` 全量拼接（断言），
  `truncText` 仅用于失败详情；app/mentions/textarea/anchor 四窗单独
  复跑全部 `failed=0`。
- 任务重新 verify（tree=aa726636）后启动第二轮全量。

### 第二轮门禁（PASS）

- `go run ./wg/cmd/wg-gate run`：**PASS tree=dd254fc7
  audits=110/110（failed=0, timeout=0）**。
  覆盖：build、四目标交叉编译（linux/darwin/android/ios）、vet、
  checkdeps、`go test -count=1 ./wg/...`、diag 全矩阵（contracts/selftest/
  layout/layers/schedtest/hit/gesturetest/inputtest/resizetest/overlaytest/
  idle/keyselftest/formtest/migrationtest/damage/render-matrix/golden/bench/
  headless + AA/layers/cache/damage A/B）、全功能窗真窗审计。
- `task close`：CLOSED。

### 遗留观察（不阻塞，供后续）

- `wg/widgets/textarea_perf_test.go` 的性能断言未使用 gateprobe 标签，
  在包级并行下可能偶发调度毛刺；若后续复现，建议按 AGENTS 性能探针
  纪律迁到 gateprobe 或门禁测试串行化（本轮未改门禁语义）。

## 2026-12-07 · 真窗复验反馈（用户）与修复

### 反馈（原文摘要）

1. 基本：滚动怎么窗口滚动呢？antd 官方是自己滚动。
2. 横向：滚动页里的内容文字和标签重叠显示了，是滚动内容里的文字显示位置
   不对，并且显示重叠和标签位置。
3. 静态嵌套：API 应该定位到当前页下面的 API 表格，但我们没有定位到。
4. 自定义高亮：也是滚动页里的内容文字和标签重叠显示了。

### 复现/定位（几何证据）

- 横向：容器视口 y=265.2..425.2；钉住的锚点根 y=265.2..295.2（30 高），
  区块 2 文字 y=273.2..291.0、x=82..402；锚点标题 x=74..223 —— 透明锚点
  与滚动区块文字同列重叠。自定义窗同理（竖向锚点 90 高，覆盖区块顶文字）。
- 基本：Anchor 的 scope = 文档页 Scroll，点击滚动整个文档页。
- 静态嵌套：API/Anchor Props 映射到 demo 内假区块，未指向本页 API 表。

### 修复方案（示例/审计层，不改组件语义）

- 基本/横向/自定义：demo 内独立 `Scroll`（自滚动，页面不动）；锚点在
  **右侧独立栏**（区块在左栏），钉住时只覆盖右栏，消除文字重叠。
- 静态嵌套：页面级（affix=false），SectionTop 通过 `doc.AnchorTarget`
  映射到真实页面节点：基本 demo 卡 / 静态嵌套 demo 卡 / API 表；
  点击 API 滚动整页到 API 表格（官方 static 语义）。
- doc 包新增页面锚点注册表（demo 卡/API 表）+ `api-table` 命中标签；
  审计 spec 全面改写（innerScroll/yAnchor/API 表定位/侧栏分离 rightOf）。

### 修复完成与验证

- 基本/横向/自定义：demo 内 `Scroll`（560 宽）+ 左区块/右锚点两栏；横向按钮改为
  “滚到 200/回顶”；自定义首区块前留 40px 余量，targetOffset=24 时首区块
  顶距容器 24。钉住只在右栏，审计 `rightOf` 证明锚点与区块列分离。
- 静态嵌套：页面级 affix=false；`doc` 包新增 `AnchorTarget` 注册表
  （demo 卡 / API 表，每轮 Build 更新）与 `demo-card`/`api-table` 命中标签，
  新增 `TestPageAnchorTargets` 回归。API 指向本页真实 API 表（页尾可达最大
  滚动，审计断言 `inViewport` 而非顶对齐），Basic/Static demo 指向真实卡。
- 审计改写：基本 4 / 横向 4 / 静态嵌套 5 / 自定义 5 = 18 用例；
  `go run ./wg/examples/anchor --audit` → `pages=10 elements=5 failed=0
  droppedInput=0`。
- 单测：`go test ./wg/examples/doc -run TestPageAnchorTargets` PASS。
