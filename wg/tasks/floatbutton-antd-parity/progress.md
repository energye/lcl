# FloatButton antd 对齐 · 进度记录

## 2026-12-25 · T0 规格冻结与任务建档

### 现状基线

- `go test ./wg/widgets -run 'TestFloat|TestAntdFloat' -count=1` → 无测试（no tests to run）。
- `go run ./wg/examples/floatbutton --selfcheck` → demos=2 apiRows=6 nodes=178 ok=true。
- `go run ./wg/examples/floatbutton --audit` → pages=2 elements=0 failed=0 droppedInput=0。

### 官方实测（antd 5.29.3；UMD 无头 Edge）

缓存 `.cache/antd-floatbutton/umd/`（antd.js/react/dayjs/reset.css +
measure.html / measure2.html / measure3.html + out.json / summary.txt +
css-float-rules.txt / css-badge.txt / css-fade.txt）。

- 单按钮 40×40（circle 50% / square 8，min-height 40），fixed 右 24 下 48，
  default 底 #FFFFFF/primary #1677FF（dark #1F1F1F/#1668DC），hover body
  rgba(0,0,0,.06)/#4096FF（dark rgba(255,255,255,.12)/#3C89E8），阴影
  boxShadowSecondary；content 内距 2/4、min-height 40、icon 18、desc 12/16
  限宽 32（HELP INFO 两行→方按钮高 54）；无 :active；disabled 无样式变化；
  href 渲染 `<a>` 同外观。
- badge：count 20 高/12 号/radius 10/min 20/多位 padding 0 8/红 #FF4D4F/
  1px Surface 环，FloatButton 覆写 top/end -6 translate 0；dot 6×6 中心在
  (40−offset, offset)，circle offset 5.857864 / square 2.343146；方组内
  32 盒 offset 等效。
- Group 非菜单：circle gap 16（3 项高 152）；square 统一面板 radius 8+阴影，
  子项 padding 4/body 32×32 radius 4/首末角 8/非末项 1px Split 分隔（4 项高
  163）。
- Group 菜单：wrap 绝对定位（top bottom 56 / bottom top 56 / left right 56 /
  right left 56，circle gap 16），0.3s easeInOutCirc 位移 40+opacity；trigger
  open 换 closeIcon；click/hover 触发、外点关闭（组内不关）、open 受控。
- BackTop：visibilityHeight 默认 400（0 初始显示）；ant-fade 0.2s linear；
  点击 450ms easeInOutCubic 滚到顶；默认图标 VerticalAlignTopOutlined。
- tokens：controlHeightLG 40 / paddingXXS 4 / marginLG 24 / marginXXL 48 /
  radius LG 8 SM 4 / fontSizeSM 12 LG 16 Icon 12 / motion 0.2/0.3s。

### 决策

见 `plan.md` D1–D11；差异 10 项映射 T1–T7。现状为自创 56/40 两档 + 按压态 +
Group Buttons/Gap/ShapeGroup(InfoBg)，无固定定位/描述/Badge/菜单/BackTop；
台账缺对齐卡。

### 下一步

- T1：引擎 Scroll 贴边固定项（FixedItem.Pin）与测试。

## 2026-12-25 · T1–T5 引擎 / FloatButton / Group / BackTop

### 引擎

- `wg/ui/scroll_scope.go` + `wg/widgets/scroll_fixed.go`：`FixedItem.Pin *PinSpec`
  贴视口固定项（InsetEnd/InsetBottom 可负）——不占流/不参与 Affix 阈值/
  可见性自管；`settleFixed` 每帧按 `vp.Max−内缩−Size` 落位（不变跳过保
  blit）；局部重建换入新节点立即 `Layout(Unbounded)` 再落位（避免一帧
  Size=0 消失）；复用 `scrollFixed` 重画/伤害/命中。回归
  `wg/widgets/scroll_pinned_test.go`（右下/负内缩/视口与内容 resize/嵌套/
  命中/纯滚动像素 oracle）。
