# Image 人工对比验收矩阵（antd 6.7.5）

> 基准：antd 6.7.5 `components/image/{index.tsx,PreviewGroup.tsx,Progress.tsx,hooks/*,style/*,index.zh-CN.md,demo/*}` +
> `@rc-component/image@1.10.1` + 本地 UMD 实测（`.cache/antd-image/umd/out.json`，2026-12-28）。
> 图例：`已覆盖` / `部分` / `缺失` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 真实位图显示（image.Image / DecodeImage / LoadImageFile / 真实 PNG·JPEG·WebP） | 已覆盖 | 示例 4 张真实照片（embed JPEG）；`TestImageRealPNGJPEGDecodeAndRender` | T1/T6 |
| F2 | 尺寸：width/height/单边按比例/自然尺寸 | 已覆盖 | `TestImageThumbnailDimensions`；spec 基本用法 200×196.3/200×150 | T1 |
| F3 | fallback 容错图 + error 状态 | 已覆盖 | `TestImageFallbackAndOnError`；spec 容错处理；fallback 预览像素 | T1 |
| F4 | OnError 进入错误态触发一次 | 已覆盖 | `TestImageFallbackAndOnError`（同态重建仍 1 次） | T1 |
| F5 | Preview 开关（默认 true；NoPreview；组内预览排除） | 已覆盖 | `TestImagePreviewMaskAndEsc`、ImageGroup previewItems 过滤 | T1/T5 |
| F6 | hover cover（默认空蒙层/自定义节点/placement/cover=false） | 已覆盖 | `TestImageCoverHover`（像素 200→140）、`TestImageCoverPlacementsAndHide`；spec 遮罩位置/自定义预览文本 | T1 |
| F7 | 点击缩略图打开预览（单图/组定位索引/相册按 src 匹配） | 已覆盖 | spec 基本/多图/相册；`TestImageGroupItemsAlbumMode` | T1/T5 |
| F8 | 预览全屏布局（mask/body/img/close/prev-next/footer/actions） | 已覆盖 | UMD 几何；`TestImagePreviewOpenCloseAndToolbar`；spec 几何 | T2/T4 |
| F9 | mask 配置（enabled / closable / blur 背景模糊） | 已覆盖 | enabled/closable 生效；blur 经 `OpBackdropBlur` σ=4 真实背景模糊（`TestImageMaskBackdropBlurPixel`/`TestBackdropBlurOpSmoothesBackground`） | T4 |
| F26 | 预览视口铺满窗口 + resize/最大化同步 | 已覆盖 | 实时 `Overlay.ViewportRect()` + AfterLayout `syncViewport`（`TestImagePreviewViewportLiveAndResize`） | T2/T4 |
| F27 | 旋转/翻转/组切图真正作用到像素 | 已覆盖 | 软件后端 `drawImageTransformed` 逆矩阵采样（`TestImagePreviewRotateFlipPixels`/`TestImageGroupSwitchPixels`/`TestDrawImageFlipMatrix`/`TestDrawImageRotateMatrix`） | T4 |
| F10 | 关闭：关闭钮/Esc/mask 点击；closeIcon/hideClose | 已覆盖 | spec 多路径；`TestImagePreviewMaskAndEsc`；`HideClose` 逻辑 | T4 |
| F11 | 放大/缩小/旋转/翻转/复位 | 已覆盖 | `TestImagePreviewOpenCloseAndToolbar`；spec 基本/自定义工具栏 | T4 |
| F12 | scaleStep/minScale/maxScale | 已覆盖 | 默认 1/50/0.5；`TestImagePreviewWheelPivotAndLimits`；受控预览卡 | T4 |
| F13 | 滚轮缩放（指针支点/delta 规约/上下限/缩回归位） | 已覆盖 | `TestImagePreviewWheelPivotAndLimits`（x=-50）；spec 滚轮 | T4 |
| F14 | 双击切换缩放/复位 | 已覆盖 | spec 双击复位；代码 ClickCount==2 | T4 |
| F15 | 拖拽移动 + 边界回弹 | 已覆盖 | `TestImagePreviewWheelDoubleClickAndDrag`（小图归零）、`TestImagePreviewReboundOversized`（6.25,20）；spec | T4 |
| F16 | 键盘：Esc 关闭、←→ 线性组切图 | 已覆盖 | `TestImageGroupLinearSwitchAndCallbacks`；spec 键盘 | T4 |
| F17 | TransformType/TransformAction/onTransform | 已覆盖 | `TestImagePreviewOpenCloseAndToolbar`（回调序列/zoomIn）；15 常量 | T4 |
| F18 | onOpenChange / Open 受控（单/组）/ Visible·OnVisibleChange 别名 | 已覆盖 | `TestImagePreviewControlledOpenAndAliases`；`TestImageGroupControlledCurrentAndCountRender`；spec 受控预览 | T4/T5 |
| F19 | actionsRender / imageRender / countRender / toolbarRender 别名 | 已覆盖 | `TestImagePreviewRenderHooks`；`TestImageGroupTokensAndImageRender`；spec | T4/T5 |
| F20 | ImageGroup：items 相册模式 / 缩略图收集 | 已覆盖 | `TestImageGroupItemsAlbumMode`；spec 相册模式 | T5 |
| F21 | ImageGroup：线性切图（边界禁用不循环）+ OnChange + Current 受控 | 已覆盖 | `TestImageGroupLinearSwitchAndCallbacks`、`TestImageGroupControlledCurrentAndCountRender` | T5 |
| F22 | ImageGroup：计数 `N / M`（1-based）与 countRender | 已覆盖 | 单测/spec | T5 |
| F23 | Placeholder：progress true 水墨 / percent / render / 自定义节点 / Loading | 已覆盖 | `TestImagePlaceholderVariants`；spec 渐进加载 6 用例 | T3 |
| F24 | FocusTrap / focusTrap=false | 已覆盖 | `TestImageFocusTrapFalseStillReceivesKeys`；overlay `TestFocusEscapableScopeNotTrap` | T2 |
| F25 | 主题（light/dark + ImageTokens） | 已覆盖 | token 字段全应用（尺寸/颜色/时长）；`TestImageGroupTokensAndImageRender`；组件 Token 卡 | T4 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 缩略图默认无圆角/无底色；img 比例规则 | 已覆盖 | UMD 实测；几何断言 | T1 |
| V2 | cover 蒙层 rgba(0,0,0,.3)/白字/居中/opacity 0→1；top/bottom 高度随内容 | 已覆盖 | 像素/几何/placement 单测 | T1 |
| V3 | 预览遮罩 rgba(0,0,0,.45) 全屏；BandModal；blur 背景模糊；窗口 resize 同步 | 已覆盖 | `TestImagePreviewSizingLargeAndMaskPixel`（遮罩像素≈140）、`TestImagePreviewViewportLiveAndResize`、`TestImageMaskBackdropBlurPixel` | T2/T4 |
| V4 | 预览图居中、max 100%×70%、变换中心支点 | 已覆盖 | 大图 1000×500@y150 / 小图 100×80@(450,360) 单测 | T4 |
| V5 | 关闭钮 42×42 圆 top/right 12 bg black .1/hover .2 icon 18 | 已覆盖 | spec 几何；代码几何常量；Token 20→44 | T4 |
| V6 | 切换钮 42×42 左右 12 垂直居中；disabled 透明+白 .25 | 已覆盖 | spec 边界禁用；代码 | T4/T5 |
| V7 | footer bottom32 居中、间距 16、单图高 42/组多进度；色白 .65 | 已覆盖 | spec footer bottom/actions 尺寸；`TestImagePreviewOpenCloseAndToolbar` | T4/T5 |
| V8 | actions 胶囊 padding 0/24、gap12、radius100、6 钮顺序与禁用/悬停/图标 | 已覆盖 | spec actions 360×42/disabled；`TestImageGroupTokensAndImageRender` 44/372 | T4 |
| V9 | 占位 wrapper 背景/水墨/内容居中/rail 6 高/indicator | 已覆盖 | `TestImagePlaceholderProgress`（rail 152×6/50%）；`TestImagePlaceholderVariants` | T3 |
| V10 | 暗色主题（占位底/文字/遮罩/按钮/cover） | 部分 | 代码按主题取色（Surface/Text/LightSolid）；未单独做暗色像素 oracle | T1/T4 |

