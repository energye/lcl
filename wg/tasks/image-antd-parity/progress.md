# Image antd 对齐 · 进度记录

## 2026-12-28 · T0 基线冻结与任务建档

### 现状基线

- `go test ./wg/widgets -run 'Image' -count=1` → PASS。
- `go run ./wg/examples/image --selfcheck` → `demos=3 apiRows=7 nodes=189 ok=true`。
- `go run ./wg/examples/image --audit` → `pages=4 elements=0 failed=0 droppedInput=0`。
- 现有实现：`wg/widgets/image.go`（332 行；Src image.Image、自创 Radius=4、FallbackText
  「图片加载失败」、点击弹居中面板预览 + 4 钮工具条 undo/reload）、`imagegroup.go`
  （295 行；Thumbs 并排 + 循环切图 + 计数无空格 + 组内无工具条）；`examples/image`
  3 卡（合成渐变图，非真实图片）。

### 官方基线（antd 6.7.5 + @rc-component/image 1.10.1）

源码已缓存 `.cache/antd-image/`（components/image 全量 + demo 全量 + rc-image 1.10.1
es 产物）；本地 UMD 实测 `.cache/antd-image/umd/`（antd 6.7.5 dist/antd.min.js +
React18 + dayjs + reset.css，无头 Edge `--dump-dom --virtual-time-budget=30000`）：
关键数值见 plan.md §0（缩略图 200×133.33/200×150/300×200、cover rgba(0,0,0,.3)、
预览全屏 fixed inset0 z1080、mask rgba(0,0,0,.45)、img max100%×70% 居中、
close 42×42@top12/right12、switch 42×42@left/right12 垂直居中、footer bottom32
单图 h42/组 h74.09 gap16、actions pill h42 pad 0/24 gap12 radius100 6 钮顺序
flipY/flipX/rotateLeft/rotateRight/zoomOut/zoomIn、progress 文案 "1 / 3"、
placeholder wrapper 5 层水墨 + rail 6 高 + indicator 等）。

### 决策

见 plan.md D1–D13；差异 11 项映射 T1–T7。核心：
- 真实图片：保留 `Src image.Image`（宿主注入）+ 新增 `render.DecodeImage/LoadImageFile`，
  示例 embed 官方 demo 真实图片（缩压后）解码显示。
- 统一 `ImagePreview` 配置与 `previewSession`，overlay 全屏自绘遮罩（支持 mask=false/closable/
  closeIcon/受控/focusTrap），线性组切换，items 相册模式，placeholder 三态，Tokens。
- API 全量梳理：仅 CSS 类/DOM 类属性/富 Node 记 N/A。

### 下一步

- T1：render 解码助手 + Image 缩略图/cover/fallback/error 重构与单测。

## 2026-12-28 · T1–T8 实现/示例/探针

### 引擎与组件

- `wg/render/image.go`：新增 `DecodeImage(io.Reader)` / `LoadImageFile(path)`（PNG/JPEG/GIF/WebP，
  WebP 经既有 `golang.org/x/image/webp`）。
- `wg/overlay/host.go`：`Entry.FocusEscapable`（FocusTrap 仍建焦点域但 SetTrap(false)，对应
  antd focusTrap=false；单测 `TestFocusEscapableScopeNotTrap`）。
- `wg/widgets/image.go` 重写：`Alt/Fallback/PreviewSrc/Width/Height/Radius(默认0)/NoPreview/
  Preview/Placeholder/Loading/OnError/Tokens/HitLabel`；缩略图尺寸比例规则、ImageRef 缓存、
  fallback/破损态（Alt 或 picture 图标）、cover（默认 rgba(0,0,0,.3) + 自定义内容 + center/top/
  bottom + cover=false + hover opacity 0/1）、`ImagePreview`/`ImageMask`/`ImagePlaceholder`/
  `ImageProgressConfig`/`ImageTokens`/`ImageTransform(Action)`/`ImageInfo`/`ImageToolbarInfo/
  Icons/Actions` 全导出；`Show/IsOpen/Close`+AfterLayout 受控 Open 同步；OnError 进入错误态一次。
