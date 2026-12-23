# Dropdown antd 对齐 · 进度记录

## 2026-12-22 · T0 规格冻结与现状基线

### 基线

- `go test ./wg/widgets -run TestDropdown -count=1 -v` → PASS（2 条：
  `TestDropdownItemHover`、`TestDropdownHideTimerPostsToUI`）。
- `go run ./wg/examples/dropdown --selfcheck` →
  `demos=1 apiRows=3 nodes=92 degraded=0 ok=true`。
- `go run ./wg/examples/dropdown --audit` → `pages=1 elements=0 failed=0 droppedInput=0`。
- `Close()` 旧实现 `hide(nil)` 解引用 ctx（问题登记 DROPDOWN-CLOSE-NIL）。

### 官方 UMD 实测（antd@5.29.3 + React18 + dayjs + reset.css）

缓存 `.cache/antd-dropdown/umd/measure.html`（无头 Edge `--dump-dom`；覆盖动效
`transform:none` 后测量）：

- 面板：padding 4、radius 8、bg #fff、`boxShadowSecondary` 三层、font 14/line-height 22、
  max-height 100vh/overflow-y auto。
- 项：高 32（padding 5px 12px + line-height 22）、radius 4、行间无 gap、宽铺满菜单内容宽；
  icon 槽 min-width 14 / margin-right 8 / font-size 12；extra padding-left 16 / 12 /
  colorTextDescription，右推；divider 1px + 上下 margin 4（占 9）；group title 32/
  padding 5·12 / colorTextDescription；group list margin 0 8px。
- 颜色：disabled rgba(0,0,0,.25)、danger Error #ff4d4f、选中 Primary #1677ff 底
  colorPrimaryBg #e6f4ff；danger+disabled 为 disabled 色；dark colorPrimaryBg
  #15325b / Hover #15417e（与 InfoBg #111a2c 不同值）。
- 定位：无箭头 offset 4；arrow=true offset 12（4+8）；arrow 16×8 可见形状，Left 距左 12 /
  Right 距右 12 / Center 居中；pointAtCenter 面板平移 Left x=锚中心−20 / Right
  x=锚中心+20−面板宽。
- minWidth：非 contextMenu 弹层 min-width=触发器宽；contextMenu 不拉伸。
- Dropdown.Button：右钮 32×32 icon-only、左 margin-right −1、分角圆角 6/0/6/0、
  高度同 Button；disabled 两钮均禁用；loading 仅左钮；默认 bottomRight。
- 子菜单（interact.html 实测）：右侧贴子菜单标题行右缘、顶对齐（popup x≈row right，
  y=row top），同菜单面板视觉。

### 产出

- `plan.md`（D1–D16 + API 全量处置 + demo 映射）、`coverage-matrix.md`、
  `issues.md`；`wg-gate task new` 建任务 `dropdown-antd-parity`。

## 2026-12-22 · T1 引擎/主题扩展

- `wg/overlay/host.go`：`Entry.NoAdjust`；relayout/SyncAnchors 在 NoAdjust 时用
  `Place` 保留首选方位（不翻转/挤压，默认行为不变）。
- `wg/theme/{theme,seed}.go`：新增 `Color.PrimaryBg` / `Color.PrimaryBgHover` /
  `Color.TextDisabled`（light #E6F4FF/#BAE0FF/#BFBFBF，dark #15325B/#15417E/#5D5D5D）。
- `wg/widgets/control.go`：`controlBase.focusNode()`（焦点归还用）。
- 回归：`go test ./wg/theme ./wg/overlay ./wg/input` PASS；overlay 新增
  `TestNoAdjustKeepsPreferredPlacement`；theme golden 增 5 值断言。

## 2026-12-22 · T2–T4 Dropdown 重写

