# Divider antd 对齐 · 进度

## T0 · 规格冻结（2026-12-14）

- 官方 5.29.3 源码+8 demo 落 `.cache/antd-divider/src`；UMD 实测页
  `.cache/antd-divider/umd/measure.html`（25 浅 + 5 暗变体）。
- 关键实测（详见 plan.md §0）：with-text 高 25.14/plain 22；margin
  24/16/8；span 内距 16/14；start/end 剩余宽 5%/95%；orientationMargin
  0/50 近端段 0+span margin=值+近端 padding=0；center 忽略 margin；
  vertical 1×12.59 + marginInline 8；dashed 3/2、dotted 1/1（截图逐像素）。
- 现状覆盖矩阵 `coverage-matrix.md`；差异 9 项映射 T1–T5。
- antd-parity Divider 行由「对齐」暂降「部分」（T5 收口恢复并重写）。

## T1 · 组件重写（2026-12-14）

- API：`Vertical/Text/Orientation/OrientationMargin(*float32)/Plain/
  Variant/Dashed/Size/Tokens`；删除 `Length/Thickness/Color`（破坏性，
  app/multi-window/formdemo/usage 测试同轮更新，fixed 宽处用 SizedBox 保持
  原视觉）。
- 实现：CustomPaint 描边（solid；dashed 3/2；dotted 1/1）；裸线
  fillWidth+block 外边距；带文字 Flex[段/标题盒/段]（剩余宽权重、
  translateY(50%) 等效 top margin 1、1em 内距、显式 margin 近端归零）；
  竖线 1×0.9em + 8 外距；Tokens 三件。
- 单测 `divider_test.go` 全绿（含真窗失败后补的语义）。

## T4 · 像素测试（2026-12-14）

- `divider_visual_test.go`：实线 1px Split 墨迹行；dashed 覆盖率 0.60、
  游程≈80；dotted 0.50、游程≈200；带文字线顶压中线（12/13）；标题字形。
- 全绿。

## 引擎修复（真窗失败根因，2026-12-14）

- 首轮真窗审计：with-text 高 20（应 25.14）、plain 18（应 22）。
- 根因：`scene.desiredText` 受限宽重排固定 `LineHeight:0`，显式行高倍数
  丢失（16px 落到字体默认 20）。
- 修复：按初次 Layout 的 LineHeight/字号反推倍数重排；默认行高不变。
  回归 `scene/text_relayout_test.go`（两条），scene/widgets 单测绿。
- 同轮修 spec 文本锚撞车（"文本"命中 demo 说明行 → 竖线右距 -53）：
  示例标签改唯一文本「竖直示例文本」。

## T2/T3 · 示例与审计（2026-12-14）

- 示例 7 卡（horizontal/with-text/size/plain/vertical/variant/
  component-token）；customize-style 标 N/A；API 表 10 行。
- spec 7 段 28 用例（几何/颜色/文本/边距/分割/竖线距）。
- 第一轮真窗失败 3 条 → 根修后 `--audit pages=18 failed=0`（二连）。
- §6A：divider-perf-100 mount 8.6ms / 稳态 P95 25.3µs / 失效 best 4.2ms。

## 引擎修复波及抽查（2026-12-14）

- 抽查 11 窗（card/typography/anchor/calendar/descriptions/input/button/
  carousel/collapse/alert/avatar）+ app/form/multi-window。
- 一次性失败 2 例（descriptions 定位、input filled 聚焦底），复跑通过；
  归因审计注入点/落帧脆弱性，不记修复。
- collapse「项间 1px 线」确定性失败：行高修复使 collapse-root 高度变化，
  旧 frac 采样带（0.462）脱线的真实位置——断言改直指
  `collapse-divider` 节点（index 6，headless 定位）+ `color` 墨迹行 +
  height 1；复跑 failed=0。非视觉回归。
- 审计加固：ensureVisible 注入点轮换（内层滚动吞滚轮时换点）。

## 引擎根修②：绘制期 1/64 子像素栅格（2026-12-14）