- `wg/widgets/image_preview.go` 新增：单图/组共用 `previewSession`；BandModal 全视口内容 +
  NoMask 自绘遮罩（enabled/closable/mask=false）；焦点根节点（←→/Esc）；关闭钮/切换钮/6 钮工具条
  几何与禁用/悬停/Token；footer 底部 32 居中 gap16 + 进度 `N / M`/CountRender；缩放
  dispatchZoomChange 公式（支点/钳制/缩回归位）、双击、滚轮、拖拽回弹 getFixScaleEleTransPosition、
  旋转/翻转/复位、OnTransform；Open 受控（false 点击仅回调不显示）、Visible/OnVisibleChange/
  ToolbarRender 别名；ActionsRender/ImageRender（惰性 original Widget；替换内容居中）；
  ImageGroup 线性切图/边界禁用/Current 受控/OnChange/OnOpenChange；关闭复位。
- `wg/widgets/image_placeholder.go` 新增：progress wrapper（背景 colorBgBase、5 层水墨径向渐变
  3s/5s/3.5s/4.5s/5.5s 延迟 -1/-2/-3/-2.5s、Ticker 可见性门控、content 垂直居中 padding24、
  rail 高 6 radius2 渐变填充、indicator、percent 四舍五入钳制、render 回调收 rail/percent、
  自定义占位节点）；`imageTextNode` 固定自然宽防拉伸。
- `wg/widgets/imagegroup.go` 重写：Thumbs/Gap/Items/Fallback/Preview/NoPreview/Tokens/HitLabel；
  Items 优先预览（相册）、Thumbs 未禁预览过滤；按 src 匹配点击索引；组预览复用会话。

### 真实图片

- 下载官方 demo 真实照片（basic PNG + preview-group-visible 3 WebP），Go 工具缩压为 4 张 JPEG
  （480 边，13–41KB，共 115KB）存 `wg/examples/image/assets/`；示例 go:embed 经
  `render.DecodeImage` 解码显示；单测真实 PNG/JPEG 字节解码并像素断言。

### 示例与 spec

- `wg/examples/image/main.go` 16 卡对齐官方 17 demo（style-class N/A）：基本用法/渐进加载/
  容错处理/多图预览/相册模式/自定义预览图片/受控预览/自定义工具栏/自定义预览内容/预览遮罩/
  自定义预览文本/遮罩位置/嵌套/自定义计数/组件 Token/图片信息；API 表 35 行。
- `wg/examples/image/spec.json` 48 用例 16 段：几何（缩略图/预览图尺寸/旋转交换/close/actions/
  footer/cover placement/rail）、像素变化（hover cover/遮罩）、交互（点击/滚轮/双击/拖拽/键盘/
  Esc/mask 点击/受控/toolbar/嵌套 modal/CountRender/Token/ImgInfo）。
- `go run ./wg/examples/image --audit` → pages=30 failed=0 droppedInput=0；
  `--selfcheck` → demos=16 apiRows=35 nodes=598 degraded=0 ok=true。

### 单测/像素/探针

- `image_test.go` / `imagegroup_test.go`：35+ 例（真实解码/尺寸/fallback/OnError/cover hover 像素
  200→140/placement/HideCover/占位 variants/水墨彩色像素/预览几何与工具条/缩放旋转翻转/滚轮支点
  与上下限/双击复位/拖拽回弹小图归零+超宽 (6.25,20)/mask 像素与 closable/PreviewSrc 像素/
  受控 Open/Visible 别名/render hooks/FocusTrap=false 键盘/组线性/边界/键盘/相册/受控 Current/
  CountRender/Token 44·372/ImageRender/组 fallback 像素）。
- §6A 探针 `TestProbeImageAntdParity100`（covers 6 文件）：实测 100 实例 mount+首帧 37.3ms、
  稳态 P95 0、失效 best 26.0ms、hover 2.0ms、预览 Show 0/首帧 7.0ms/zoom 7.0ms/wheel 8.0ms/
  drag P95 1.0ms/close 1.0ms/group step 6.0ms/占位水墨 P95 5.0ms（阈值全达标）。

### 文档

- 新卡 `alignment-cards/image.md`（Props/PreviewType/PreviewGroup/Placeholder/Interfaces/Tokens
  全量对照 + UMD 几何 + 交互语义 + 17 demo 映射 + 差异/证据）；旧 `image-preview-group.md`/
  `image-preview-toolbar.md` 标注历史；`antd-parity.md` Image 行改「对齐（现有 API）」；
  `coverage-audit.md` 第 239 轮；`wg/examples/README.md` image 行更新。