## 示例域（官方 17 demo 映射）

| 官方 demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic 基本用法 | 基本用法 | 已覆盖 | 200 宽真实照片；12 用例（几何/预览/放大/旋转/翻转/滚轮/双击/拖拽/关闭/Esc/遮罩） |
| placeholder 渐进加载 | 渐进加载 | 已覆盖 | progress true/percent 50/render(rail+75%)/自定义节点/Loading/点占位不弹窗 |
| fallback 容错处理 | 容错处理 | 已覆盖 | Src nil + Fallback 真实图；几何 + 可预览 |
| preview-group 多图预览 | 多图预览 | 已覆盖 | 2 图；计数/边界禁用/线性不循环/键盘/关闭 |
| preview-group-visible 相册模式 | 相册模式 | 已覆盖 | Items 3 图 + 单缩略图 |
| previewSrc 自定义预览图片 | 自定义预览图片 | 已覆盖 | 预览 photoForest 480×320 几何 |
| controlled-preview 受控的预览 | 受控预览 | 已覆盖 | 按钮 Open 受控 / 关闭回调 / scaleStep 切换 / 点缩略图回调打开 |
| toolbarRender 自定义工具栏 | 自定义工具栏 | 已覆盖 | ActionsRender 用 info.Icons + 自定义 reset；next/rotate/reset 几何 |
| imageRender 自定义预览内容 | 自定义预览内容 | 已覆盖 | 文本替换预览体 + ActionsRender nil 隐藏工具条 |
| mask 预览遮罩 | 预览遮罩 | 已覆盖（blur 字段） | hover cover 像素；blur 字段/默认/无遮罩；点遮罩关闭/无遮罩点外侧不关 |
| style-class 自定义语义结构 | — | N/A | CSS 类/styles（wg 无 CSS 体系） |
| preview-mask 自定义预览文本 | 自定义预览文本 | 已覆盖 | Cover 文本 hover + 预览 |
| coverPlacement 遮罩位置 | 遮罩位置 | 已覆盖 | center/top/bottom 几何 |
| nested 嵌套 | 嵌套 | 已覆盖 | Modal 内 Image/PreviewGroup；预览叠加（overlay 2） |
| preview-group-top-progress | 自定义计数 | 已覆盖 | CountRender Current/Total + 切图更新 |
| component-token 组件 Token | 组件 Token | 已覆盖 | size20/color #222/disabled #b20000；44×44/actions 372 |
| preview-imgInfo 图片信息 | 图片信息 | 已覆盖 | imageRender/actionsRender 读取 ImgInfo/transform/count |

