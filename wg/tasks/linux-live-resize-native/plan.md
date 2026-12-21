# linux-live-resize-native · 问题整理（2026-12-20）

> 用户复测反馈：小幅窗口已有改善，但**接近屏幕尺寸时拖拽仍明显卡顿**；
> 两壳拖动时窗口其它功能（标题栏按钮）无响应；首次拖拽边框常不生效；
> X11 偶发应用退出。目标手感对齐系统原生应用（gedit/Nautilus）。

## 1. 症状 → 代码链路 → 现状证据

| # | 症状 | 代码链路 | 现状证据/结论 |
|---|---|---|---|
| P0-1 | 窗口接近屏幕大小时拖拽非常卡（X11 + Wayland） | Configure → `scheduler.RequestResize`（16.7ms 节流）→ `Container.Resize`（整树 Relayout）→ 整帧 `composite.DrawTree`（全屏光栅）→ Presenter 整帧上传 | **已量化**：平台测试页 1680×894 X11 render **17.2ms**、1196×864 Wayland render **20.0ms**（>16.7ms 帧预算）；真实 input 应用更重。X11 `resizeFires=57/schedFrames=34`——渲染跟不上 configure，画面跳步 |
| P0-2 | 拖动中标题栏按钮/其它功能卡顿无响应 | 所有输入事件、CSD 标题栏命中/悬停、帧渲染都在**同一 UI 线程**；一帧 17–25ms 时事件排队 | 结构确定；Wayland CSD 按钮完全在客户端线程（`csd_linux.go inputMotion/inputButton`）；X11 内部按钮同理，VM 单核/少核时 WM 标题栏也被 CPU 挤占 |
| P0-3 | 首次拖拽边框卡顿/常不生效，需重新放到边框再拖 | ① 首屏/启动阶段帧成本叠加；② Wayland CSD：边缘命中依赖最近 `ptrX/ptrY` 与 `surfaceW/H`，`xdg_toplevel.resize` 需按下 serial；③ X11：拖拽边框由 WM/合成器负责，客户端 CPU 峰值时表现为卡/丢首拖 | **未闭环**：需真机 `WG_WL_TRACE`（`csd: motion/button/resize edge`）与 X11 journal/日志确认，不先猜 |
| P0-4 | X11 偶发应用直接退出 | `App.Run` 读/写错误即返回（连接 EOF/ErrBadReply 等）；XWayland GL_OOM 会静默丢图或断连；SHM 大段高频重建 | **未复现**：100 步 700×500→1866×894 高频 resize 后进程仍 ALIVE；需用户退出时的 `/tmp/wg/x11-fcitx.log` 尾（含 `应用窗启动失败`/`EOF`/`回复序号`）与 `journalctl -u gdm/Xwayland` 片段 |
| P0-5 | “不丝滑”：窗口边框跟随手，但内容按帧跳 | Wayland：整数倍依赖合成器拉伸旧缓冲；X11：过渡帧仍是 1:1 旧内容+背景填边（`ResizePresentExact` 默认），大窗口下一帧 17–25ms，视觉上内容落后窗口 | 平台测试显示小窗更新 1:1；大窗帧预算超限直接表现为跳步。原生 GTK/Qt 靠 GPU 合成/层缓存维持 60fps；纯软件全帧重光栅在 1080p+ 不可持续 |

## 2. 根因归纳（按依赖顺序）

1. **交互 resize 期间每步都做“全量重排 + 全屏重光栅 + 整帧上传”**，成本随窗口面积增长；超过一帧预算后 UI 线程被占满 → P0-1/P0-2/P0-5。
2. **缺少“窗口几何立即跟手、内容分级刷新”的 live-resize 展示层**：
   - Windows 有 DWM 拉伸旧帧兜底；Wayland 整数倍目前靠合成器拉伸，但 CSD 窗口在客户端 commit 前 surface 尺寸不变，实际仍受全帧渲染节奏限制；
   - X11 无合成器拉伸，过渡帧又是 Exact 模式，大窗口下每步之间只能显示旧尺寸内容+背景条。
3. **UI 线程没有为 resize 让路**：configure/pointer/IME 事件与 17–25ms 全帧串行；CSD 按钮、hover、首次边缘命中都排在同一队列后面。
4. **X11 退出与首次拖拽属于“待证据”项**：不是当前性能修复的自然结果，必须拿到用户现场日志/复现条件再定根因。

## 3. 修复方向（成熟框架语义，不动 engine 像素基线）

### T1 · live-resize 展示层（解决 P0-1/2/5，最高优先）

