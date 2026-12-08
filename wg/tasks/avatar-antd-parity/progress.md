# Avatar 对齐 · 进度

## T0 · 规格冻结与现状基线（2026-12-07）

**基线**

- `go test ./wg/widgets -run 'TestBadgeTagAvatar' -count=1` → ok（0.14s）。
- `go run ./wg/examples/avatar --audit` → `pages=3 elements=0 failed=0 droppedInput=0`。

**官方语义核对（源码 + 5x.ant.design 计算样式）**

- 默认色：`avatarBg=colorTextPlaceholder`（暗色站点实测 rgba(255,255,255,.25)）、
  `avatarColor=colorTextLightSolid`（#FFF）→ **历史台账「灰底 #F0F0F0+深字」错误**，本轮勘误。
- 命名尺寸：large=40 / default=32 / small=24（controlHeight LG=40）。
- 字号实测：lg 文字 14px；32 图标 18px；lg 图标 24px；sm 图标 14px；
  数值 64 图标 32px；数值 14 图标 7px；数值 40「USER」18px + transform
  scale(0.727273)=32/44——完整文本不截断，按 (size-2×gap)/文字宽 缩放。
- 方形圆角：数值 64→6、lg40→8、默认 32→6、sm24→4；组内头像
  border 1px（暗色站点 rgb(20,20,20)=colorBgContainer 系），相邻 -8 重叠；
  尾项 +N 走普通头像文字；max.popover 内容为隐藏成员。
- 官方 demo 清单：basic/type/dynamic/badge/group 为实现范围；
  responsive/fallback/toggle-debug/component-token 标注 N/A（见 plan D11）。

**能力确认**

- 复用：theme.TextPlaceholder/OnPrimary/Surface、scene.Transform +
  geom.ScaleUniform（嵌套/圆角缩放已有合成层语义）、render.ClipRRect、
  controlBase.tapHandler、Dropdown hover 浮层机制（uiTimer+内容 Enter 取消）、
  BuildContext.Inherited（作用域需要克隆 ctx 局部包装，容器级 SetInherited 不动）。
- overlay 内容节点可被审计定位（dropdown spec 先例：hover→overlay+text）。

**产出**：plan.md / coverage-matrix.md / issues.md 建立；parity 行改「部分」。

## T1–T2 · Avatar 核心重写 + 形状/图片/图标（2026-12-07）

- 新增 `AvatarSize`（Unset/Small24/Default32/Large40）、`AvatarShape`
  （Unset/Circle/Square）、`Gap`、`OnClick`；删除 `FullText`。
- 尺寸解析：自身数值 > 自身预设 > 组上下文 > 默认 32；字号双通道：
  命名文字 14/图标 14·18·24，数值文字 18/图标 size÷2。
- 文本完整渲染 + gap 缩放：`(size−2×gap)/文字宽` 包
  `scene.Transform(ScaleUniform)` 绕中心；排版宽度钉死自然宽防父级
  有界约束换行。
- 颜色：默认 TextPlaceholder #BFBFBF 底 + OnPrimary #FFF 字；图片按
  形状裁剪 + 1px border-box 内缩；组内图片画 1px Surface 环带。
- 方形圆角 6/8/4（数值恒 6）；OnClick 走 tapHandler（无 hover 视觉，
  setHoverVisual 空回调防 hover 重建）；头像节点 HitOpaque（Tooltip/
  尾项处理器依赖命中路径——DeferToChild 实测收不到事件）。
- 单测：`TestAvatarSizeAndFont/TextScale/Colors/Shape/Priority/OnClick`
  全绿；视觉像素：`TestAvatarVisualDefaultColor/Square/Image/GroupBorder`
  （组边框 1px 环带亚像素相位 ~94% 白，容差 12）。

## T3–T4 · AvatarGroup + max 浮层（2026-12-07）

- `Children []ui.Widget`（官方 children 组合）；组作用域经局部克隆
  BuildContext.Inherited（`avatarCtxKey`）；−8 负左边距重叠（x 序列
  0/24/48 实测）；组内 1px colorBorderBg 边框。