### 下一步

- 暂存 → `wg-gate task verify` → 全量 `wg-gate run --timeout=20m` → `task close` → 停真窗复验/提交授权。

## 2026-12-28 · 真窗反馈轮（4 项）

用户反馈（暂停全量门禁先修）：
1. 预览遮罩没占满窗口上下区域；
2. 窗口最大化/调整大小遮罩不同步；
3. Image 模糊效果没有；
4. 预览旋转按钮、方向（翻转）按钮没有作用。

### 根因与修复

- **1/2 遮罩视口**：`show()` 用 Build 期 `ctx.ViewportSize()` 快照（窗口 resize/最大化后过期），
  且浮层打开后无 resize 同步 → Entry.Size/内容保持旧视口，居中后上下（左右）留空。
  修复：`show()` 改取 `Overlay.ViewportRect()` 实时视口；`buildContent` 注册
  `ctx.AfterLayout(s, syncViewport)`，视口变化时 `Overlay.SetSize` + `Overlay.Refresh` 按新视口
  重建遮罩/关闭·切换钮/footer/预览图。回归 `TestImagePreviewViewportLiveAndResize`
  （开前 resize 1200×900 + 打开后 resize 1400×1000）。
- **3 mask.blur**：原仅保留字段未实现。引擎新增通用背景模糊：
  `render.Canvas.BackdropBlur(rect,radius,sigma)` → `OpBackdropBlur`（Command.Radius/Blur/LocalRect
  字段扩展）+ `scene.Node.SetBackdropBlur`（recordSelf 在自身视觉前发指令）+ 软件后端
  `BackdropBlur`（外扩 3σ 副本三次 box 高斯近似、圆角/裁剪蒙版写回、保持指令流顺序；GDI/占位
  后端计 degraded）；遮罩 `Blur=true` 时 `SetBackdropBlur(4)`（CSS blur(4px)），遮罩仍
  rgba(0,0,0,.45)。回归 `TestImageMaskBackdropBlurPixel`（4px 条纹对比 120→≤40、均值≈70）、
  `software/transform_backdrop_test.go`。
- **4 旋转/方向按钮**：根因软件后端 `OpDrawImage` 忽略 Matrix（只用 MapRect 包围盒轴对齐拉伸），
  旋转/负缩放只改几何/命中不改像素。修复：`Command.LocalRect` 保存本地目标矩形；
  `drawImageCommand` 对轴对齐正矩阵保持历史快路径（逐位一致），其余走 `drawImageTransformed`
  逆矩阵逐像素采样（源坐标/三档 Quality/裁剪蒙版/预乘混色与快路径一致，LocalRect 外丢弃）。
  回归 `TestImagePreviewRotateFlipPixels`（四象限颜色：flipX/flipY/rotate ±90 像素断言）、
  `TestImageGroupSwitchPixels`、`TestDrawImageFlipMatrix`/`TestDrawImageRotateMatrix`。
- 示例「预览遮罩」卡 Note 更新（blur 背景模糊生效）；spec/原有测试全部保持通过。

### 下一步

- 复跑 `go run ./wg/examples/image --audit`、§6A 探针、task verify → 全量门禁 → close。

## 2027-01-01 · P0 性能/内存优化轮（用户确认）

### 审计实测（优化前，临时探针 `.cache/perfimg`/`.cache/perftransform`）

- `ImageFrom`：4K YCbCr 353ms / NRGBA 238–255ms；1080p YCbCr 76–103ms；480×471 10–18ms。
- 100 个 Image 共享同一 480×471 源：mount 650ms、heap +97MB、totalAlloc +187MB（每实例独立
  转 ImageRef；预览会话再存一份且关闭不释放）。
- 480×471 预览放大 2.25×（1080×1060 输出，1200×900 窗）：拖拽帧 35.8ms、flipX 42.8ms、
  rotateLeft 82.3ms；100 实例整页失效重绘 25.3ms。
