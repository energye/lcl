# linux-live-resize-native · 进度（2026-12-20）

## 状态：A/B/C 已实现并 VM 机制验证，待用户真机复测；D 条件成立待专项

- 本轮只做问题整理与量化，不改代码。
- 新产物已在 VM：`/tmp/wg/wg-input-final2` md5 `b83112bc6f95d74e519d45877219be39`
  （prev=final49）；`run-wl-fcitx.sh`/`run-x11-fcitx.sh` 冒烟 alive=yes。

## 量化证据（平台测试页，当前 build）

| 场景 | 结果 |
|---|---|
| X11 小窗 60 步（600→836×618） | render p50 5.5ms、呈现 0.33–0.5ms；resizeFires 44/60（16.7ms 节流） |
| X11 近满屏 60 步（500→1680×894） | renderUs **17.2ms**（>16.7ms）、resizeFires 57 / schedFrames 34 → 画面跳步 |
| Wayland 小窗 57 步（600→895×677） | render p50 6.5ms / p90 9.0ms；resizeFires 57 / presents 58 |
| Wayland 近满屏 60 步（500→1196×864） | renderUs **20.0ms**、resizeFires 43 / frames 45，单帧超预算 |
| X11 大窗稳定性压测 | input 应用 700×500→1866×894 100 步 resize：ALIVE=yes（未复现退出） |
| 启动回归 | XWayland 20/20 nonWhite=5018 |

## 待取证

- X11 退出：用户现场的 `/tmp/wg/x11-fcitx.log` 尾 + 退出码；
  `journalctl -u gdm3 -u Xwayland`（如可用）对应时间片段。
- 首次拖拽/标题栏无响应：真机 `WG_WL_TRACE=1` 的 `csd: motion/button/resize edge`
  序列；X11 侧 journal。

## 下一步（待确认后开工）

按 plan §3：T1 live-resize 展示层（X11 XRender/回退缩放；Wayland 拖动期
viewport 拉伸；引擎预算驱动整帧重绘 + 输入优先）→ T2 X11 退出取证/根修
→ T3 首拖/标题栏命中 → 全量门禁。
## 2026-12-20 现场取证（用户复测）

### X11 偶发退出 = Xwayland 崩溃（已确认，非应用 panic）

- `x11-fcitx.log` 于 **09:49 停写**（最后是 1866×894 大窗拖动帧，无 panic/错误行）。
- 同时刻 journal（gnome-shell/Xwayland）：
  - `09:49:13 … glamor0: GL error: GL_OUT_OF_MEMORY in glTexSubImage`
  - 连续 `(EE) 0..15: /usr/bin/Xwayland …` 回溯（同秒多次）→ X server 崩溃，
    X11 客户端连接断开，应用退出。
- 触发模式：接近满屏 + 高频 resize，每步整帧 `ShmPutImage→pixmap→CopyArea`
  使 Xwayland 每步重建/更新大尺寸纹理（日志可见每步
  `离屏 pixmap=… 1866x894`、`SHM 段重建`、`8203`(ShmPutImage) 全帧请求）。
- 本机是 vmwgfx/GL 环境，属 GL 资源压力；应用层需要降低纹理 churn 并
  在显示连接丢失时干净记录原因。

### Wayland 首次右下角拖拽：日志证明 resize 已发出

- `wl-fcitx.log:10570`：`button pressed local=1780.4,920.5 surface=1783x923`
  → 紧接 `csd: resize edge=10 serial=7537`（右下角，边=bottom|right），
  随后 configure 1783→1782→1779… 确实进入 resize。
- 后续日志出现 `surface=1703x21`（窗口被拖到只剩 21px 高），再之后的
  按键都落在 21px 的标题栏/按钮上；说明“第一次不灵/按钮错乱”至少部分
  是窗口被拖塌后坐标语义变化所致（当前 input 示例未设最小尺寸）。
- 末尾 `local=1655.5,13.5 surface=1669x906` 两次点击落在 close 按钮区
  （右端 30px），应用被正常关闭（不是崩溃）。

### 结论

1. X11“退出”=Xwayland GL OOM 崩溃（环境+纹理压力），必须降 churn 并
   完善连接丢失日志。
2. Wayland 首拖“无效”≠ resize 未触发；需确认用户操作时窗口是否已塌缩/
   在屏幕边缘被 clamp，并补最小尺寸策略与更大边角命中。
3. 大窗卡顿=每步全量重排+全屏光栅 >16.7ms（17–25ms），输入与 CSD 按钮
   被同一 UI 线程阻塞（既有量化）。

## 2026-12-20 成熟框架源码核对（确认，开工）

- 已直接核对 GTK4 gdksurface-x11.c、Qt6 qxcbwindow.cpp /
  qxcbbackingstore.cpp、Qt Wayland qwaylandwindow.cpp、Wayland 协议。
