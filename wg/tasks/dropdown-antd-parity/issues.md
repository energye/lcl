# Dropdown 已知问题登记

> 本任务按 antd 5.29.3 现有实现收口；实现/修复过程中发现的问题在此登记。

## OPEN

（暂无）

## CLOSED

- ~~DROPDOWN-CLOSE-NIL~~：`Close()` 调 `hide(nil)`，`hide` 直接解引用
  `ctx.Overlay` → 程序化关闭 panic/不可用。
  - 修复：show 保存 overlay Host 指针，`closeOverlay` 经保存宿主 Close；
    OnClose 统一复位 handle/timers/子面板。
  - 证据：`TestDropdownClickTriggerToggle`、`TestDropdownButton` 等多项
    `d.Close()`/`frame` 路径。
- ~~DROPDOWN-ARROW-LCD~~：箭头作为面板 Box 子节点（负 y 凸出）使面板
  `ReasonFilter` 离屏层 bounds 超出面板矩形 → `opaqueContent=false` →
  整个下拉面板文字退化为灰度 AA（发虚/锯齿）。
  - 修复：箭头改由面板外层 Stack 的兄弟定位节点绘制（面板 bounds 不变），
    面板阴影层 opaqueContent 成立；同时 Show 后按实际 `Placed().Placement`
    检测溢出翻转并重建箭头朝向。
  - 证据：`TestDropdownVisualArrowAndTextLCD`（箭头区域有 Elevated 像素 +
    面板文字子像素彩边），修复前该测试红。
- ~~DROPDOWN-VIEWPORT-FLIP-AUDIT~~：audit 中靠视口底部的 trigger 触发 bottom
  方向弹层时 antd/wg 都会 autoAdjustOverflow 翻到上方，spec 若写死方向会
  随滚动落点偶发失败。
  - 处理：审计 spec 对方向相关的全局断言使用相对面板不变式（箭头 x/
    尺寸/高度），方向/翻转矩阵由单测 `TestDropdownPlacements`/
    `TestDropdownArrowGeometry`/`TestDropdownAutoAdjustOverflow` 精确锁定。
  - 证据：light/dark `--audit` failed=0（pages=17）。
- ~~DROPDOWN-COMPACT-SHADOW-CORNERS~~（真窗复验反馈 1）：加载状态两个
  Dropdown.Button 右侧 “...” 按钮下方出现一条孤立短线。
  - 根因：`scene.recordBox` 硬阴影（Blur<=0）用 `max(Corners)` 的统一圆角
    画整个阴影矩形；组合按钮右钮分角圆角为 `0 6 6 0`（左下应直角），底影
    左下被错削圆，且 loading 左钮 opacity 0.65 使底影偏淡，右钮底影剩下
    一截孤立线。
  - 修复：`scene/paint.go` 硬阴影在 `BoxSpec.Corners != nil` 时改用
    `AddCornerRRect` 按分角半径（叠加 spread clamp）绘制阴影轮廓。
  - 证据：`TestDropdownButtonCompactShadowCorners`（右钮底影最后一行贴中缝
    2px 像素=ControlOutline 合成色；旧实现该处在圆角外为背景）。
- ~~DROPDOWN-SUBMENU-CLOSE-CHAIN~~（真窗复验反馈 2）：多级菜单鼠标移入
  三级菜单时整链自动关闭。
  - 根因：二级子面板 Leave 排定关闭定时器（path=父级），三级面板 Enter
    只取消自身 path 的关闭定时器，未取消父级关闭链；100ms 后父级
    `closeSubTree` 连同三级子面板一起关闭。
  - 修复：`cancelSubClose` 沿 `parentPathOf` 链取消当前及全部祖先 path
    的关闭定时器；子面板 Enter 调用它即取消父级关闭链（根 hideTimer 同帧
    亦被取消）。
  - 证据：`TestDropdownSubmenuPointerHandoffChain`（hover 默认触发 + 真实
    30ms 定时器逐级移入三级菜单，停留 180ms 仍保持 3 层，移出全部后关闭）；
    修复前该测试在三级停留后父链被关掉（count<3）。
