# Collapse antd 对齐 · 问题清单

> 状态图例：OPEN=未修复；CLOSED=已修复（附证据）；WONTFIX=官方语义非缺陷或超范围（D1）。

（暂无 OPEN。）

## CLOSED

- CLOSED-01 无根容器（每面板独立描边圆角 + Space.XS 间隙，官方=整组
  1px 描边圆角容器 + 项间 1px 线）：根 Box（SurfaceSunken/Border 1/
  Radius 8）+ padding 1 + 项间线 + 末项内容底角 8。证据：TestCollapseGeometry、
  TestCollapseLastContentCorners、像素用例、audit 根色/描边 Δ0。
- CLOSED-02 表头 36 高、Space.MD 内距、▸/▾ 字符箭头（TextMuted 12）：
  表头 46（padding 12/16 + 22 行盒 + flex-start）、icon 盒 24×22、箭头
  Icon{right} 12×12 色 Text、展开旋转 90°。证据：audit 表头 46/箭头 12×12@17、
  TestCollapseGeometry。
- CLOSED-03 Open/OpenSet/OnChange(int) 非 antd 语义（默认单开）：
  Accordion（默认 false=多开）/ActiveKeys []int（数组序=激活先后）/
  OnChange([]int)；点已开项全收、手风琴独占。证据：TestCollapseDefaultMulti/
  Accordion/ActivationOrder、spec 回显 [0 1]→[1]。
- CLOSED-04 无展开动效、无键盘切换：0.2s 高度+透明度 + 0.3s 箭头 transform
  （Controller+Ticker，动画期零整树 Build）；表头 Tab 聚焦 + 仅 Enter。
  证据：TestCollapseAnimation/ContainerAnimation/KeyboardEnter、ReduceMotion。
- CLOSED-05 表头 hover 无视觉却整树重建：setHoverVisual 空回调零重建。
  证据：TestCollapseHoverNoRebuild。
- CLOSED-06 审计 text 锚撞车：文档 What 段落先命中 "ActiveKeys" → 断言读到
  说明文字（首跑 failed=2）；改用唯一子串 "ActiveKeys ="。证据：audit 27
  findings 全 PASS。
- CLOSED-07 标题受限宽重排丢行高选项（行盒回退字体默认，46 不稳且审计
  droppedInput 32）：排版宽钉死自然宽（Avatar 手法）。证据：audit 表头 46、
  droppedInput=2。
- CLOSED-08 **（用户反馈）表头宽度收缩**：文档舞台横向收缩容器 + 根未声明
  块级宽度 + 标题 FlexTight 在无内容驱动时收缩到最小宽，收起后标题被裁。
  修复：根 `SetFillWidth(true)`；标题改 FlexTight 增长（extra/末尾图标靠右）；
  示例 `doc.StageWidth` 定宽包装；spec 增「根撑满舞台宽 936」「开合后表头宽
  ≥900」断言。证据：audit 根宽 936、表头宽断言 Δ0；TestCollapseFillWidth。
- CLOSED-09 **（用户反馈）官方 demo/API 覆盖不足**：仅有 2 demo/5 API 行。
  实现 Size（38/57.14 档）/Borderless/Ghost/Carded（wg 扩展）/ExpandIcon/
  ExpandIconPosition/Collapsible + 面板级 Extra/ShowArrow/Collapsible；
  官方 demo 全集 10 卡 + API 12 行。证据：audit 10 卡 47 用例 68 findings
  全 PASS；TestCollapseSizes/IconEnd/ShowArrowFalse/ExtraDoesNotToggle/
  CollapsibleModes/Variants/ExpandIconCustom + 3 组像素。
- CLOSED-10 变体实例漏设 Borderless 被 tol 1 掩盖（内容顶 47 vs 46）：
  无顶线断言 tol 收紧 0.5；borderless 顶缘/项线恢复严格断言（colorRatio）。
  证据：audit 顶缘 #FAFAFA Δ≤4、项线占比 0.25。
- CLOSED-11 **（用户反馈）动效期文字变粗 + 卡顿（缓存失效链）**：
  ① 内容盒逐帧改尺寸 → 层位图尺寸逐帧变化、缓存全 miss、每帧重栅格化
  白底+文字；② `SetOpacity` 递增视觉签名（参与层缓存键）→ 透明度逐帧
  变化同样使缓存全 miss。修复：`SetOpacity` 改仅合成属性脏（不递增签名）；
  动效结构改为「内容盒固定自然高（keepSize 定位子）+ 外层裁剪盒动画高度」。
  证据：`TestOpacityDoesNotBumpSignature`、
  `TestOpacityChangeKeepsLayerRasterCache`、动效帧逐像素偏差 ≤2 级
  （DPI 1/1.25/1.5）、`TestCollapseAnimation/ContainerAnimation`。
  （真窗文字观感待用户复验确认；剩余整片重画见 OPEN-01。）