- `wg/text/shape.go`：断点按去尾空白宽度判定（行尾空格悬挂），修复 32px
  描述 `HELP INFO` 退化为逐字 3 行；回归 `TestWrapTrailingSpaceHangs`。
- `wg/raster/software/fill.go`：`addEdgeRow` 多列分支按列切段求梯形（部分
  行高 `sy0..sy1` 用实际段 y 区间），修复局部裁剪边界与整屏重绘单像素
  不一致（星形尖端 25 vs 100 覆盖率；由 local-dirty-runtime 探针暴露）；
  回归 `wg/raster/software/clip_coverage_test.go`（裁剪区逐位一致 + 墨量=面积）。
- `wg/widgets/nav.go`：Tooltip 新增 `Color`（非零底色+OnDark 白字）。
- `wg/widgets/icon.go`：补 `vertical-align-top`/`customer-service`/`comment`/`sync`。

### 组件

- `wg/widgets/floatbutton.go`：FloatButton 重写（40×40、默认 Type=FloatDefault、
  Shape/Description/Tooltip*（Placement/Color）/Badge（Count/Dot/OverflowCount/
  Color/ShowZero/Offset/Small）/Disabled/InsetEnd/InsetBottom/HitLabel/OnClick；
  内容按 UMD 实测公式定位（icon 18、desc 12/16 限宽 32 换行、margin:auto 余量）；
  无按压态；角标官方几何；Tooltip 组合 wrapNode；无 Scroll 祖先流内回退）。
- `wg/widgets/floatbutton_group.go`：Group 重写（Children/Shape 上下文覆盖/
  Trigger None·Click·Hover/Open 受控/CloseIcon/Placement 四向/OnOpenChange/
  OnClick/共用触发字段/HitLabel；circle gap16、square 面板 41·40 分隔与首末
  角；菜单 wrap 绝对定位 + 0.3s EaseInOutCirc 位移 40+淡入淡出 + leave 不可点
  + 16px 桥接热区 + overlay 零尺寸 catcher 外点关闭穿透 + 受控重建；ReduceMotion
  直落与动画中途切换 snap）。
- `wg/widgets/floatbutton_backtop.go`：FloatButtonBackTop（VisibilityHeight
  指针 400/0 恒显、Duration 0=450ms、Target *Scroll、OnClick；AfterLayout 轮询
  阈值翻转 + 0.2s linear fade；Ticker 450ms easeInOutCubic 回顶；组内可嵌）。
- 单测/像素：`floatbutton_test.go`、`floatbutton_group_test.go`、
  `floatbutton_backtop_test.go`、`floatbutton_visual_test.go` 全绿；适配
  `local_dirty_runtime_test.go`（旧 API/按压断言 → 悬停/点击 + PointerLeave）。

## 2026-12-25 · T6–T8 示例 / 文档 / 探针

- 示例 11 卡（官方 11 可见 demo；badge-debug/render-panel N/A）：每卡 360 高
  Scroll 舞台（StageWidth 宽）等价 antd iframe；唯一 HitLabel 标签；
  `--selfcheck` demos=11 apiRows=30 nodes=775 ok=true；
  `--audit` pages=30 elements=0 failed=0 droppedInput=0（27 用例）。
- 文档：新 `alignment-cards/floatbutton.md`；`antd-parity.md` FloatButton 行
  重写；`coverage-audit.md` 已对齐说明 + 第 232 轮台账；`03-ENGINE.md` §2.4
  贴边固定项 / §5.4 精确面积多列边修复 / §6.3 行尾空格悬挂；README 示例行。
- §6A `floatbutton-antd-parity-100`（gateprobe，covers 13 文件）：100 混合实例
  mount≈80ms（阈值 250）/ 稳态 P95=0（阈值 16）/ 单实例失效 best≈2ms（阈值
  30）/ 菜单开合动画 P95≈4ms（阈值 16）/ 根页壳 rebuilds=1。

