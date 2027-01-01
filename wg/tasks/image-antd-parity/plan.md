# Image antd 6.7.5 现有实现对齐 · 组件开发计划

> 状态：进行中（T0 基线冻结）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/image.go`（Image 缩略图/占位/cover）、新增
> `wg/widgets/image_preview.go`（Image/ImageGroup 共用预览会话与全部交互）、
> 新增 `wg/widgets/image_placeholder.go`（progress 占位水墨/进度条）、
> `wg/widgets/imagegroup.go`（ImageGroup → antd Image.PreviewGroup）
>
> 关联：`wg/render/image.go`（真实图片解码助手）、`wg/overlay/host.go`
> （FocusTrap=false 焦点域不循环）、`wg/examples/image/{main.go,spec.json,assets/}`、
> `wg/widgets/image_test.go`、`wg/widgets/image_visual_test.go`（新增）、
> `wg/internal/gate/probes/image_antd_test.go`（新增）、`wg/gate.probes.json`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/image.md`（新增）、`wg/examples/README.md`
>
> 基准：**antd 6.7.5** `components/image/{index.tsx,PreviewGroup.tsx,Progress.tsx,
> hooks/*,style/*,index.zh-CN.md,demo/*}` + `@rc-component/image@1.10.1`
> （es/Image.js、es/Preview/*、es/hooks/*、es/common.js）+ 本地 UMD 实测
> `.cache/antd-image/umd/{measure.html,out.json}`（2026-12-28，antd 6.7.5 dist +
> React18 + dayjs + reset.css，无头 Edge）。democ 源与文档副本在
> `.cache/antd-image/` 与 `.cache/rc-image/pkg/package/`。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/image.go` / `imagegroup.go`（现状：内存位图 + 自创 Radius=4 +
   FallbackText 中文占位 + 居中面板预览 + 4 项工具条 + ImageGroup 循环切图）；
3. `wg/examples/image/{main.go,spec.json}`（旧 3 卡 6 用例，合成渐变图）；
4. 官方源码缓存（`.cache/antd-image`、`.cache/rc-image/pkg/package/es`）。

### 官方 UMD 实测基线（antd 6.7.5，light；viewport 1256×793）

tokens（getDesignToken）：`colorBgMask rgba(0,0,0,.45)`、`colorTextLightSolid #fff`、
`marginSM 12`、`paddingSM 12`、`paddingLG 24`、`margin 16`、`marginXL 32`、
`fontSizeIcon 12`、`fontSize 14`、`zIndexPopupBase 1000`、
`colorBgContainerDisabled rgba(0,0,0,.04)`、`borderRadiusXS 2`、
`motionDurationSlow .3s`、`motionEaseOut cubic-bezier(.215,.61,.355,1)`。

- 缩略图 `.ant-image`：`position:relative; display:inline-block`，无默认圆角/无默认底色；
  `width` prop 设根宽，`height` prop 设根高+img 高；img `width:100%; height:auto`，
  仅宽时按位图比例定高（300×200 → 200×133.33），仅高时按比例定宽，无尺寸时自然尺寸。
- Cover `.ant-image-cover`：`position:absolute; inset:0; display:flex; align-items:center;
  justify-content:center; color:#fff; background:rgba(0,0,0,.3); cursor:pointer;
  opacity:0; transition:opacity .3s`；`:hover/:focus-visible` → opacity 1；
  top 变体 `inset:0 0 auto 0`（高随内容，文本行 16.09），bottom `inset:auto 0 0 0`；
  center 全铺。`cover={false}` 不渲染 cover（根无手型光标）。
- 预览 `.ant-image-preview`：`position:fixed; inset:0; z-index:1080`（wg = BandModal）；
  mask `inset:0; background: rgba(0,0,0,.45)`；body `inset:0; flex center;
  pointer-events:none`（子项 auto）；img `max-width:100%; max-height:70%`，
  自然尺寸 300×200 → 居中 (478,296.5) 300×200；transform
  `translate3d(x,y,0) scale3d(flipX?-s:s, flipY?-s:s, 1) rotate(r)`，
  过渡 `transform .3s cubic-bezier(.215,.61,.355,1)`。
- 关闭钮 `.ant-image-preview-close`：42×42 圆（padding 12 + 图标 18），top 12 / right 12，
  bg `rgba(0,0,0,.1)`（= colorBgMask setA(.1)），hover `.2`，图标白 18。
- 切换钮 `.ant-image-preview-switch`：42×42 圆，left/right 12、垂直居中；
  disabled 时 bg 透明、不可点、颜色 white .25（previewOperationColorDisabled）。
- footer `.ant-image-preview-footer`：absolute bottom 32、水平居中；flex column；
  gap 16；color white .65（previewOperationColor）；单图高 42（仅动作条）；
  多图高 74.09（进度 16.09 + gap 16 + 42）；bottom 32。
- 进度 `.ant-image-preview-progress`：14px 行高 16.09，文案 `"1 / 3"`（斜杠两侧空格），
  1-based current；`countRender(current, total)` 传入的 current 也是 1-based。
- 动作条 `.ant-image-preview-actions`：高 42、padding `0 24`、radius 100、
  gap 12、bg `rgba(0,0,0,.1)`、font-size 18；默认 6 钮顺序：
  `flipY, flipX, rotateLeft, rotateRight, zoomOut, zoomIn`，每钮 42×42（padding 12 + icon 18）；
  默认色 white .65，hover white .85，disabled white .25；初始 zoomOut disabled
  （scale<=minScale），zoomIn 在 scale===maxScale 时 disabled。
  图标：swap(rot90)/swap/rotate-left/rotate-right/zoom-out/zoom-in。
- 占位 `.ant-image-progress-wrapper`：inline-block relative overflow hidden，
  圆角继承，底 `colorBgBase`（light #fff），5 层水墨径向渐变（ink1 3s / ink2 5s 延迟 -1s /
  ink3 3.5s 延迟 -2s / ink4 4.5s 延迟 -3s / ink5 5.5s 延迟 -2.5s）；
  content absolute top50% 全宽 padding-inline 24 居中，字号 14 色 colorTextSecondary(.65)；
  rail（有 percent 时）宽 100% 高 6、margin-top 12、底 `rgba(255,255,255,.5)`、radius 2、
  填充 50% → 第 2 行 indicator margin-top 8 文本 `50%`；无 percent 时 content 高 0；
  progress.render 存在时用其返回替换默认内容。
- fallback：`src` 无效且有 fallback → img src 换 fallback，根加 `ant-image-error`；
  尺寸仍按 width/height。`placeholder` 自定义节点 + 无 src → progress-wrapper
  （水墨+节点居中），`{progress:...}` 恒走 progress-wrapper（与 src 无关）。

### 决策（冻结）

- **D1 真实图片（用户明确要求）**：沿用 wg 宿主注入位图约定（`Src image.Image`），
  同时在 `wg/render/image.go` 增加 `DecodeImage(io.Reader)` 与
  `LoadImageFile(path)`（注册 PNG/JPEG/GIF 解码）；示例用 go:embed 真实官方
  demo 图片（缩压后的真实照片/PNG），经 `render.DecodeImage` 解码显示；单测覆盖
  真实 PNG/JPEG 字节解码→Image 渲染。组件不做网络/文件 IO。
- **D2 API 领域模型**：官方 props 逐项映射（见 `coverage-matrix.md`）：
  - `Image.{Alt,Width,Height,Radius(扩展),Src,Fallback,Placeholder,PreviewSrc,Loading,OnError}`
  - `Preview *ImagePreview`（`Preview: nil` = antd 默认 true；`Image.NoPreview bool` 对应
    `preview={false}`，等价于内部禁用；旧 `Preview bool` 删除）
  - `ImagePreview` 统一承载 PreviewType/PreviewGroupType 字段：
    `Open *bool`、`Visible *bool`（deprecated alias）、`OnOpenChange func(open bool, current int)`、
    `OnVisibleChange func(visible, prev bool, current int)`、`Src image.Image`（单图预览源 =
    preview.src，实际放 Image.PreviewSrc 以便 group items 各自携带）、`Cover ui.Widget`、
    `CoverPlacement`、`HideCover bool`(cover=false)、`CloseIcon string`、`HideClose bool`、
    `ActionsRender func(original ui.Widget, info ImageToolbarInfo) ui.Widget`、
    `ToolbarRender`（deprecated alias，ActionsRender 为空时生效）、
    `ImageRender func(original ui.Widget, info ImageRenderInfo) ui.Widget`、
    `Mask *ImageMask`（Enabled/Blur/Closable，nil=enabled+closable）、`FocusTrap *bool`、
    `MinScale/MaxScale/ScaleStep`、`Movable *bool`、`Wheel *bool`、
    `OnTransform func(ImageTransform, ImageTransformAction)`、
    group 专属：`Current *int`、`OnChange func(current, prev int)`、
    `CountRender func(current, total int) string`、`OnOpenChange` current=当前索引。
  - `ImageGroup.{Thumbs []*Image,Gap,Items []*Image,Fallback image.Image,Preview *ImagePreview,
    NoPreview bool,Tokens *ImageTokens}`；`Items` 非空时预览项来自 Items（相册模式），
    否则来自可预览的 Thumbs（`NoPreview`/preview=false 的排除）；旧顶层 `OnChange` 删除，
    统一 `Preview.OnChange`。
  - `ImageTokens{PreviewOperationSize,PreviewOperationColor,PreviewOperationHoverColor,
    PreviewOperationColorDisabled,ProgressAnimationDuration}`；zIndexPopup 映射 BandModal
    （逐浮层数值 N/A，同 Drawer 先例）。
- **D3 占位模型**：`Placeholder *ImagePlaceholder`：
  - `ImagePlaceholder{Node ui.Widget, Progress *ImageProgress}`；
  - `ImageProgress{Percent *float32, Render func(progress ui.Widget, percent int) ui.Widget}`；
  - 判定按 antd 6.7.5 index.tsx/Progress.tsx：`Progress != nil` → 恒渲染 progress-wrapper
    （percent 有值→rail+indicator；Render 非空→调用 Render(railOrNil, percentValue)；
    否则仅有水墨背景）；`Node != nil && Src==nil` → progress-wrapper + content=Node；
    `Node != nil && Src!=nil && Loading` → 图片根 + 绝对覆盖占位节点（`.ant-image-placeholder`）；
    其它 → 正常图/fallback/破损态。`Loading` 是 wg 扩展（宿主注入已解码位图时表达加载态）。
- **D4 破损/fallback/onError**：`Src==nil` 且无占位 → error 状态；`Fallback != nil` 显示
  回退图（尺寸同 width/height）；无 Fallback 用中性破损占位（Alt 文本或 picture 图标，
  浏览器 broken img 的 wg 等价），删除旧自创 `FallbackText` 中文文案；`OnError func()`
  每次进入 error 状态触发一次（Src 恢复非 nil 重置）。
- **D5 预览会话**：单图与组共用 `previewSession`（新文件 image_preview.go）；overlay
  Entry：BandModal、AnchorNone+PlacementCenter、Size=当前视口、Modal=true、
  **NoMask=true**（遮罩由内容根自绘：可 mask=false、可 mask clicoclosable；内容根铺满视口
  保证阻断穿透）、TrapFocus（FocusTrap=false 时新增 `Entry.FocusEscapable` 创建不循环
  焦点域）、DismissEsc；内容根 `image-preview` 为可聚焦节点（箭头键分派目标）。
- **D6 预览布局几何**：照 UMD 实测（上文）；预览图自然尺寸按 maxW=vp.W、maxH=vp.H*0.7
  等比缩小（不放大），居中；transform 以图像中心为支点；全视口 Stack 绝对定位。
- **D7 变换语义**（照 rc-image）：
  `{X,Y,Rotate,Scale,FlipX,FlipY}` 初始 `0,0,0,1,false,false`；
  缩放围绕视口中心（按钮/双击默认）或鼠标点（wheel），公式 `x' = x + (r-1)*(x-u)`
  （u=视口中心到基图中心偏移；实测与 rc-image 一致）；钳制 [MinScale,MaxScale]（默认 1/50）；
  缩放回 1 且图小于视口时 x,y 归 0；滚轮 `ratio=1+min(|dy|/100,1)*scaleStep`，向下取倒数；
  双击：scale!=1 复位 {x:0,y:0,scale:1}（保留 rotate/flip），否则按 1+scaleStep 放大；
  拖动 movable 时移动，抬起按 `getFixScaleEleTransPosition` 回弹；rotate ±90 累加；flip 切换；
  reset 全复位；关闭复位（action 'close'）；切图复位（action 'prev'/'next'）；`OnTransform` 每次变化触发。
- **D8 组切换**：**线性不循环**（边界按钮 disabled、键盘 ←→ 同样边界）；点击缩略图打开定位到该
  索引（keepOpenIndex）；受控/程序打开回 0（或 Current 受控）；`OnChange(next,prev)`；
  `Current()` 返回当前（受控优先）；`CountRender` 收 1-based current；prev/next 箭头按钮
  `image-prev`/`image-next`，仅组且 count>1 显示。
- **D9 动效近似**：cover 淡入、preview 淡入/缩放、占位水墨动画：
  - 占位水墨用 5 层径向渐变 + 周期相位（Ticker 仅可见时登记，静态无占位零开销）；
  - cover hover 即时切换（不跑 0.3s 过渡；与 wg 其他 hover 过渡口径一致，入对齐卡如实注明）；
  - preview 打开/关闭即时（不跑 fade/scale 0.3s；位移过渡即时）；预留后续优化。
- **D10 mask.blur（反馈轮更新）**：已实现（原记 OPEN-IMG-BLUR 已关闭）。引擎新增
  `Canvas.BackdropBlur`/`OpBackdropBlur`/`Node.SetBackdropBlur` + 软件后端 backdrop 卷积；
  遮罩 blur=true 时 sigma=4DIP，背景真实模糊；另修复 `OpDrawImage` 旋转/翻转矩阵像素采样
  与预览视口实时/窗口 resize 同步。
- **D11 N/A 边界（用户规则）**：仅 CSS 类/DOM 类属性与富 Node 记 N/A：
  `className/rootClassName/prefixCls/style/wrapperStyle/classNames/styles`（CSS）；
  img DOM attrs `crossOrigin/decoding/draggable/loading/referrerPolicy/sizes/srcSet/
  useMap/fetchPriority/role/tabIndex/aria-*/onClick/onKeyDown`；`getContainer`（DOM 挂载）；
  `forceRender/destroyOnClose`（6.7.5 已移除）；富 ReactNode 以 `ui.Widget`/string/图标名/
  枚举映射（不是 N/A）；`items` 字符串 URL → `*Image`（宿主位图）。
- **D12 热点与性能**：缩略图静态 Build 无大计算；cover hover 由 controlBase hover 驱动；
  preview 高频拖动/滚轮直接 `SetTransform` + 请求帧（不整重建）；按钮点击/切图用
  `panelCtx.RefreshSlot()` 局部重建；占位 Ticker 可见性门控；§6A 100 实例探针。
- **D13 示例**：官方 17 demo 逐条映射（basic/placeholder/fallback/preview-group/
  preview-group-visible/previewSrc/controlled-preview/toolbarRender/imageRender/mask/
  style-class(N/A)/preview-mask/coverPlacement/nested/preview-group-top-progress/
  component-token/preview-imgInfo）；真实位图经 embed 资产解码；各卡有稳定锚点与
  spec 用例；audit 必须 failed=0。

### 差异 → 任务映射

| # | 现状差异 | 任务 |
|---|---|---|
| 1 | 无 fallback/error/占位/可控 Loading；自创 FallbackText | T1/T3 |
| 2 | 无 hover cover / cover=false / placement / 自定义 cover | T1/T3 |
| 3 | 预览固定居中面板而非全视口；关闭/切换/底部布局几何不符 | T2/T4 |
| 4 | 工具条缺 flipX/flipY、图标错（undo/reload）、禁用态/悬停色缺失 | T4 |
| 5 | 预览缺 mask 配置/点击遮罩关闭/closeIcon/focusTrap/最小最大缩放 | T4 |
| 6 | 缺滚轮缩放/拖拽移动回弹/双击切换/onTransform/变换复位 | T4 |
| 7 | 缺 actionsRender/imageRender/countRender/onOpenChange/受控 open | T4/T5 |
| 8 | ImageGroup 循环切图（官方线性）、缺 items 相册、缺 countRender、缺 tokens | T5 |
| 9 | 旧示例合成渐变图、非官方 demo 映射 | T6 |
| 10 | 无真实图片解码路径/资产 | T1/T6 |
| 11 | 台账/对齐卡/README 过时 | T7 |

### 工程约束

- 先 RED 后实现；改动共享组件/引擎 → 最后全量门禁（不改单叶子 scope）。
- 禁止示例假交互；spec 走真实点击/滚轮/拖拽/键盘。
- 验收只认数值/几何/像素/单测，不靠截图判定。
- 不引第三方依赖；不改无关组件；每轮追加 progress.md。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 基线冻结与任务建档 | 无 | plan/coverage/issues/progress、task.json |
| T1 | P0 | 真实图片解码 + Image 缩略图/cover/fallback/error | T0 | render/image.go、image.go、单测 |
| T2 | P0 | 预览会话基座（全屏 overlay/遮罩/焦点/会话状态） | T1 | image_preview.go、overlay FocusEscapable |
| T3 | P0 | Placeholder progress / ink 动画 | T1 | image_placeholder.go、单测/像素 |
| T4 | P0 | 预览交互全量（工具条/变换/滚轮/拖拽/双击/键盘/mask） | T2 | image_preview.go、单测/像素 |
| T5 | P0 | ImageGroup（PreviewGroup）对齐（items/线性/回调/受控/tokens） | T2/T4 | imagegroup.go、单测 |
| T6 | P0 | 示例真实图片 + 官方 demo 映射 + spec | T3/T4/T5 | examples/image/*、assets |
| T7 | P1 | 文档/台账/对齐卡/README 同步 | T6 | docs/*、README |
| T8 | P1 | §6A 100 实例探针 + 功能点/鼠标操作计时 | T4/T5 | probes、probe-report |
| T9 | P0 | 全量门禁 + 任务收口（停真窗复验/提交授权） | 全部 | gate report、task close |

---

## 2. 任务详情

### T0 · 基线冻结（本文件）
跑基线：`go test ./wg/widgets -run Image -count=1`（PASS）；
`go run ./wg/examples/image --selfcheck`（3 demos/7 apiRows/189 nodes）；
`--audit`（pages=4 failed=0）。建 task.json/progress.md/coverage-matrix.md/issues.md。

### T1 · 真实图片 + 缩略图
`render.DecodeImage`/`LoadImageFile`；Image 字段重构；缩略图尺寸/比例/半径/cover（默认/自定义/
placement/false）；fallback/broken/OnError；placeholder 外壳判定；ImageRef 缓存复用；
单测（尺寸/cover/fallback/真实字节解码）。

### T2 · 预览会话基座
`previewSession` open/close/refresh、`Entry` 全屏设置、自绘遮罩、可聚焦根节点与箭头键路由、
焦点域（FocusTrap false → `Entry.FocusEscapable` + overlay 测试）、关闭复位/回调。

### T3 · Placeholder
Progress wrapper 几何/背景/水墨 5 层/内容区/rail/indicator/自定义 render/自定义节点；
像素与几何单测；Ticker 可见性门控。

### T4 · 预览交互
工具条 6 钮（顺序/几何/图标/色/disabled/hover）；缩放（按钮/wheel/双击/限幅/围绕中心）；
旋转/翻转/reset；拖拽+回弹；关闭钮/遮罩点击/Esc；键盘左右切图；actionsRender/imageRender；
onOpenChange/Open 受控；onTransform；Tokens；光标 grab/grabbing。

### T5 · ImageGroup
Thumbs/Items/预览启用过滤；线性切图/边界禁用；Current 受控/OnChange/CountRender/
OnOpenChange；组 fallback；Tokens；unified preview labels/geometry。

### T6 · 示例与 spec
下载/缩压官方真实图片资产（本地 embed，无网络）；17 demo 映射为卡片；spec 每卡真实交互
（click/hover/wheel/drag/key/wait + geometry/colorRatio/exists/text/overlay）；audit failed=0。

### T7 · 文档
对齐卡 image.md（Props/PreviewType/PreviewGroup/Placeholder/Interfaces/Tokens 全量表 +
官方 demo 映射 + 差异）；antd-parity Image 行；coverage-audit；README 行。

### T8 · §6A
`TestProbeImageAntdParity100`：100 实例 mount/首帧/稳态/失效重绘；预览开/关；hover cover；
工具条点击/滚轮/拖拽帧；ImageGroup 切图；placeholder 帧；阈值按规范；注册 probe。

### T9 · 收口
暂存 → task verify（probe）→ 全量门禁 `wg-gate run --timeout=20m` → task close →
重新暂存 task 证据；停在用户真窗复验与提交授权。