- CLOSED-12 **（用户反馈，OPEN-01 → 已修复）动效帧整片重画**：按用户拍板
  实施收窄版 B「布局刚性平移 blit」——场景 `moveTo`/`TakeRigidMove` 判定
  顶层刚性平移（同轴同整数位移、子树像素级静止、无越界装饰；旧可见区按
  祖先裁剪收口），容器搬移已呈现像素、只重画暴露条带与变化矩形；
  非整数位移/含阴影/结构变化回退全量；`DisableMoveBlit`/`WG_MOVE_BLIT=0`
  A/B 开关。Collapse 动效高度量化到整数 DIP。证据：`TestTakeRigidMove*`、
  `TestMoveBlitPixelEquivalence/FallbackWithShadow`（逐帧整缓冲字节等价）、
  真页 `TestCollapseMoveBlitOracle`（42 帧命中、逐帧等价）；真页稳态帧
  1080p 8.0→5.2ms、1440p 13.3→8.2ms（逐帧 4–9ms）。
- CLOSED-13 **（用户反馈）嵌套面板：内层关闭再展开后子面板下半被父内容
  遮挡，重折/重展父面板才恢复**：内容盒高度是 Build 快照（`SetSize2(w,
  natural)`），内层开合动画只改内层裁剪盒、不重建父级，父自然高过期。
  修复：内容盒宽钉死/高随内容（`SetWidth` + keepSize 无界测量），外层
  裁剪盒静止态 `SetHeightAuto()`（新增 `scene.Node.SetHeightAuto`）、
  动画期固定高度并按内容实测高兜底。证据：
  `TestCollapseNestedContentTracksInner`（内层重开后外层内容盒/裁剪盒
  自动回满）、官方 demo 嵌套节几何 Δ0。
- CLOSED-14 **（用户反馈）borderless/carded 折叠动效中内容文字变粗，
  结束后恢复 →（复验后收口见 CLOSED-16）**：ClearType 三通道掩版画进透明
  离屏组层，alpha 取逐通道最大覆盖率（≥灰度均值），组透明度合成后发深
  发粗。按 Skia/Chromium 语义修复：`composite.TextPainter.PaintText` 增加
  `opaqueDest`（根帧 true / 离屏组层 false），字形键与平台掩版接口增加
  gray 维度，Windows 走 `NATURAL + ALIASED_1x1` 灰度 AA。证据：
  `TestPaintTextGrayOnTransparent`（透明目标彩边 0、不透明目标有彩边）、
  `TestPaintTextGrayFlag`、`TestTextOpacityLayerUsesGrayAA`。
- CLOSED-16 **（用户复验反馈，CLOSED-14 收口）动效期文字变细**：
  透明层禁 LCD 后，动效期字形与静止态 ClearType 不同（变细）——组透明度
  动画必然二选一（LCD 进透明层发粗 / 灰度 AA 变细，单 alpha 无法表达
  逐通道覆盖率）。最终按桌面展开器语义（WPF Expander / Qt）**移除内容
  透明度渐变，只做高度裁剪动画**：文字全程在不透明目标上按 LCD 绘制，
  动效帧与静止态逐像素一致；同时省掉动画面板的离屏缓冲。证据：
  `TestCollapseAnimationTextStable`（borderless/carded/bordered 动效后段文字顶端
  整行与落定帧逐字节相等）、`TestCollapseAnimation`（内容不透明度恒 1）。
  代价：官方 height+opacity 的 opacity 段不实现（已知差异第 10 条）。

- CLOSED-15 **（用户反馈）自定义面板展开态 “−” 图标空白（“+” 正常），
  滚动/局部重绘后出现**：水平单笔画路径包围盒零高，`geom.Matrix.MapRect`
  对 `IsEmpty`（含退化）矩形返回原点 `ZeroRect`，平移丢失 → 描边设备
  矩形落在原点被视口裁剪丢弃。修复：`MapRect` 只对 Min>Max 的反向矩形
  返回空，退化矩形照常映射。证据：`TestMatrixMapRectDegenerate`、
  `TestStrokeDegenerateBoundsKeepsTranslation`、端到端
  `TestCollapseMinusIconAfterScroll`。


## WONTFIX（超范围，如实标注）

- destroyOnHidden/forceRender、items classNames/styles、字符串 key、
  component-token demo（无组件级 token 体系）。
- 表头 :focus-visible 焦点轮廓（D7）。
- 受控双通道（activeKey + onChange 外部回写）：wg 直接字段 ActiveKeys（D2）。
- 关闭后保留隐藏内容 DOM（antd 首次展开后）：wg 每次关闭移除（D8）。
- 长标题换行（antd 表头文本可换行）：wg 标题单行钉自然宽。
- 自定义 ExpandIcon 旋转过渡（函数按状态自绘）；collapsible=header 图标
  不单独占 Tab 焦点；carded 为组级扩展（官方可逐项任意 CSS）。