- `wg/widgets/dropdown.go` 全量重写：
  - 触发：hover 延迟 150/100ms（uiTimer/PostUI 纪律 + 无 PostUI 即时）、浮层根
    Enter/Leave 取消/重启隐藏、click toggle、contextMenu 右键 `PointAnchor` +
    `PlacementPoint`（+4、不拉伸）、disabled 禁全部触发 + *Button 子控件同步禁用；
  - 定位：六向 + offset 4/12 + 非 contextMenu min-width 拉伸 + AutoAdjustOverflow
    （Entry.NoAdjust）+ Show 后按实际翻转 placement 重建箭头朝向；
  - 箭头：16×8 圆角三角 Path（Elevated）；面板外层 Stack 兄弟绘制（保持面板
    opaqueContent → LCD）；pointAtCenter 面板平移；
  - 受控 Open：触发只回调，回调后 MarkDirty，Build 登记 AfterLayout 按 `*Open`
    同步展示/关闭；Menu 来源关闭可被忽略保持打开；
  - 生命周期：保存宿主 Close、关闭复位、Dismiss OutsideClick+Esc+AnchorGone+
    KeepAnchor（contextMenu 左键由组件关闭）、RetargetAnchors；
  - 菜单项：MenuItem 扩 Extra/Disabled/Danger/Divider；面板 padding4/radius8/
    Elevated/阴影 Elevation[1]；行 32/5·12/radius4/无 gap/铺满；icon 槽 14+8/12；
    extra 右推 16/12/描述色；danger hover 红底白字（文字与图标原地变色）；
    disabled 无 hover；divider 9；group 标题+缩进 8；选中 Primary+PrimaryBg
    hover PrimaryBgHover；
  - 子菜单：右侧弹出、嵌套递归、同父互斥、禁用不展开、延迟开合、父项高亮、
    根关闭全关、跨面板 Enter 取消关闭；
  - 可选：selectable/multiple/selectedKeys/defaultSelectedKeys/onSelect，
    selectable&&multiple 点项不关；
  - 键盘/焦点：根 FocusNode + autoFocus；↑↓（跳过禁用/分隔线/组标题）、→←
    子菜单、Enter 激活、Esc 关闭并归还触发控件焦点。
- `wg/widgets/dropdown_button.go`：Dropdown.Button（左右按钮 + 分角圆角 + −1
  重叠 + 默认 bottomRight + disabled 双钮/loading 仅左钮 + HitLabel）。
- 新增 `wg/widgets/dropdown_test.go`（17 组测试，含 PostUI 手工驱动延迟交接、
  六向/箭头几何、autoAdjust、拉伸、contextMenu、菜单数值样式、hover 视觉、
  单选/多选/受控、子菜单、受控 Open、键盘焦点、Dropdown.Button、主题跟随）。
- 新增 `wg/widgets/dropdown_visual_test.go`（light/dark Elevated/PrimaryBg/
  danger hover 白字像素、箭头 Elevated 像素、面板文字 LCD 彩边）。
- 修复 `DROPDOWN-ARROW-LCD`（箭头移出面板层，恢复文字 LCD）。
- 既有测试同步：`TestDropdownHideTimerPostsToUI` 按 150ms 开层延迟改两段投递
  （show→hide）；`TestDropdownItemHover` 显式 `MouseEnterDelay=0` 稳定悬停。

### 聚焦验收

```bash
go test ./wg/widgets -run TestDropdown -count=1   # PASS（含旧 2 条）
go test ./wg/theme ./wg/overlay ./wg/input -count=1  # PASS
go test ./wg/widgets -count=1                     # PASS
```

## 2026-12-22 · T5–T7 示例/spec/探针

- `wg/examples/dropdown/main.go` 重写：官方 18 demo→12 卡（基本/额外节点/弹出位置/
  箭头/箭头指向/触发方式/右键菜单/多级菜单/菜单隐藏方式/带下拉框的按钮/
  加载中状态/菜单可选选择），12 行 API 表；状态文本用 TextView 原地更新。
- `spec.json` 12 段 35 用例；`spec.dark.json` 2 用例（面板 Elevated #1F1F1F /
  选中 PrimaryBg #15325B）。
- 真窗审计（本机，串行）：
  - light：`go run ./wg/examples/dropdown --audit` → **pages=17 failed=0**
    （findings 114，droppedInput 53 环境平台输入屏蔽计数，单跑 FAIL=0）。
  - dark：`--audit --theme=dark` → **pages=17 failed=0**（droppedInput=0）。
  - `--selfcheck` → `demos=12 apiRows=12 nodes=407 degraded=0 nonBg=43361 ok=true`。
- §6A 探针：`wg/internal/gate/probes/dropdown_test.go`（gateprobe）注册
  `dropdown-antd-parity-100`（covers 11 项）。
  本机实测：mount+首帧（100 实例）=9.7ms（≤50ms）、100 实例 Show P95=103µs
  （≤16ms）、首帧 P95=7.0ms（≤50ms）、Close P95=0s（≤8ms）、40 项菜单稳态
  P95=0s（≤16ms）、多选切换含重建帧=11.2ms、hover 进入反馈帧=1.5ms（≤16ms）、
  click 全链路 ≤32ms。