- 角标命中：`floatBindBadgeHandlers` 把按钮处理器（含 Tooltip 合并）复制到角标节点，点击/悬停溢出按钮根盒的角标仍归属按钮（antd Badge 在 button DOM 内冒泡语义）；回归 `TestFloatButtonBadgeClickable`。

## 2026-12-25 · 第二轮：antd 6.7.5 真窗反馈五项修复

用户确认以后统一以 **antd 6.7.5** 为准，并报五项真窗差距（要求修完先
人工验证通过再跑全量门禁）：

1. 所有按钮无点击波纹/无反馈 → FloatButton/Group 触发与子项/BackTop 挂
   Button 同款 `waveState`（`tapHandlerPressed` + active 态；BackTop/Group
   用 `&wave` 作为 Ticker 身份避免覆盖 fade/scroll Ticker）；回归
   `TestFloatButtonWaveAndContent`、audit basic `wave ×1`、
   `local-dirty-runtime` 波纹过期后逐字节局部=全量。
2. default 悬停底变灰、官方改轮廓+图标色 → 6.7.5 Button 语义：默认 1px
   描边 Border，hover 描边+前景 PrimaryHover、active PrimaryActive（底
   不变）；primary hover/active 底转色；像素回归 `TestFloatButtonVisualColors`。
3. 示例卡右侧假滚动条 → 根因 `Scroll.Build` 单轴分支 `ShowScrollbar=false`
   且有贴边固定项时仍无条件挂 barNode；改为仅 `show` 时构建/挂入；回归
   `TestScrollHiddenScrollbarWithFixedItem`。追加反馈：回到顶部/进度环两张
   可滚动卡应显示滚动条 → 这两张卡改 `ShowScrollbar=nil`（内容溢出自动），
   其余静态卡保持 false；回归 `TestScrollAutoScrollbarWithFixedItem` +
   audit `scrollbar-thumb ×2`。
4. placement 四向按钮在右下角+中间可见方块 → 示例改用 100×100 内层 Scroll
   视口复刻官方 relative 上下文（不可见盒），四组官方偏移 30/−20/30/80、
   80/30/−20/30；audit 增加 trigger 相对 place-box 几何断言。
5. BackTop 缺滚动进度条 → 6.6.0+ `ShowProgress`：`floatProgressNode` 2px
   环（圆 AddArcBand / 方 EvenOdd 环+楔形裁剪，Primary/Split，12 点顺时针）
   + `ui.ScrollScope.ScrollMax` + AfterLayout 同帧 MarkNeedsPaint；示例新增
   官方 progress-ring 卡；回归 `TestBackTopShowProgress`、audit 进度环
   初始 Split→滚动后 Primary。

同时补 6.7.5 `Content` 字段（`Description` 兼容别名）与 API 行；示例 12 卡 /
32 API 行；追加真窗反馈：回到顶部/进度环两张可滚动卡应显示滚动条（改
`ShowScrollbar=nil` 内容溢出自动，其余静态卡保持 false），回归
`TestScrollAutoScrollbarWithFixedItem` + audit `scrollbar-thumb ×3 ≥ 2`
（页面根 + 两张可滚动卡）；`--selfcheck` demos=12 apiRows=32 nodes=824
ok=true；`--audit` pages=30 elements=0 failed=0（本机有真人鼠标输入时
droppedInput 计数非 0，失败项为 0）；探针 `floatbutton-antd-parity-100`
（含 showProgress）mount≈103ms / steady P95=0 / invalBest≈2ms / animP95≈5.3ms
rebuilds=1；covers 补 `wg/widgets/basic.go`、`wg/widgets/scroll_scope.go`。
定向单测 `wg/widgets|ui|raster/software|text|scene` 全绿，probes 全绿。
用户真窗人工验收通过 → 暂存 → `task verify` PASS（tree=`44b8257d`）→ 全量门禁
`wg-gate run` **PASS**（tree=`250094626831b26744728167067081d6b1561325`，
265 步全 PASS、浅色 110/110 + 暗色 15/15、探针全 PASS）→ `task close` **CLOSED**。
停点：提交授权（未 commit / 未 push）。