- Max 截断 + "+N" 尾项（MaxColor/MaxTextColor）；hover 默认浮层
  （Enter 显示、Leave 100ms 延迟、浮层 Enter 取消）+ click 模式
  （DismissOutsideClick|KeepAnchor 自身 toggle）；浮层白卡 12 内距/
  圆角 8/次级阴影/min 177；隐藏成员继承尺寸/形状、无组边框。
- 单测：重叠/上下文/截断/hover 浮层（overlay count=1、隐藏成员 2、
  继承 32、无边框、离开关闭）/click toggle 全绿。

## T5 · 示例与 spec 重写（2026-12-07）

- 官方 5 demo：基本（圆/方 × 64/large/default/small/14）、类型（图标 U
  USER@40 图片×2 自定义浅底 绿底）、自动调整字符大小（ChangeUser/
  changeGap 循环）、带徽标（Badge count/dot 包裹方形）、Avatar.Group
  （基础组/max 尾项样式/large/点击浮层/方形组）。
- spec 5 段 25 用例；`--audit pages=8 elements=0 failed=0 droppedInput=0`。
- **审计框架修复**：colorRatio 轮询复用首拍采样矩形，滚动动画未落定时
  采样整体偏出目标（深处头像偶发 0.167 实证）——改为每轮重新定位取
  rect（`wg/examples/internal/audit/spec.go`）。
- 采样教训：方形 32 头像 6px 圆角 + 1px 白边框下，角部 [0.02,0.02,
  0.1,0.1] 区域纯填充仅 ~17%——改采左下内侧 [0.12,0.55,0.12,0.18]。

## T6–T7 · 文档与 §6A（2026-12-07）

- parity Avatar 行重写为「对齐」；「第十九轮」默认色结论勘误
  （colorTextPlaceholder+#FFF 源码/实测复证）；轮次总结 + 对齐卡
  `alignment-cards/avatar.md` + coverage-audit + README 同步。
- 探针 `avatar-perf-100` 注册：100 实例（图标/文本缩放/方形/图片混合
  + 组）mount≈6.8ms、浮层开同步落位、稳态/失效重绘达标。

## 反馈修复轮 · 真窗复验 3 项（2026-12-08）

**反馈 1：changeGap 点了没效果**——组件正确：headless 像素实测
Edward@large40 gap 4→3→2→1 白色墨迹 55→58→70→81 px、墨迹宽 30→36 px
（Transform 缩放渲染生效，与 (size−2×gap)/文字宽 公式一致）。短文本
（U/Lucy/Tom 在 40px 内）不需要缩放，gap 无可见变化——antd 同语义
（其 demo 也仅 Edward 可见）。处理：demo Note 注明「gap 效果切到
Edward 可见」。

**反馈 2/3：带徽标的头像位置不对、圆点/数字位置不对**——根因
**Badge.Build（display.go）**：包裹形态在 Build 期读取 `child.Size()`/
`badge.Size()`，此时尚未布局（=0）→ 容器退化为 16×16 兜底、角标
落点 `(16−bw*0.4,0)` 偏到盒中点（头像 32/40 时整组错位；行内占位
也按 16 宽，破坏 demo 行距）。修复：定位前 `Layout(Unbounded)` 实测
子元素与角标自然尺寸；角标位置改官方 5.29.3 语义
`absolute top:0 right:0 translate(50%,-50%)`（中心=子元素右上角，
原 0.4 系数近似一并替换）。
- 单测：`TestBadgeWrapCorner`（容器=子元素 40×40/32×32；数字/圆点
  中心 = 右上角 (40,0)/(32,0)，±0.5）。
- avatar spec「带徽标的头像」补 3 例：容器 32×32、数字角标中心在
  右上角（Danger 红采样）、圆点中心在右上角；`--audit failed=0`
  （28 用例）。badge/card 示例审计回归全绿。