## 2026-12-22 · T8 文档与台账

- 新增 `docs/wg-engine/alignment-cards/dropdown.md`（API 全量处置/UMD 基线/
  demo 映射/实现要点/已知差异/引擎改动/勘误）。
- `docs/wg-engine/antd-parity.md` Dropdown 行重写为「对齐（现有 API）」；
  `coverage-audit.md` 增 Dropdown 证据段；`wg/examples/README.md` 更新；
  `alignment-cards/dropdown-showat.md` 加勘误（ShowAt 保留 + 新关闭策略）。

### 下一步（T9）

- 用户真窗复验（停点）→ `task verify` → `wg-gate run --timeout=20m` →
  `task close` → 停点等待提交授权。

## 2026-12-22 · 真窗反馈修复轮

1. **加载状态右侧 “...” 下边孤立线**：根因是引擎硬阴影（Blur<=0）对分角
   圆角元素使用统一最大圆角画阴影，组合按钮右钮（Corners 0/6/6/0）底影
   左下被错削圆；左钮 loading opacity .65 底影偏淡，右钮残影成孤立短线。
   修复：`scene/paint.go` 硬阴影在 Corners 非空时用 `AddCornerRRect` 按分角
   半径（+spread）绘制；新增像素回归 `TestDropdownButtonCompactShadowCorners`。
2. **多级菜单移入三级整链关闭**：二级面板 Leave 排定“父级 path”关闭定时器，
   三级面板 Enter 仅取消自身 path，未取消祖先关闭链，100ms 后父级
   `closeSubTree` 连三级一起关。修复：`cancelSubClose` 沿 parent path 链
   取消到根；新增真实定时器回归 `TestDropdownSubmenuPointerHandoffChain`
   （hover 触发 + 30ms 延迟逐级移入，三级停留保持 3 层，移出后关闭）。
3. 聚焦回归：`go test ./wg/widgets -run TestDropdown -count=1` PASS；
   `go test ./wg/scene ./wg/widgets`（相关用例）PASS。

### 真窗复验反馈续（加载态右钮底影）

- 用户确认“线”= Button 2px 底投影（antd 官方也有，primary/danger/default
  三档 alpha），但 Dropdown.Button 加载态左钮 opacity .65 使左段投影变淡，
  右钮满强度导致右截显得重、左右不是一体。
- 修复：`dropdown_button.go` 在左钮 loading 视觉态时对右钮 Box 阴影 alpha
  按 0.65 缩放（`softenCompactShadow`；右钮仍可点/不降整体不透明度），
  左右底影像素一致；视觉回归改为 normal/loading 两态并校验左右一致。

### 真窗复验反馈续 2（根因定位：离屏层亚像素吸附 + 半透明边缘二次预乘）

- 用户截图放大后确认：加载态左钮（opacity 0.65）与右钮（直接绘制）在
  分数 y 坐标下纵向像素相位不同（右钮底缘/AA 相对左钮错开 ~1px），且右钮
  投影底边出现中性灰 F2F2F2 行；前两轮“分角圆角/投影 alpha”只处理了形状
  与强度，未触及引擎根因。
- 根因 1（composite）：`drawGroup` 离屏缓冲原点与子层 origin 全部取整到
  设备像素；opacity 子节点在分数坐标下被吸附，与非离屏兄弟错位。
  修复：离屏缓冲对齐全局设备像素网格并保留子层亚像素相位（`drawPicture`
  支持小数平移，S≠1 拆整数+frac/S），缓存键增 PhaseX/PhaseY；滤镜/盒阴影
  掩版按节点局部原点在缓冲内偏移（含 pad+相位）定位。
- 根因 2（software raster）：解析填充/圆角矩形在覆盖率<1 时把已预乘颜色
  再乘 coverage×alpha → 半透明投影/形状的亚像素边褪色成灰色（蓝影底行
  F1F6FA 变 F1F1F1）。修复：`premulCoverage` 仅按覆盖率缩放预乘色（不透明
  路径保持旧整数运算逐位不变）。