原则：**窗口尺寸每拍立即跟手（便宜），内容重绘按帧预算分级（贵）**。

- X11：
  - Configure 后用 **XRender（Render 扩展）把上一张完整 pixmap 服务器端缩放到新客户区**并 CopyArea 上屏（单次服务端合成，微秒级）；无 Render 时回退小尺寸 CPU 最近邻（阈值像素数），超出阈值只重定位/填背景。
  - 新帧生成后按正常双缓冲覆盖；拖动空闲再做一次整帧清晰重绘/校验。
- Wayland：
  - **连续 resize 期间统一用 wp_viewport 拉伸旧缓冲**：configure ack 后立即更新 destination + 空提交（整数/分数同路径），保证 window geometry 与内容同步；新完整帧到达后切回正常 buffer 映射。
  - 分数/整数切换、无 viewporter 的回退保持现有 buffer_scale 语义。
- 引擎：
  - resize 渲染改为**预算驱动**：上一帧 > 帧预算时，连续 configure 只更新展示层（stretch），完整 Relayout+光栅按“最多 30fps 或预算允许”执行；停止拖动 1 帧内补最终清晰帧。
  - 帧泵每帧先 drain 输入/IME，再决定是否渲染，保证按钮/hover 响应。

### T2 · X11 偶发退出（P0-4）

- 先取证：`App.Run` 返回前排一条持久错误日志（原因、conn 状态、最近 asyncErr）；用户现场 `x11-fcitx.log` + Xwayland journal。
- 若确为 XWayland GL_OOM/断连（环境），应用层按成熟语义：记录原因、干净关闭；若为协议错误（BadLength/BadReply），逐请求审计（SHM 段重建、CopyArea/PutImage 边界、idle 全帧路径）。
- 复现脚本：大窗口 100+ 步 resize + 最大化/还原 + 剪贴板/IME 混合，跑 10 轮统计退出率。

### T3 · 首次拖拽/标题栏可点（P0-3）

- Wayland：CSD 边缘按下日志补 `surfaceW/H、ptr、edge`；确认首帧 configure 完成后 `ptrX/ptrY` 已刷新；必要时在 enter 后即预热边缘状态。
- 首次拖拽与启动帧成本解耦（T1 后 UI 空闲）；若仍不生效，查 activation 首击是否被合成器吞掉/复现。
- X11：首拖由 WM 负责，T1 降低客户端 CPU 后复验；仍卡则抓 Xwayland/journal。

## 4. 验收判据（真机 + VM）

- 1080p 近满屏（如 1680×900）连续拖拽：**窗口几何更新 ≥60 次/s 跟手**；内容清晰帧 ≥30fps；停止后 100ms 内出现完整清晰帧。
- 拖拽期间标题栏按钮 hover/点击、关闭/最大化可响应（事件延迟 P95 <50ms）。
- X11 大窗口 10×100 步 resize 压测 **0 退出**；退出时日志能给出原因。
- 首次拖拽边框一次成功（5/5），无需二次放置。
- 回归：X11 20/20 启动 0 空白；双壳 selftest/剪贴板/IME 通过；门禁全绿后收口。

## 5. 明确不做

- 不以“降低拖动频率/关闭动画”作为体感修复；
- X11 不用定时整帧重发 sweep；
- 不在 UI 线程外并发碰场景树；所有展示层与引擎数据面仍按 C21 串行。
## 6. 架构重写决策（用户拍板：要最优，宁可推翻重写）

对齐参考：Windows DWM 的 live-resize 拉伸模型、Wayland/GTK 的 surface+frame
节拍、Qt raster 的 backingstore 增量刷新、Chromium 的合成器分层。结论：
**Linux 窗口层重写为“壳级交互 resize 会话 + 表面合成”，删除“每个
Configure 都整树重排+全屏光栅+整帧上传”的编排。**

### 6.1 新模型（大白话）

- 窗口 = 一块“表面”。拖动改大小时，壳只做两件事：
  1) 把窗口表面几何立刻改到新尺寸；
  2) 把上一张完整帧**拉伸**铺满新表面（X11 用服务器端 Render 缩放；
     Wayland 用 viewport destination + ack 后空提交）。
- 引擎的全量重排/光栅不再跟着每个 Configure 跑：拖动会话期间不重排，
  松手或空闲后一次 Relayout + 全屏光栅 + 最终清晰帧。
- 输入、IME、CSD 标题栏按钮始终在 UI 线程优先处理；拖动期间 UI 线程
  只做协议级表面更新（微秒级），不再被 17–25ms 光栅阻塞。