- 修正：删除“拖动冻结+应用侧空提交拉伸”主模型（非 GTK/Qt 行为）；
  采用 **frame clock/sync counter + Configure 合并 + 容量缓冲 + 内容最小
  尺寸**；软件全帧若仍超预算，再按 Chromium 合成器模型上渲染线程快照。
- 结论与施工顺序写入 plan §7；任务作废上一版 §6 的主导思路（保留为
  备注，不再实施）。
- 状态：参考确认完成，按 plan §7 A→B→C→D 开工。

## 2026-12-20 A/B/C 实施记录（已落代码，VM 机制验证）

### A · Wayland 合成器帧节拍 + Configure 合并

- `platform/wayland/presenter_linux.go`：
  - 每次 buffer 提交**之前**发 `wl_surface.frame`（回调绑定本次 commit，
    提交后再请求会等不到）；回调前 `FrameReady=false`，呈现与渲染都被
    闸门挡住（Qt `waitForFrameSync` 同语义）；
  - `frameSyncTimeout=100ms` 兜底：隐藏/最小化表面收不到回调时放行，
    帧泵不停摆；
  - 删除 `CommitResizeStretch`（应用侧分数缩放空提交拉伸模型），
    viewport destination 只在正常帧提交时设置。
- `platform/wayland/wire.go`：wl_callback done 后从对象表摘除（无 destroy
  请求，避免每帧泄漏一个对象）。
- `platform/wayland/shell_linux.go`：`applyConfigure` 只更新平台几何账本
  （surface/client/presenter/`ClientSizeChanged`），引擎 Relayout 记
  `resizeDirty` 并在 `presentIfNeeded` 帧首一次性 `flushPendingResize`
  （GTK `next_layout`：拖动中多条 configure 合并为一次）。
- `presentIfNeeded`：帧回调未到则保留 `renderPending`，回调到达再派发
  渲染（UI 线程在等待期间可处理输入）。

### B · X11 容量缓冲 + Configure 合并

- `platform/x11/presenter_linux.go`：
  - 离屏 pixmap 改容量池：`pmCapW/H = nextPow2(逻辑尺寸)`，容量内只换
    逻辑尺寸不 CreatePixmap（原每步 Free/CreatePixmap → Xwayland 每步
    重建 GL 纹理，接近满屏拖动触发 `GL_OUT_OF_MEMORY` 的放大源）；
  - SHM 段改容量池：`need ≤ size < 2×need` 复用，超过 2×才收缩；新段
    按 2 的幂增长；
  - staged 帧缓冲容量复用（新尺寸超过容量或容量 ≥2×才重分配）。
- `platform/x11/shell_linux.go`：ConfigureNotify 只记几何与
  `resizeDirty`，帧首 `flushPendingResize`；sync counter 仍在整帧上屏后
  ack（Qt `updateSyncRequestCounter` 语义）。
- `raster.Backing.Reset` + `composite.Compositor.Resize` 复用帧缓冲容量
  （Qt backingstore 段复用阈值），减少拖动每步分配/清零抖动。

### C · 内容最小尺寸

- `examples/internal/launcher`：示例窗口显式最小尺寸（input 400×300，
  其余 320×240）——GTK `compute_toplevel_size` 语义的显式等价，禁止
  拖成标题栏互叠的 21px 塌缩态。
- CSD 边/角命中已是 GTK 语义（边 8px、角 12px），本轮到真机复验。

### VM 机制验证（2026-12-20）

| 项 | 结果 |
|---|---|
| 双壳 selftest | X11/Wayland 均 EXIT=0；剪贴板/多窗 OK |
| X11 XWayland 10 轮 × 42 步大窗 resize（600→1800×900） | ALIVE=yes，journal `GL_OUT_OF_MEMORY|Xwayland EE` = **0** |
| X11 WM_NORMAL_HINTS | `min 400×300`；wmctrl 请求 200×150 被 WM 收到 400×300 |
| Wayland 帧节拍 | 45 步 `swaymsg resize set`（800×600→1180×936）：resizeFires=12 / presents=13，一 configure 一帧（无背靠背渲染） |
| GNOME Wayland 首次拖拽（input 示例，CSD） | 第一次边缘拖拽命中 `resize edge=1`，surface 900→950；CSD 关闭按钮可点 |
| 近满屏全帧成本 | X11 1660×1030 render max 39.6ms（常规 ~16.8ms）；Wayland 1180×936 max 19.7ms（>16.7ms）→ **触发 plan §7 D 条件** |
| 空闲 C14 | 静止窗仍按需出帧（旧/新产物同口径；platformtest 页有持续重绘源，非本轮回归） |

### 结论

- A/B/C 已实现并通过机制级真机验证；X11 纹理 churn 已从 420 步大窗
  压测中消失（0 GL OOM）。