- 回归（A/B 均可复现旧错）：
  - `TestOpacityGroupPreservesSubpixelPhase`（composite，组透明 vs 直接
    半透明分数 y 逐像素一致）；
  - `TestDropdownButtonLoadingSubpixelAligned`（widgets 视觉：y=8.55 时左右
    按钮纵向像素范围/底影行一致 + 亚像素底影保留蓝色调）；
  - `TestDropdownButtonCompactShadowCorners` normal/loading 两态仍绿。
- 包回归：`go test ./wg/composite ./wg/raster/... ./wg/scene ./wg/widgets
  -count=1` 全绿；dropdown `--audit` light/dark pages=17 failed=0；
  `--selfcheck` ok。

## 2026-12-23 · 真窗反馈轮 2（右下角投影横线 + 交互整屏重绘）

1. **问题一：加载态 “...” 按钮下边投影右下角圆角处过长/像一条横线**
   - 根因：`raster/software/analytic_rrect.go` 用行中心左右边界 + 整行铺色
     近似圆角；近水平切线的圆角底行弧宽沿行内 x 连续衰减，行中心离散把
     弧内列整块画成满覆盖，底行呈直边横条。前期 `softenCompactShadow`
     （右钮投影 .65）既不符合 antd 官方（仅左钮 opacity .65，右钮投影满
     .1），也没触及该栅格根因。
   - 修复：圆角盒内像素走四分之一圆-矩形交集解析面积（等比缩放；中心
     SDF 距边 >0.75px 快判满/空；描边=外/内圆角面积差；非等比/重叠兜底
     8×8；直线段保持整行快路径）；删除 `softenCompactShadow`，右钮投影
     恢复 `ControlOutline` 原 alpha。首版 8×8 采样画质达标但使 100 实例
     drawer 探针首帧 P95 超 50ms，故收敛为解析式后 drawer inval≈27–28ms
     （阈值 30ms）、cascader 搜索键入≈9ms（阈值 16ms）。
   - 验证：`TestAnalyticRRectCornerCoverage`（圆角 vs 64×64 面积 oracle
     最大偏差 ≤0.06，底行部分覆盖像素≥4）；4× 对照官方 UMD 加载按钮
     截图逐行吻合（E1EFFA/E9F3FA 底行渐变）；更新
     `TestDropdownButtonCompactShadowCorners`（normal 1/1、loading .65/1）
     与 `TestDropdownButtonLoadingSubpixelAligned`（左右均保蓝色调、左更淡）。
2. **问题二：鼠标移入移出按钮/弹出下拉菜单/菜单项移入移出是否整屏绘制**
   - 实测（600 节点重页 800×600）：修复前触发按钮 hover 帧、Show 帧均
     `damage={0,0..800,600} area=480000`（整屏），且 hover 触发了根组件
     重建；菜单项 hover 已是原地局部。
   - 根因 1：Button 未注册 `onHoverVisual`，Enter/Leave `MarkDirty()` 根重建。
   - 根因 2：overlay.Host 每次 `RemoveAll/Add` + 根/内容 `SetSize2/
     SetStackPosition` 标布局脏 → Container `needLayout` 整屏 `InvalidateAll`；
     浮层根/首次定位还产生整窗自身脏与原点 (0,0) 假旧伤害；`PaintBoundsInRoot`
     未含 3σ/e​ffect，`DirtyRect` 漏越界箭头子树。
   - 修复：Button/Icon 原地 hover 视觉（`styleFor` + 快照指针，保留分角
     圆角）；Host 改 `SetLayoutBoundary` + `ReplaceChildrenPaint` +
     `SetFixedSizeSilent` + `SetStackPositionPaintFresh`，按内容子树
     `SubtreePaintBoundsInRoot` 记录旧∪新局部伤害；scene 新增 `RecordDamage`
     与子树移动伤害；Container 以 `sceneDamage` 局部 invalidate。
   - 验证：`TestDropdownInteractionLocalDamage`（重页 Build=1；hover damage
     17689/480000=3.7%，Show/Close bbox 局部且面积 <120000；关闭后底层像素
     逐点恢复）；`TestButtonHoverInPlaceVisual`、
     `TestDropdownButtonHoverPreservesCorners`。
3. 本轮回归：`go test -count=1 ./wg/...` PASS；dropdown `--selfcheck` ok
   （demos=12 apiRows=12 nodes=407 degraded=0 nonBg=43485）；等待最终
   light/dark 审计与全量门禁。