- ~~DROPDOWN-COMPACT-LOADING-SHADOW-CONTRAST~~（真窗复验反馈续）：加载状态
  Dropdown.Button 右侧 “...” 按钮底投影比左侧 loading Submit 显得重、
  左右不是一体（左钮 opacity 0.65 把底投影一起冲淡，右钮保持满强度）。
  - 历史修复（**已收回**）：`DropdownButton.Build` 曾把右钮硬阴影 alpha
    同倍率（0.65）减淡。该处理不符合 antd 官方语义（官方 loading 只给左钮
    opacity .65，右钮投影保持 `ControlOutline` 满 alpha 0.1），且未触及
    “圆角处投影过多/像横线”的栅格根因；新反馈轮已删除 `softenCompactShadow`
    并在 `DROPDOWN-CORNER-SHADOW-AA` 用面积覆盖率根修。
- ~~LAYER-OPACITY-SUBPIXEL-SNAP~~（真窗反馈根因 1，引擎级）：离屏组
  （opacity<1）按整数设备像素放置且子层 origin 逐个取整；页面滚动/布局
  产生分数坐标时，加载态左钮（opacity 0.65 离屏层）被吸附到整像素，右钮
  直接绘制保留亚像素相位，导致右钮底缘相对左钮多出/错开约 1px，看起来像
  右侧 “...” 下一条线。
  - 修复：`composite/draw.go` 离屏缓冲对齐**全局设备像素网格**（floor 内容
    全局设备包围盒 - pad），子层按全局设备坐标减缓冲原点落入缓冲（`drawPicture`
    支持小数平移：S=1 用 OffsetBy 小数，S≠1 拆整数 dx/dy + frac/S），
    缓存键增 `PhaseX/PhaseY` 亚像素相位；`filter.go` 盒阴影/滤镜按节点局部
    原点在缓冲内的设备偏移（含 pad+相位）定位。
  - 证据：`TestOpacityGroupPreservesSubpixelPhase`（0.5 组透明与直接 0.5
    alpha 同几何逐行像素一致）、`TestDropdownButtonLoadingSubpixelAligned`
    （分数 y=8.55：左右按钮纵向像素范围/底影行一致）。
- ~~RASTER-SEMITRANSPARENT-PARTIAL-COVERAGE~~（真窗反馈根因 2，引擎级）：
  解析填充/圆角矩形对半透明画笔的分数覆盖率边缘把**已预乘**颜色又乘了一次
  `a/255`（a=coverage×alpha），导致投影/半透明形状的亚像素底边褪色成中性
  灰线（ControlOutline 蓝影底行 F1F6FA 被算成 F1F1F1）。
  - 修复：`raster/software/analytic.go` 新增 `premulCoverage`（预乘色只按
    覆盖率缩放；不透明 sa=255 保留旧整数运算逐位不变），`analytic.go`/
    `analytic_rrect.go` 全部分数覆盖混合点改用它。
  - 证据：`TestDropdownButtonLoadingSubpixelAligned` 第 2 段（亚像素底影
    行须保留蓝色调 B>R）；`go test ./wg/raster/... ./wg/composite` 全绿。