- 记录 P1 候选（本轮不做）：1080×1100 整屏 blur 161–179ms/+9.7MB 且 hover/zoom 重建整层会重算；
  占位水墨 P95 5–8ms；ImageGroup `previewItems` 每 thumb 分配 O(N²)；缩略图缓存全分辨率引用。

### P0 实施

- `wg/render/image.go`：`ImageFrom` 新增 YCbCr(444/422/420/440；奇数偏移子图按 COffset 语义步进)/
  NRGBA/RGBA/Gray/Paletted 直读快路径（单次预乘 BGRA；负/异常 rect 回退通用路径）；通用回退修正
  为单次预乘。新增 `SharedImageFrom` 有界 LRU（32MB/16 项，只保存可比较源类型，注释要求只读）。
- `wg/widgets/image.go` / `image_preview.go`：缩略图改 `SharedImageFrom`；`cachedThumbRef` 供预览
  复用缩略图引用；预览会话去掉 `refs map` 改为当前项单条缓存，`handleOverlayClosed` 清空
  （切图只保留当前项、关闭释引用）。
- `wg/raster/software/image.go` / `backend.go`：`drawImageBilinearFast` 逐列预计算源索引/8 位
  定点权重（Backend 复用 `imgIdx0/imgIdx1/imgW/imgOK`，不逐帧分配）、逐行只算 y、差量定点插值
  `mixBilinear`（每通道 3 乘）、不透明四像素跳过 alpha 插值、直接写回不透明像素；`snapImageAxisMatrix`
  吸附 sin/cos 残差后翻转/90°/270° 走轴分离快路径（swap 转置采样）；任意角双线性优化逆映射循环；
  Nearest/Mipmap 走原参考采样。像素差异：双线性相对 float 参考 ≤1 色阶（新增测试锁定）。

### 新增回归

- `wg/render/image_test.go`：NRGBA/RGBA/Gray/Paletted 精确值、全 YCbCr 子采样（含奇数偏移子图）
  与 `At().RGBA()` 参考逐位一致、自定义类型通用回退、SharedImageFrom 同源复用。
- `wg/raster/software/image_fast_test.go`：7 种缩放/翻转/90°/270°/45° 变换逐像素 ≤1 色阶对照
  float 参考；flip/rotate 方向像素；保留原 flip/rotate nearest 测试。
- `wg/widgets/image_perf_test.go`：同源实例共享 ImageRef、单实例预览复用缩略图引用、关闭释放；
  组切图只保留当前项、关闭释放。
- 反馈回归 `wg/widgets/image_feedback_test.go`（拖拽像素跟随/cover placement 像素/Scroll 内 blur）。

### 实测收益（P0 后）

- `ImageFrom`：4K YCbCr 77–88ms、4K NRGBA 46ms、1080p YCbCr 18–21ms、480×471 2.0ms。
- 100 同源 480×471：mount 650→18ms、heap +97→+6.1MB、totalAlloc +187→+6.3MB。
- 拖拽帧：普通 35.8→~23–29ms、flipX 42.8→~22–25ms、rotateLeft 82.3→~25–32ms（余量受整屏遮罩
  fillRect 与整层重绘影响，属 P1 预览局部重建）；§6A 探针 100 图 mount 41→16–20ms、失效
  25.3→12–13.5ms；`go build/vet ./wg/...`、checkdeps、render/software/widgets 全测 PASS；
  `image --selfcheck` demos=16 apiRows=35 nodes=598 degraded=0 ok=true；`image --audit`
  pages=30 failed=0（本轮用户鼠标干扰 droppedInput>0，重复复核仍 failed=0）。

### 文档

- `docs/wg-engine/alignment-cards/image.md` §5.2 + §6；`antd-parity.md` Image 行；
  `coverage-audit.md` 第 241 轮；`wg/gate.probes.json` 既有 `image-antd-parity-100` covers 已覆盖
  本次全部生产文件（无需扩 covers）。

### 下一步

- stage → `task verify` → 全量 `wg-gate run --timeout=20m --audit-timeout=6m` → `task close`
  → 停真窗复验/提交授权；P1 候选（blur 缓存/局部重建、水墨预渲染、组列表缓存、缩略图降采样）
  待后续单独确认。

## 2027-01-01 · 首轮全量门禁与跨组件探针根修