- 全帧光栅在近满屏仍 >16.7ms（X11 最大 39.6ms、Wayland 19.7ms），
  按 plan §7 第 5 条，D（独立渲染线程 + 不可变帧快照）条件成立，
  作为下一阶段单独立项实施；本轮先交付 A/B/C 给用户真机复测手感。


### 交付产物（用户复测）

- `/tmp/wg/wg-input-final2` 已更新为 final5：md5
  `a705e974c4da82554c50450ed0ce490d`（prev3=final4 47e52b47…，
  prev2=b83112bc…）；`run-wl-fcitx.sh` / `run-x11-fcitx.sh` 冒烟
  alive=yes；双壳 pixels nonWhite=5018 回归不变。

### 复测反馈修复：Wayland CSD 光标与标题栏按钮（2026-12-20）

- 上/下/左/右/四角光标：`inputMotion` 原在标题栏内先设边缘光标又无条件
  覆盖为箭头（上边框永不显示 ns-resize）；离开边缘进入客户区不恢复引擎
  光标（保留边框样式）。修复：`edgeHover` 状态 + `clientCursor` 记忆，
  边缘优先、标题栏内不覆盖、离开后 `restoreClientCursor`（文本/手型等
  不丢）；`Binder.SetCursor` 统一走 `applyClientCursor`。
- 标题栏按钮 hover/press：原实现只置 `chromeDirty` 并发引擎帧请求，但
  引擎无像素脏区时 `Submit` 不发生 → 标题条永不重绘。修复：Presenter
  新增 `requestChromeRepaint`/`drawChromeLocked`/`prepareChrome`，标题栏
  作为壳合成层在 `presentIfNeeded` 自查重绘并上屏（含双缓冲 pending）。
- VM 像素采样：min hover 229→210；max hover 210 且 min 恢复 229；
  press 196；释放后恢复。光标序列：顶边 ns → 客户区 arrow → 左边 ew →
  客户区 arrow → 顶边 ns。
- 探针 wayland-csd-rewrite 增 CSD 光标状态机/标题栏重绘护栏 PASS。
- 产物更新：`/tmp/wg/wg-input-final2` = final6，
  md5 `5e6193f3eaa5293b1e64f76b917d15a7`（prev4=final5 a705e974…）。

### X11 首拖 1–2s / 大窗撕裂修复（P0+P1，2026-12-20）

- 根因（协议层，已对 Mutter 42 源码核对）：EWMH `_NET_WM_SYNC_REQUEST`
  消息 = `WM_PROTOCOLS` ClientMessage：
  `data[0]=_NET_WM_SYNC_REQUEST`、`data[1]=timestamp`、
  `data[2..3]=counter 目标值（低/高）`。壳内此前比对 `MsgType == syncAtom`
  且用 `data[0..1]` 当 counter → 从不 ack。Mutter 每次 resize 冻结合成器
  更新并等 1000ms，超时后 `disable_sync=TRUE` 永久关闭该窗口同步：
  下次拖拽首帧冻结 1–2s → 用户看到的“第一次拖拽不跟随”；
  之后走无同步 resize → 大窗内容撕裂的合成中间态。
- 修复：
  - `EvClientMessage` 按 `WM_PROTOCOLS + data[0]=syncAtom` 识别，
    counter 取 `data[2]|data[3]<<32`；`wmProtocolsAtom` 预缓存（不在事件
    处理里 InternAtom）；新增 `WG_X11_SYNC_TRACE` 轻量日志（request/ack）。
  - `Presenter.onConfigure`：有 sync 的 WM 不做旧尺寸 replay，帧首提交
    新尺寸完整帧后由 `ackSyncPresented` 回 counter；无 sync 的 WM 保留
    旧帧 replay 回退。
  - `shmToPixmap` 移除 trace 模式下的 `conn.Sync()`（拖动路径不再同步等
    X 往返）。
- VM 验证（final7 = diag4，轻量 trace）：
  - 首拖 800×600→1200×800：6 个 sync request 全部在 **22–32ms** 内 ack，
    尺寸按帧连续推进（833×616→866×633→900×650→1000×700→1033×716→
    1200×800），无 1s 冻结。
  - 大窗拖拽 800×600→1500×841：14 个 request 全部 **19–99ms** ack；
    合成器侧连拍 3 帧内容完整（无旧/新拼接），最终尺寸 1500×841。
- 产物：`/tmp/wg/wg-input-final2` = final7，
  md5 `2fa1a1db06d12b4369fc5fce848dc5f5`
  （prev5=final6 5e6193f3…）；双壳 run-*-fcitx.sh 冒烟 alive=yes。
- 探针：x11_xwayland_present 增 `WM_PROTOCOLS`/`data[2]`/`hasSyncRequest`
  护栏；x11_resize_present 更新容量池阈值标记；均 PASS。