### 6.2 重写清单

**X11（platform/x11/presenter_linux.go + 新 render_linux.go）**
- 容量 Pixmap：按 2 的幂容量创建一次，窗口尺寸变化只在容量内复用
  （禁止每步 FreePixmap/CreatePixmap → Xwayland 纹理重建/GL OOM 的源头）。
- Render 扩展：QueryExtension("RENDER") + QueryPictFormats 取 RGB24
  PictFormat；源/目标 Picture；拖动过渡帧用 SetPictureTransform+
  Composite 服务器端缩放旧 pixmap 到新窗口（不整帧上传）。
- 保留原子 CopyArea 双缓冲/启动读回校验；拖动会话内不做整帧 GetImage。
- （阶段二）Present 扩展帧节拍替代“无节拍写窗口”，对齐合成器 vsync。
- App.Run：显示连接断开/协议错误时写持久原因日志（退出前）。

**Wayland（platform/wayland/presenter_linux.go + shell_linux.go）**
- 拖动会话期间统一启用 wp_viewport：configure ack 后 set_destination(新尺寸)
  + 空提交 → 旧缓冲当拍拉伸；整数/分数同一路径（结束后恢复 buffer_scale）。
- wl_surface.frame callback 作为提交节拍（每个合成器帧最多一帧）；
  容量池复用保留。
- 拖动期间不调用 engine Resize；会话结束落地最终尺寸并渲染清晰帧。

**引擎编排（container/scheduler 接入，不改像素契约）**
- Shell 发起 ResizeSession：几何变化只更新宿主尺寸账本；Relayout 延迟到
  会话结束（或内容刷新预算点）。
- 输入/IME/光标事件先于渲染；拖动会话中禁止整帧重光栅。
- 会话结束：应用最新尺寸 → Relayout → 全屏光栅 → 清晰帧上屏。

**稳定性/首拖**
- 窗口最小尺寸：会话内最小 content 尺寸 = Spec.Min；示例补默认
  （input 示例 400×300），禁止拖成 21px 标题栏重叠态。
- CSD 边角命中对齐 GTK：边 8px、角 12px，按下即 xdg_toplevel.resize；
  首拖日志保留 csd motion/button/edge 便于复验。
- X11 首拖由 WM 负责；容量/会话模型把客户端 CPU 占用降到协议级后复验。

### 6.3 验收

- 近满屏拖动：窗口几何每拍跟手（≥60 次/s），内容拉伸不跳；
  松手 1–2 帧内清晰；拖动期间 CSD 按钮 hover/点击正常。
- X11 100+ 步大窗 resize 0 Xwayland 崩溃、0 应用退出；
  20/20 启动 0 空白回归。
- Wayland 首拖 5/5 一次生效；scale=1/2 拖动无协议错误。
- 双壳 selftest/剪贴板/IME 回归；随后全量门禁。

### 6.4 不做

- 不再给现有“每 Configure 全量渲染”打预算补丁；
- 不为通过验收降低拖动事件频率/关闭交互；
- GPU 渲染属 M5 独立维度，本轮先把窗口行为/合成语义对齐软件可实现的成熟模型。

## 7. 成熟框架源码核对与蓝图修正（2026-12-20）

参考源码（直接实现，非二手描述）：
- GTK4 `gdk/x11/gdksurface-x11.c`：
  - `_NET_WM_SYNC_REQUEST` 两个 counter（update/extended），
    `gdk_x11_surface_begin_frame/end_frame` + frame clock
    (`before-paint`/`update`)；`pre_damage` 发奇数 counter，`end_frame`
    发偶数/ack；
  - 外部位移/尺寸走 `next_layout` + `resize_count` + freeze_updates，
    帧钟下一拍重绘；不在 Configure 内同步整帧渲染；
  - `compute_toplevel_size` 把内容 min_width/min_height 写入
    `WM_NORMAL_HINTS`（GTK 窗口永远有内容最小尺寸）。
- Qt6 `qxcbwindow.cpp`：注册 `_NET_WM_SYNC_REQUEST` counter；Configure
  只 `handleGeometryChange` + 小窗时 synthetic expose；`updateSyncRequest
  Counter` 在 backingstore flush 后调用（我们当前 ack 位置同义）。
- Qt6 `qxcbbackingstore.cpp`：MIT-SHM 缓冲**容量复用**（新尺寸更大或
  容量≥2×新尺寸才重建）；无 SHM 时服务端 pixmap + pending 区域，仅
  脏区 flush、expose 时 CopyArea；`flush()` 末尾才 sync ack；绘制由
  expose/update 驱动，不做每 Configure 全帧上传。