- 首轮全量 `wg-gate run`（tree=`b3068a033e7d14f6a4f70c5dd93d7092e4d6504c`，12:32–14:06）：
  浅色审计 **110/110**、暗色审计 **15/15** 全 PASS；唯一失败 `probe:colorpicker-perf-100`：
  SV 取色提交帧 30.988ms > 20ms 阈值。
- 隔离验证：单独串行 5 次均 PASS（commit≈9.9–14.0ms）；20 次串行/并发的压力样本显示
  该探针在系统负载下 commit 偶发 20–40ms。
- 根因与修复：`wg/internal/gate/probes/colorpicker_test.go` 的 `cpBatchPage.Build` 直接
  `w.Build(ctx)`，100 个 ColorPicker 共享页面根槽，任一实例 SV 提交触发 `MarkDirty` 都重建
  整页 100 实例；改为 `ctx.Build(w)` 槽位承载（与 Image/其它 §6A 探针同口径），提交只重建
  自身 Slot + 面板 Slot。阈值 20ms 保持不变；改后连续 8 次 PASS（commit≈2.9–14.8ms，
  open≈6–15ms，group≈7–14ms），mount/first 仍覆盖 100 实例。
- 下一步：重新 stage → `task verify` → 复跑全量 `wg-gate run` → `task close`。

## 2027-01-01 · 全量门禁 PASS 与任务关闭

- 第二轮全量门禁 `go run ./wg/cmd/wg-gate run --timeout=20m --audit-timeout=6m`：
  **PASS tree=`694b6a729b98287e86da82bf5f3b19414cfa2f43`**（14:16–15:34，
  `report-694b6a729b98287e86da82bf5f3b19414cfa2f43.json`）；浅色审计 **110/110**、
  暗色审计 **15/15**、`probe:image-antd-parity-100` PASS、`probe:colorpicker-perf-100` PASS、
  build/crossbuild/vet/test/checkdeps 全 PASS。
- `task close --id image-antd-parity` → **CLOSED**（`closedAt=2027-01-01T15:35:08+08:00`）。
- 未 commit / 未 push：停在真窗复验与提交授权。
- 后续 P1 优化候选（不在本轮）：预览 hover/zoom/切图局部重建与 blur 缓存、占位水墨预渲染、
  ImageGroup previewItems 缓存、缩略图降采样 ImageRef。

## 2027-01-01 · P1 性能/内存优化轮（用户确认）

### 实施

- **预览局部重建（image_preview.go）**：overlay 内容拆为静态遮罩 + `previewBodyWidget` /
  `previewChromeWidget` 两个子槽位（widget 带 `blurKey` epoch，根槽重建时强制换新），
  `refreshBody`/`refreshChrome` 只重建对应槽位；默认工具条与关闭/切换钮改为
  normal/hover/disabled 预置层 + `chromeButtonState`，hover 与 zoom-out/zoom-in 禁用态
  原地切换可见层/`SetHit`（不重建 chrome/根槽）；自定义 actionsRender 或 customImage 才
  走槽位刷新；切图只重建 body+chrome 子槽位，遮罩不动。根槽重建（打开/resize/主题）时
  `blurKey` 递增并传 `mask.SetBackdropBlurCached(4, key)`。
- **backdrop blur 缓存与优化（render ops/recorder、scene node/paint、software backend/backdrop）**：
  `Command.BlurKey` + `Recorder.BackdropBlurKey` + `Node.SetBackdropBlurCached`；软件后端
  `blurCache`（最多 2 项/≤64MB，按 key+尺寸+rect+radius/sigma 校验，key 变即重算）缓存外扩 3σ
  裁剪的模糊结果；命中时按 damage clip 写回（radius=0 且无蒙版直接 `copy`），不重跑卷积。
  卷积改 16 位定点倒数（去掉逐像素浮点转换）+ 垂直通道 16 列分块去掉跨行缓存抖动（1080p V
  通道 61%→约 38%）；还移除旧 `raster.NewBacking` 临时缓冲分配。
- **占位水墨预渲染/低分辨率合成（image_placeholder.go）**：每节点 `imageInkState` 复用
  ≤96 边长低分辨率预乘缓冲（160×160→40×40），每帧按同一椭圆径向几何解析求值 5 层并做
  source-over，再一次性 `DrawImage(ImageBilinear)` 放大；不再逐帧跑 5 层全尺寸径向 shader。