- ~~DROPDOWN-CORNER-SHADOW-AA~~（真窗反馈 3-1，引擎级）：加载状态 “...”
  按钮下边阴影在右下角圆角位置显得过长、在圆角上像一条横线。
  - 根因：`raster/software/analytic_rrect.go` 对圆角矩形按“行中心左右边界 +
    整行铺色”光栅化；圆角弧在近水平切线处同一像素行内的覆盖面积沿 x 连续
    衰减（底部一行弧宽从 √(2r−1) 收缩到 0），行中心离散化把弧内像素整块
    画成满覆盖率，于是圆角底行被填成直边横线（投影/填充/描边同病）。此外
    前期 `softenCompactShadow` 把右钮投影 alpha 压到 .65，与 antd 官方
    loading（仅左钮 opacity .65，右钮投影满 .1）也不符。
  - 修复：`analytic_rrect.go` 圆角盒内像素改四分之一圆-矩形交集**解析面积**
    覆盖率（等比缩放；中心 SDF 距边 >0.75px 直接满/空，仅弧邻域求解析式；
    描边=外/内圆角面积差；非等比缩放或圆角盒重叠才 8×8 采样兜底；非圆角段
    仍走整行快路径；首版 8×8 采样虽修复画质但令 100 实例 drawer 探针首帧
    超时，故收敛为解析式）；删除 `dropdown_button.go` 的 `softenCompactShadow`，
    右钮恢复 antd 原始满 alpha 投影。
  - 证据：`TestAnalyticRRectCornerCoverage`（圆角区域 vs 64×64 面积 oracle
    最大偏差 ≤0.06，底行部分覆盖像素≥4；旧行中心算法该处整块满覆盖）、
    `TestDropdownButtonCompactShadowCorners`（normal/loading：左/右底影
    期望 factor=1/1 与 0.65/1）、`TestDropdownButtonLoadingSubpixelAligned`
    （分数 y=8.55：左钮底影比右钮淡、左右底影均保留蓝色调）；4× 对照官方
    antd 加载按钮截图逐行阴影一致（E1EFFA 与 E9F3FA 底行渐变）。
- ~~DROPDOWN-INTERACTION-FULL-REPAINT~~（真窗反馈 3-2，引擎级）：鼠标移入
  移出触发按钮、弹出下拉菜单、菜单项移入移出过程中出现卡顿；确认触发了
  整屏重绘（800×600 测例每帧 damage=480000，未改动页重建根组件）。
  - 根因 1：`Button` 未注册 `onHoverVisual`，`tapHandler` Enter/Leave 走
    `MarkDirty()` → 根组件整树重建 → 整页节点换新/整屏重绘。
  - 根因 2：`overlay.Host.rebuild` 每次 `RemoveAll()+Add` 并把根/内容
    `SetSize2/SetStackPosition`，把场景树标成布局脏；Container
    `needLayout` 分支直接 `InvalidateAll`；弹层 Show/Close 永远整屏重绘。
    `SetFixedSizePaint/SetStackPositionPaint/MarkNeedsPaint` 在浮层根/首次
    定位内容上还制造了整窗自身脏与原点 0,0 的假旧位置伤害；`DirtyRect` 对
    子树外溢（下拉箭头）覆盖不足。
  - 修复：
    - `widgets/button.go` + `icon.go`：Button 自身快照 `styleFor` 并注册
      `setHoverVisual` 原地改 Box/边框/Shadow/文字色/图标色（Icon 绘制期
      读 `ic.Color`），保留 Dropdown.Button 分角圆角；hover 不重建根树。
    - `overlay/host.go` + `scene/node.go`：浮层根改 `SetLayoutBoundary` +
      `ReplaceChildrenPaint` 增量换子表、`SetFixedSizeSilent` /
      `SetStackPositionPaintFresh` 纯绘制落位；Host 各入口按射线/子树
      `SubtreePaintBoundsInRoot`（含阴影 3σ/effect/越界箭头）记录旧∪新伤害，
      不再冒泡布局脏。
    - `container.go`：场景伤害独立于 `sceneDirty.Any()` 分支，即使只有
      `requested` + 局部 damageRects 也只 `comp.Invalidate(局部)`；
      `PaintBoundsInRoot` 补 3σ 模糊与 effect 外扩，移动类 API 记录子树
      旧/新外溢伤害。
  - 证据：`TestDropdownInteractionLocalDamage`（600 节点重页 800×600：
    触发按钮 hover/Show/菜单项 hover/Close 全程根 Build 次数=1；hover 帧
    DamageArea≤20000、Show/Close ≤120000 且 bbox 局部；关闭后底层采样
    像素逐点恢复原值）；`TestButtonHoverInPlaceVisual`（底色 Primary→
    PrimaryHover/文字图标同步，节点身份不变、根重建=1）；
    `TestDropdownButtonHoverPreservesCorners`（hover 后分角圆角保持）；
    实测重页 hover 帧 damage 17689px²（整屏 480000 的 3.7%），对比修复前
    480000px²。