- Qt Wayland `qwaylandwindow.cpp`：`wl_surface.frame` callback +
  `waitForFrameSync` 节拍；`applyConfigure` 在 GUI 线程应用；可选
  `QT_WAYLAND_RESIZE_AFTER_SWAP`；viewport 仅用于 fractional scale。
- Wayland 协议：客户端必须提交新尺寸 buffer；合成器不会替客户端把
  旧 buffer 改尺寸（[Interactive move and resize] 文档/实现）。
- GTK4 渲染器为 GL/Vulkan（GPU 场景图）；Qt raster 是 UI 线程
  backingstore（与本引擎同类，靠节流+区域刷新+高效光栅）。

### 修正结论（推翻上一版“冻结+拉伸”核心）

1. **不以应用侧冻结内容/空提交拉伸作为主模型**（GTK/Qt 均不这样做；
   Windows DWM 的旧帧拉伸是 OS 合成器行为，不可冒充 Linux 框架语义）。
2. **正确模型 = 帧钟 + Configure 合并 + 每帧正常提交**：
   - Configure/Expose 只更新几何账本与脏区，**不在事件处理器里同步
     Relayout/全屏光栅**；最新尺寸在帧钟下一拍统一应用（多次 configure
     合并成一次）。
   - Wayland：`wl_surface.frame` callback 作为提交节拍（当前完全缺失）；
     commit 新尺寸 buffer 每帧一次（参考 Qt）。
   - X11：`_NET_WM_SYNC_REQUEST` counter 握手（已有雏形）+ 帧钟节拍；
     客户端发起的 resize 期间按 GTK freeze-updates 语义冻结提交，收到
     configure 后一帧落地；ack 在 flush 之后（同 Qt）。
3. **缓冲模型对齐 Qt backingstore**：
   - SHM/离屏 pixmap 按容量复用（新的更大或容量≥2×新尺寸才重建；
     当前 Wayland 池已按 2 的幂，X11 改容量 pixmap）；
   - X11 保留服务端 pixmap+pending 区域，只 flush 脏区、CopyArea 上屏；
     删除拖动每步整帧 GetImage 读回（启动校验保留）。
4. **内容最小尺寸**：按 GTK `compute_toplevel_size` 语义，窗口 min 尺寸
   来自根内容测量（wm 组件的最小尺寸），不再允许拖到 21px；示例窗口
   显式给出自然最小值。
5. **大窗性能路径**：
   - 先落帧钟+合并+容量缓冲，用 input 示例在近满屏量化每帧成本；
   - 若软件全帧光栅仍 >16.7ms（目前 17–25ms），按 Chromium 合成器模型
     引入**独立渲染线程 + 不可变帧快照**（GTK4 的 GPU 渲染线程/Chromium
     Viz 同类语义），UI 线程只做事件与布局，不在 UI 线程整帧光栅；
   - GPU 渲染后端仍属 M5，不在窗口行为层混合。
6. **Xwayland GL OOM**：容量缓冲+帧钟限频减少纹理重建；连接丢失在
   App.Run 退出前写持久原因日志；该 VM 的 vmwgfx GL OOM 属环境边界，
   但不得被我们的每 Configure 全帧上传放大。

### 施工顺序（确认后）

A. Wayland `wl_surface.frame` 节拍 + Configure 合并（引擎调度器把
   resize 应用移到帧首）→ 观测 input 示例 resize 帧率/输入延迟。
B. X11 sync counter 帧节拍 + 容量 SHM/pixmap + 删除拖动读回。
C. 根内容最小尺寸 → WM_NORMAL_HINTS / xdg min_size；CSD 边角与 GTK
   装饰 margin 对齐；首拖复验。
D. 若 A/B 后全帧成本仍超预算：渲染线程快照改造（独立立项评审）。
E. 全量回归+门禁。

### 实施状态（2026-12-20）

- A/B/C 已实现并通过 VM 机制验证（详见 progress.md）；final5 已替换
  `/tmp/wg/wg-input-final2`（md5 `a705e974c4da82554c50450ed0ce490d`），
  待用户真机复测手感。
- D 条件成立：近满屏全帧 X11 ~16.8ms（max 39.6ms）、Wayland max
  19.7–32.3ms，均出现超 16.7ms 帧；按本计划作为下一阶段独立专项
  （渲染线程 + 不可变帧快照）评审后实施。
- E 待用户复测收敛后执行（全量门禁需本轮明确授权）。