- **ImageGroup 缓存（imagegroup.go）**：新增 `previewCache` 快照（Build/Show/openPreviewAt
  刷新）与 Build 内一次 `map[*Image]int` 索引；不再每个缩略图调用 `previewItems()` 分配列表。
- **缩略图降采样（render/image.go、widgets/image.go）**：`render.DownscaleImage`（4×4 子采样
  面积平均 + 单次预乘）与 `SharedDownscaleImage`（按 (src,w,h) 有界 LRU，权重计源+ref，
  32MB/32 项）；`Image.thumbImageRef` 按显示尺寸×`ctx.Media.Scale` 计算目标像素，源尺寸 >
  3×目标时降采样缓存，否则沿用 `SharedImageFrom`；降采样 ref 不参与预览复用
  （`thumbRefFull=false`），预览仍取全分辨率引用并在关闭时释放；`SharedImageFrom` 单张
  超 32MB 不入全局缓存，避免常驻 4K 全图。

### 实测（P0→P1）

- 1080×1100 blur 预览：首帧打开 161–200ms→约 90–100ms；zoom 帧 164–190ms（+9.8MB）→
  **约 8–9ms（+0.2MB）**；hover/切图不再重建根/遮罩，blur 同键命中不重算；blur 预览
  zoom/rotate/close hover 根、遮罩、默认图像节点 identity 不变（`TestImagePreviewBlurCacheAcrossInteractions`）。
- §6A 探针：`zoom≈0–1ms`（P0 7–8ms）、`wheel≈0–1ms`（P0 6–7ms）、
  `phAnimP95≈1.0ms`（P0 5–8ms）；mount/inval 维持 P0 水平（17.6ms/13–16ms）。
- 占位水墨 160×160：帧 P95 5–8ms→**1.0ms**（彩色像素占比测试仍 PASS）。
- 4K（3840×2160）→192×108 降采样：首次约 12ms、ImageRef 83KB（原全图 33.2MB）；
  100 个共享该源的 4K 缩略图 mount 15.3ms、heap +5.1MB（全图引用旧约 +33MB/实例）。
- 模糊 1080×1100 单次卷积（无缓存键）约 90–95ms（原 149–161ms）。

### 回归

- 新增 `render`：`TestDownscaleImageAreaAverage`、`TestSharedDownscaleImageReusesRef`；
  `software`：`TestBackdropBlurCacheKeyedReuse`（同键复用、换键重算）；
  `widgets/image_p1_test.go`：`TestImagePreviewChromeHoverAndZoomInPlace`（hover 像素/
  缩放节点 identity/zoom-out 原地禁用切换）、`TestImagePreviewBlurCacheAcrossInteractions`
  （blur 键不变/节点不重建/背景仍模糊/重开换键）、`TestImageThumbnailDownscaleAndPreviewFull`
  （降采样尺寸/共享/像素/预览全图/关闭释放）、`TestImageGroupPreviewItemsCache`。
- `go build/vet ./wg/...`、checkdeps、render/software/widgets 全测 PASS；
  `image --audit` pages=30 failed=0 droppedInput=0；`--selfcheck` demos=16 apiRows=35
  nodes=598 degraded=0 ok=true。

### 下一步

- stage → `task verify` → 全量 `wg-gate run --timeout=20m --audit-timeout=6m` → `task close`
  → 停真窗复验/提交授权。

## 2027-01-01 · P1 全量门禁 PASS 与任务关闭

- 全量门禁 `go run ./wg/cmd/wg-gate run --timeout=20m --audit-timeout=6m`：
  **PASS tree=`b3bc2ddd09c4a992998e674dc454a9da7620c931`**（17:27–19:01，
  `report-b3bc2ddd09c4a992998e674dc454a9da7620c931.json`）；浅色审计 **110/110**、
  暗色审计 **15/15**、`probe:image-antd-parity-100` 等全部探针 PASS，build/crossbuild/vet/test/
  checkdeps 全 PASS。
- `task close --id image-antd-parity` → **CLOSED**（`closedAt=2027-01-01T19:01:39+08:00`）。
- 未 commit / 未 push：停在真窗复验与提交授权。
