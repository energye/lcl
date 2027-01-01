# Image 已知问题登记

> 本任务按 antd 6.7.5 对现有 Image/ImageGroup 实现收口；实现过程中发现的问题在此登记。

## OPEN

- OPEN-IMG-MOTION：cover opacity 0.3s、preview fade/scale 0.3s 未做逐帧过渡（即时状态切换）；
  占位水墨已按 5 层径向渐变 + 相位（3s/5s/3.5s/4.5s/5.5s，延迟 -1/-2/-3/-2.5s）近似（无 CSS blur 卷积）。
  属动效细节，不影响 API/几何/交互。

## CLOSED

- ~~OPEN-IMG-BLUR~~（用户反馈轮）：`preview.mask.blur` 无效果 → 引擎新增通用背景模糊：
  `render.Canvas.BackdropBlur(rect,radius,sigma)` + `OpBackdropBlur`（Command.Blur）+ `scene.Node.SetBackdropBlur`
  + 软件后端 `backdropBlur`（外扩 3σ 副本 3×box 高斯近似、圆角/裁剪蒙版写回、保持指令流顺序）；
  遮罩 blur=true 时 `SetBackdropBlur(4)`；回归 `TestImageMaskBackdropBlurPixel`（4px 条纹对比
  120→≤40、区域均值≈70）与 `TestBackdropBlurOpSmoothesBackground`（区域外不变）。
- ~~IMG-MASK-VIEWPORT~~（用户反馈轮）：预览遮罩没占满窗口上下 / 最大化或调整大小不同步 →
  预览视口改取 `Overlay.ViewportRect()` 实时视口（弃 Build 期快照）；浮层内容 AfterLayout 注册
  `syncViewport`，窗口 resize 时更新 `Entry.Size` + `Overlay.Refresh` 按新视口重建遮罩/关闭·切换钮/
  footer/预览图；回归 `TestImagePreviewViewportLiveAndResize`（开前 resize 1200×900 铺满 +
  打开后 resize 1400×1000 同步）。

- ~~IMG-REAL-SRC~~：仅支持宿主注入 image.Image、示例只画合成渐变图（用户明确要求完成后要能显示真实图片）
  → 新增 `render.DecodeImage(io.Reader)`/`LoadImageFile(path)`（PNG/JPEG/GIF/WebP）；
  示例内嵌官方 demo 真实照片（缩压为 4 张 JPEG ≤41KB），经 decode 后真实显示；
  单测真实 PNG/JPEG 字节解码→渲染像素断言。
- ~~IMG-API-GAP~~：旧实现只有 Src/Width/Height/Radius/Preview bool/FallbackText + 4 钮工具条 +
  ImageGroup 循环切图 → 全量对齐 antd 6.7.5：Alt/Fallback/PreviewSrc/Loading/OnError/Placeholder/
  Cover(placement/hide)/Tokens/HitLabel；ImagePreview（Open/Visible/OnOpenChange/OnVisibleChange/
  Current/OnChange/CountRender/CloseIcon/HideClose/Cover/ActionsRender/ToolbarRender/ImageRender/
  Mask/FocusTrap/MinScale/MaxScale/ScaleStep/Movable/Wheel/OnTransform）；ImageGroup Thumbs/Gap/
  Items/Fallback/NoPreview/Tokens；TransformType/Action/ImgInfo/ToolbarInfo 全导出。
- ~~IMG-PREVIEW-GEOMETRY~~：预览曾为居中 640 面板 + 4 钮 + 循环切图 + 计数 `1/3` →
  全视口 BandModal + 自绘遮罩（enabled/closable/mask=false）+ 42×42 关闭/切换钮（线性不循环边界禁用）+
  footer bottom32 gap16 + actions 6 钮（flipY/flipX/rotateLeft/rotateRight/zoomOut/zoomIn 顺序/禁用/悬停）+ 进度 `N / M`。
- ~~IMG-INTERACTION~~：缺滚轮/双击/拖拽回弹/旋转累加/翻转/复位/受控 open/键盘 ←→ →
  rc-image `dispatchZoomChange` 公式（支点=指针/中心、scale 限幅、缩回 1 归位）+ `getFixScaleEleTransPosition`
  回弹（超宽轴 (1012.5-1000)/2=6.25 等）+ 双击切换 + 全部 OnTransform action。
- ~~IMG-PLACEHOLDER~~：无加载中/占位 → Progress wrapper（水墨 5 层 Ticker 可见性门控、rail 高6圆角2渐变、
  indicator、progress percent 钳制/四舍五入、render 回调收 rail+percent、自定义占位节点、Loading 覆盖）。
- ~~IMG-GROUP-LINEAR~~：旧 ImageGroup 循环切图且无工具条/Items/受控/Tokens → 线性边界禁用 +
  Items 相册（按 src 匹配索引入口）+ Current 受控 + OnChange/OnOpenChange/CountRender + Tokens +
  ImageRender/ActionsRender 共用 previewSession。
- ~~IMG-COVER~~：旧无 hover cover → 默认 rgba(0,0,0,.3) 蒙层（hover opacity 0→1）、自定义 cover 节点、
  center/top/bottom（top/bottom 高度随内容）、cover=false（HideCover）。