## API 域（官方 docs 全量）

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | Image: alt | 已覆盖 | `Alt string`（ImageInfo.Alt/破损文案） | T1 |
| A2 | Image: fallback | 已覆盖 | `Fallback image.Image` | T1 |
| A3 | Image: height / width | 已覆盖 | `float32`（string 单位 N/A） | T1 |
| A4 | Image: placeholder | 已覆盖 | `*ImagePlaceholder{Node,Progress}` | T3 |
| A5 | Image: preview | 已覆盖 | `*ImagePreview` + `NoPreview` | T4 |
| A6 | Image: src | 已覆盖 | `Src image.Image` + DecodeImage/LoadImageFile | T1 |
| A7 | Image: onError | 已覆盖 | `OnError func()` | T1 |
| A8 | Image: classNames/styles/wrapperStyle | N/A | CSS 类/样式 | — |
| A9 | img 其它 DOM 属性 | N/A | crossOrigin/decoding/draggable/loading/referrerPolicy/sizes/srcSet/useMap/fetchPriority/role/tabIndex/aria/onClick/onKeyDown | — |
| A10 | Preview: actionsRender | 已覆盖 | `ActionsRender func(ui.Widget, ImageToolbarInfo) ui.Widget` | T4 |
| A11 | Preview: closeIcon | 已覆盖 | `CloseIcon string` + `HideClose bool` | T4 |
| A12 | Preview: cover | 已覆盖 | `Cover ui.Widget` + `CoverPlacement` + `HideCover` | T1 |
| A13 | Preview: focusTrap | 已覆盖 | `FocusTrap *bool` + Entry.FocusEscapable | T2 |
| A14 | Preview: destroyOnClose/forceRender | N/A | 6.7.5 已移除 | — |
| A15 | Preview: getContainer | N/A | DOM 挂载容器；wg 浮层统一宿主层 | — |
| A16 | Preview: imageRender | 已覆盖 | `ImageRender func(ui.Widget, ImageRenderInfo) ui.Widget` | T4 |
| A17 | Preview: mask | 已覆盖（blur 部分） | `ImageMask{Enabled,Blur,Closable}`；blur 见 issues | T4 |
| A18 | Preview: maskClassName/rootClassName | N/A | CSS 类 | — |
| A19 | Preview: maxScale/minScale | 已覆盖 | `MaxScale/MinScale`（默认 50/1） | T4 |
| A20 | Preview: movable | 已覆盖 | `Movable *bool`（nil=true） | T4 |
| A21 | Preview: open | 已覆盖 | `Open *bool` + `Visible *bool` 别名 | T4 |
| A22 | Preview: scaleStep | 已覆盖 | `ScaleStep float32`（<=0 默认 .5） | T4 |
| A23 | Preview: src | 已覆盖 | `Image.PreviewSrc image.Image` | T4 |
| A24 | Preview: styles | N/A | CSS 样式 | — |
| A25 | Preview: wheel | 已覆盖 | `Wheel *bool`（nil=true） | T4 |
| A26 | Preview: toolbarRender/visible/onVisibleChange | 已覆盖 | 兼容别名（renderer/Open/回调 fallback） | T4 |
| A27 | Preview: onOpenChange | 已覆盖 | `OnOpenChange func(open bool, current int)` | T4 |
| A28 | Preview: onTransform | 已覆盖 | `OnTransform func(ImageTransform, ImageTransformAction)` | T4 |
| A29 | PreviewGroup: fallback | 已覆盖 | `ImageGroup.Fallback image.Image` | T5 |
| A30 | PreviewGroup: items | 已覆盖 | `Items []*Image` | T5 |
| A31 | PreviewGroup: preview | 已覆盖 | `*ImagePreview`（组字段） | T5 |
| A32 | PreviewGroup: classNames/styles | N/A | CSS 类/样式 | — |
| A33 | PreviewGroup: countRender | 已覆盖 | `CountRender func(current,total int) string`（1-based） | T5 |
| A34 | PreviewGroup: current | 已覆盖 | `Current *int` | T5 |
| A35 | PreviewGroup: onChange | 已覆盖 | `OnChange func(current, prev int)` | T5 |
| A36 | PreviewGroup: onOpenChange | 已覆盖 | `OnOpenChange func(open bool, current int)` | T5 |
| A37 | PlaceholderType: progress boolean/object | 已覆盖 | `ImagePlaceholder.Progress *ImageProgressConfig` | T3 |
| A38 | ImageProgressConfig: percent/render | 已覆盖 | `Percent *float32` / `Render func(progress ui.Widget, percent int) ui.Widget` | T3 |
| A39 | CoverConfig: coverNode/placement | 已覆盖 | Cover + CoverPlacement | T1 |
| A40 | Transform/TransformAction/ImgInfo/ToolbarRenderInfo | 已覆盖 | 导出结构/常量/回调 info | T4 |
| A41 | ComponentToken（6 项） | 已覆盖（zIndex 映射层带） | `ImageTokens`；zIndex = BandModal（同 Drawer 先例） | T4 |
| A42 | wg 扩展（Radius/Loading/PreviewSrc/Tokens/HitLabel） | 已覆盖 | 文档/示例/API 表同步 | T1/T4 |