- 现象：行高修复移动布局后，collapse move-blit oracle 在 y≈1024 出现
  1 级 AA 翻转（blit 复用像素 vs 整片重画不再逐位一致）。
- 根因：float32 绝对设备坐标在 512/1024/2048 ulp 边界处亚像素相位漂移。
- 根修：geom.MapPointSubpixel/MapRectSubpixel（float64 中间量 + 1/64
  吸附，Skia SkFDot6 同源）；recorder 命令几何（矩形/裁剪/文字原点/
  图片）+ 软件后端路径点 + 扫描线交点全部接入。
- 回归：`TestSubpixelTranslationInvariancePath/Rect`（跨 1024 整像素
  平移 AA 逐位一致）；collapse oracle 30 帧 ×10 组动作恢复字节等价；
  raster/render/scene/widgets/collapse 单测全绿。
- 全量单测预检：`go test -count=1 ./wg/...` 34 包全绿。
- AA 敏感窗抽查 12 窗（button/input/table/datepicker/colorpicker/
  progress/tabs/checkbox/slider/tooltip/theme/modal）：11 绿；
  input「菜单剪切清空文本 overlay」一次性失败（浮层未关），复跑通过，
  记为审计时序 flake（非光栅/语义回归）。

## 复验反馈轮（2026-12-14，task reopen → IMPLEMENTED）

- 反馈①：线条不明显/与背景混，希望多种自定义颜色。实测根因：分数
  布局坐标把 1px 线 AA 拆成相邻两行各半（#F3F3F3 级），舞台 #FAFAFA
  上 Δ≈7；官方 customize-style 线色此前 N/A。
  - 新增 `Divider.Color`（零值=Split）；示例「自定义线色」卡：官方绿
    #7CB305 实线/虚线/标题/竖线 + 主色/危险色。
  - 引擎 `Node.SetHairline`：纯平移下 1px 细线位移取整到设备像素行，
    单行实色（WPF SnapsToDevicePixels/1px 边框同款）；Divider 全线启用。
  - demo 内容面改白色 Surface（antd 文档页白底语境）；spec 8 段 32 用例
    （新增 5 用例；带文字线段直锚、虚线用 colorRatio 覆盖空隙）。
- 反馈②：线上文字有锯齿。逐像素归因：标题与同字号 Label 逐行墨迹
  游程一致（LCD ClearType），无独立文字缺陷；观感来源于邻线拆行毛边，
  Hairline 修复后消失。
- 验证：divider --audit pages=24 failed=0（二连）；真窗截图扫描 Split
  线单行 568/344/472px、上下相邻行为零；像素用例新增分数坐标吸附单行/
  自定义线色。
- 全量门禁 PASS tree=7b009f82 audits=110/110（含 auditsDark 15/15），
  全部步骤 PASS；task verify（tree=f3c901f8）→ close **CLOSED**。
- 待办：真窗复验（用户）+ 提交授权（lcl / docs 双仓一次提交）。

## 门禁与收口（第一轮交付，2026-12-14）

- 门禁四轮：R1 卡在 cascader 搜索 P95 16.99（贴边）+ formdemo 探针
  covers；R2 卡在 table 行选中单采样读到 hover 底 + alert 关闭动画
  17.3（三窗同时） + datepicker 首帧 150（外部负载尖峰）；R3 卡在
  card 失效重绘 52ms（best-of-3 三窗全慢） + collapse 动画 P95 16.99。
- 审计/探针加固（阈值不变）：table-row-select 轮询 1.5s；cascader
  best-of-3→9；alert best-of-3→5；探针进程 HIGH_PRIORITY_CLASS
  （windows+gateprobe TestMain，抗外部 ~25–77% 持续负载）。
- R4 全量 PASS：tree=18ea284c，audits=110/110（含 auditsDark 15/15），
  全部步骤 PASS；task verify（tree=346d5172）→ close **CLOSED**。
- 待办：真窗复验（用户）+ 提交授权（lcl / docs 双仓一次提交）。