- ~~IMG-BROKEN-TEXT~~：旧自创「图片加载失败」中文占位 → 删除 FallbackText；Fallback 真实位图 +
  无 fallback 时中性破损态（Alt 文本或 picture 图标）；OnError 进入错误态一次。
- ~~IMG-FOCUS-TRAP~~：缺 preview.focusTrap → `Entry.FocusEscapable`（焦点域 SetTrap(false)：
  Tab 可逃逸但仍进入域承接 ←→ 按键）；overlay 单测覆盖。
- ~~IMG-EXAMPLE-SYNTHETIC~~：示例 3 卡合成渐变图（非官方 demo）→ 16 卡对齐官方 17 demo（style-class N/A），
  全部使用真实照片；spec 约 60 用例 `--audit pages=30 failed=0`。
- ~~IMG-TOKEN-COLORS~~：缺少组件 token -> `ImageTokens` 全部字段生效（预览按钮尺寸=size+24、
  操作/进度文字色、悬停色、禁用色、水墨动画时长）；示例「组件 Token」卡几何 44×44/actions 372 验证。
- ~~IMG-BUTTONS-NOOP~~（用户反馈轮）：预览旋转按钮与方向（翻转）按钮无作用 → 根因软件后端
  `OpDrawImage` 忽略旋转/负缩放矩阵只按包围盒拉伸（几何/计数变了但像素不变）→ `Command.LocalRect`
  + `drawImageCommand`/`drawImageTransformed` 逆矩阵采样（轴对齐正矩阵保持历史逐位快路径），
  90° 旋转 / flipX / flipY 像素与组切图换图回归：`TestImagePreviewRotateFlipPixels`
  （quadrant 旋转/翻转逐象限色断言）、`TestImageGroupSwitchPixels`、`TestDrawImageFlipMatrix`、
  `TestDrawImageRotateMatrix`。
- ~~IMG-PROBE~~：旧探针只覆盖小图预览 Show → 新增 `image-antd-parity-100`（100 实例 mount/首帧/稳态/失效 +
  hover cover + 预览开/关 + 工具条 + 滚轮 + 拖拽 P95 + ImageGroup 切图 + 占位水墨 P95），实测全部达标。
- ~~IMG-PERF-P0~~（P0 优化轮）：ImageFrom 通用 `At()` 转换慢（4K YCbCr 353ms）/每实例独立 ImageRef
  + 预览会话不释放（100 同源 480×471 mount 650ms、heap +97MB）/软件双线性与翻转旋转慢路径
  （1080p 拖拽 35.8ms、rotate 82.3ms）→ 直读快路径 + `SharedImageFrom` 有界 LRU + 预览当前项
  释放 + 逐列预计算定点双线性与轴分离 fast path（snap ±90° 残差）。实测 4K 77–88ms、100 同源
  mount 18ms/heap +6.1MB、拖拽 ~23–29ms、rotate ~25–32ms、100 图整页失效 25→13ms；回归
  `render/image_test.go`、`raster/software/image_fast_test.go`、`widgets/image_perf_test.go`。
- ~~IMG-GATE-COLORPICKER-PROBE~~（首轮全量门禁唯一失败）：`probe:colorpicker-perf-100`
  SV 提交帧 30.988ms > 20ms；隔离 5 次 PASS（10–14ms），根因 `cpBatchPage` 直接 `w.Build(ctx)`
  令单实例提交经根槽重建整页 100 实例 → 改 `ctx.Build(w)` 槽位承载（与 Image 探针同口径），
  阈值不变；连续 8 次 PASS（commit 2.9–14.8ms）。
- ~~IMG-PERF-P1~~（P1 优化轮）：预览 hover/zoom/切图整层重建导致 blur 重算（161–200ms）→
  mask/body/chrome 子槽位 + 按钮 normal/hover/disabled 原地切换 + blurKey 缓存（两次交互
  zoom 164–190→8–9ms、+9.8→+0.2MB；根/遮罩节点不重建）；占位水墨逐帧 5 层全尺寸径向 shader
  （P95 5–8ms）→ 低分辨率合成 + DrawImage 放大（1.0ms）；ImageGroup 每 thumb 分配预览列表
  O(N²) → previewCache + 一次索引 map；缩略图缓存全分辨率 ImageRef（4K 33.2MB）→ 按显示
  物理尺寸 SharedDownscaleImage 降采样（4K→192×108 83KB；100 共享 4K 缩略图 mount 15.3ms/
  heap +5.1MB）。回归 `render/image_test.go`、`software/image_fast_test.go`（含缓存键）、
  `widgets/image_p1_test.go`（hover/缩放原地/模糊缓存交互/缩略图降采样/组缓存）。

## 保留差异（非缺陷，入对齐卡）

- 富 Node / CSS 类 / DOM 属性按用户规则 N/A（§1.7）。
- `src/fallback/items` 接受 URL 字符串 → wg 由宿主注入 `image.Image`（提供 `render.DecodeImage/LoadImageFile` 解码助手）。
- 动效细节见 OPEN-IMG-MOTION；`mask.blur` 已实现（bridge：OpBackdropBlur）。
- RTL / 触控捏合 / 组件级 ConfigProvider 不在范围（TransformAction `touchZoom` 常量保留）。