## 性能/内存（P0/P1 优化轮，2027-01-01）

| 项 | 状态 | 证据 | 轮次 |
|---|---|---|---|
| ImageFrom 解码类型直读快路径（YCbCr 全子采样/NRGBA/RGBA/Gray/Paletted；单次预乘） | 已覆盖 | `render/image_test.go` 逐位/子图对照；4K YCbCr 353→77–88ms | P0 |
| ImageRef 共享/预览复用/关闭与切图释放 | 已覆盖 | `render.SharedImageFrom` 32MB/16 项 LRU；`widgets/image_perf_test.go`；100 同源 mount 650→18ms、heap +97→+6.1MB | P0 |
| 软件图片双线性/翻转/90°旋转快路径（≤1 色阶） | 已覆盖 | `raster/software/image_fast_test.go` 7 变换参考对照；拖拽 35.8→~23–29ms、rotate 82→~25–32ms | P0 |
| 预览拆静态遮罩+body/chrome 槽位 + 按钮 hover/禁用原地显隐 | 已覆盖 | `widgets/image_p1_test.go`（hover 像素/缩放节点 identity/zoom-out 原地禁用）；blur zoom 164–190→8–9ms、+0.2MB；探针 zoom/wheel≈0–1ms | P1 |
| backdrop blur 键控缓存 + 整数分块卷积 | 已覆盖 | `software/image_fast_test.go`（同键复用/换键重算）；`widgets/image_p1_test.go`（交互键不变/根遮罩不重建/重开换键）；1080p 单次模糊 161→90–95ms | P1 |
| 占位水墨低分辨率合成 | 已覆盖 | `widgets/image_test.go` 彩色像素占比 + 探针 phAnimP95 5–8→1.0ms | P1 |
| ImageGroup previewItems 缓存/索引 | 已覆盖 | `widgets/image_p1_test.go` cached slice；Build 一次 map 索引替代每 thumb 分配 | P1 |
| 缩略图降采样 ImageRef（DPR 感知/共享） | 已覆盖 | `render/image_test.go`/`widgets/image_p1_test.go`；4K→192×108 83KB、预览取全图关闭释放；100 共享 4K 缩略图 mount 15.3ms/heap +5.1MB | P1 |

## 待办概览

- T0–T8 完成；P0/P1 性能/内存优化已完成；待 stage → task verify → 全量门禁 → task close。
- 已知限制：OPEN-IMG-MOTION（动效细节）；停点：全量门禁 PASS 后真窗复验/提交授权。
- 反馈轮已修：遮罩铺满/窗口 resize 同步、`mask.blur` 背景模糊、旋转/翻转/方向按钮像素生效。
