# x11-resize-present · 计划（反馈任务，2026-12-18）

> 来源：用户 VM GNOME X11 实测：input 窗口调整大小/最大化后右侧/底部整片
> 黑色，内容不随窗口铺满。归属 Host/Shell（X11 壳呈现链路）。

## 1. 复现与根因

- 复现：input 800×600，双击标题栏最大化 → 客户区 1866×894；
  左侧仍是 800×600 旧内容，右侧/底部黑块。
- `WG_X11_TRACE=1` 证据：`ConfigureNotify` 到达，引擎已按新尺寸重排并
  提交整帧（`submit frames=2 damage={{0 0} {1866 894}}`、
  `repaintNow w=1866 h=894`），但 **Presenter.upload** 中
  `len(seg) < w*4*h` 直接 return——SHM 段仍是 Start 时按 800×600
  分配的 1,920,064 字节（需要 6,672,816）→ 整帧没有上屏。
- 即：视口/布局层正确，**呈现层段容量未随窗口增长**。

## 2. 修复

- `Presenter.segmentFor(need)`：容量不足时 `NewShmSegment(need+64)`
  重建并 **按请求序安全释放旧段**（ShmDetach 排在既有 ShmPutImage 后），
  容量足够则复用；`upload` 统一经它取段。
- 去除 `presentIfNeeded`/`RepaintNow` 中对 `p.seg` 的无锁判空（改由
  upload 内部处理）；`Close` 持锁摘段后释放。
- `ShmSegment.Size()` 暴露容量；X11 协议补 `ConfigureWindow`
  （CWWidth|CWHeight）供集成用例。

## 2.1 拖动缩放闪屏（用户追加反馈）与过渡帧

- 根因二：X 窗口底色在 CreateWindow 时为黑色（0x000000），拖动缩放时
  新暴露的客户区被服务器立即填黑，下一帧到达前形成黑/白闪；
  且未实现 `ResizePresentExact` 的过渡帧（旧内容 1:1 交集 + 底色填边）。
- 修复：
  - `Presenter.applyBackground`：Start 与主题变化时把窗口底色设为
    `theme.Color.Background`（CWBackPixel），暴露区即时为主题色；
  - `Presenter.onConfigure`：ConfigureNotify 时先按旧缓存 1:1 重放
    （intersection），新暴露区由窗口底色填充，随后引擎整帧覆盖；
  - 外壳 ConfigureNotify → `presenter.onConfigure()` 先于引擎 resize。
- 验证（屏幕真值）：真实鼠标拖拽右边界放大（800×600→1075×600）期间
  连续 25 张 root xwd，旧窗口区域黑像素 **0.00%**，中/新采样点均为
  主题底色 245/内容白；稳态与放大/缩小截图内容 1:1 铺满无黑块。

## 3. 验证

- VM 真窗：最大化（1866×894）、wmctrl 放大（1200×800）、缩小
  （640×480）三种尺寸，内容均按新视口重排并 1:1 铺满、无黑块；
  缩放后点击输入框可继续输入；trace 见 `SHM 段重建 need=6672816
  old=1920064`，X 异步错误 0。
- 机制回归：`wg/platform/x11` 集成用例新增“窗口增长→重建段→整帧
  GetImage 逐像素一致”；单测覆盖 `ShmSegment.Size`；门禁探针
  `x11-resize-present` 交叉编译 + 静态护栏（segmentFor/upload）。
- 全量门禁 + IBus 修复任务一并回归（两任务合并一次门禁）。

## 4. 非目标

- 不改引擎布局/视口语义（已验证正确）；不改 Wayland 壳（其呈现按
  configure 重建 wl_shm 段，P3 已覆盖动态尺寸）。