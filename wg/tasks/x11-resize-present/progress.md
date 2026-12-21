# x11-resize-present · 进度（2026-12-18）

## 1. 复现（VM GNOME X11，input 示例）

- 800×600 双击标题栏最大化 → 客户区 1866×894；画面左侧保留 800×600
  旧内容，右侧/底部黑块（复现用户反馈）。
- `WG_X11_TRACE=1`：ConfigureNotify 到达，引擎提交整帧
  `submit frames=2 damage={{0 0} {1866 894}}`、`repaintNow w=1866 h=894`，
  随后无上屏——`Presenter.upload` 的 `len(seg) < w*4*h` 容量门拦截。

## 2. 根因

- SHM 段只在 Start 时按初始客户区 800×600 创建（1,920,064B）；
  窗口放大需 6,672,816B，`upload` 发现段不足直接返回 → 整帧丢失，
  X 窗口未绘制区域呈黑（默认背景）。
- 视口/布局层正确（引擎已重排），缺陷在呈现层段生命周期。

## 3. 修复

- `Presenter.segmentFor(need)`：不足时重建 `NewShmSegment(need+64)`，
  成功替换后再释放旧段（服务器按请求序处理，Detach 安全）；
  `upload` 统一取段，容量检查保留为最后防线。
- 去除 `presentIfNeeded`/`RepaintNow` 对 `p.seg` 的无锁判空；
  `Close` 持锁摘段释放。
- `ShmSegment.Size()`；X11 `ConfigureWindow`（CWWidth|CWHeight，值 4
  字节槽）供集成用例。
- **拖动闪屏（追加反馈）**：窗口底色从 CreateWindow 的黑色改为
  `theme.Color.Background`（Start/主题变化时 CWBackPixel），暴露区即时
  主题色；ConfigureNotify 时 `presenter.onConfigure()` 先按旧缓存 1:1
  重放（交集），随后引擎整帧覆盖——无黑/白空窗。

## 4. 验证

- 真窗：最大化 1866×894、wmctrl 放大 1200×800、缩小 640×480 三种尺寸
  内容均重排 1:1 铺满、无黑块；缩放后点击输入框/打字正常；trace
  `presenter: SHM 段重建 need=6672816 old=1920064`；X 异步错误 0。
- 闪屏（屏幕真值）：真实鼠标拖拽右边界 800×600→1075×600，连续 25 张
  root xwd 扫描旧窗口区域黑像素 **0.00%**、中/新采样点为主题底色 245；
  xwdseq/root 抓帧无 wallpaper/黑闪；换底色前基线见 fl-*.png（旧尺寸
  +10px 黑带/黑区）。
- 机制回归：`wg/platform/x11` 集成用例新增 resize→重建段→整帧
  GetImage 逐像素一致（:99 PASS，`resize 段重建→整帧上屏逐像素一致:
  480x320`）；单测 `ShmSegment.Size`/`ColorPixel` PASS；门禁探针
  x11-resize-present（交叉编译 + segmentFor/onConfigure/CWBackPixel/
  shell 接线静态护栏）。
- 证据：H:/Temp/wg-vm/{resize-max.png,resize3-max.png,rs-wmctrl-grow.png,
  rs-wmctrl-shrink.png,resize3.log,rs4.log,rs5.log,drag-scan.txt,
  x11-resize-int.log,seq-*.xwd}。
## 5. 收口

- 与 linux-ime-ibus-fix 合并一次全量门禁；两任务 verify→close；
  停用户真窗复验与提交授权（未授权不提交、不 push）。
