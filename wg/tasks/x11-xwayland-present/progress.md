# x11-xwayland-present · 进度（2026-12-18）

## 状态

- SPEC_RED：用户反馈已导入。
- 根因补齐（三个）：
  1. XID 分配按 +1 步进 → XWayland 严格资源掩码下 GC/字体等资源
     覆盖，PutImage/ShmPutImage 失败或无效 → 窗口背景可见、内容不更新。
     改为按 4 步进（`NewXID`）。
  2. X11 壳未接 MapNotify/UnmapNotify、upload 失败仍清脏区：
     新增 `Presenter.SetViewable`（不可见禁上屏，可见后整帧重放 +
     请求新帧）；`upload` 返回 bool，失败保留 dirty/needsFull 重试；
     `onConfigure` 无 staged 请求帧。
  3. **ShmAttach 后立即 `IPC_RMID`**：XWayland 稍慢时服务器 shmat
     落在 RMID 之后失败（EIDRM）→ ShmPutImage 静默不上屏（Xvfb 快，
     偶发通过）。改为段在 `Release` 时再 Detach+RMID；共享段/GC 延迟
     到窗口可见后创建。
- 探针：`x11-xwayland-present` PASS。

## VM 证据（GNOME Wayland，XWayland）

- 修复后在 XWayland 曾出现完整首帧（`async-x11e.png`）；随后连续调试
  大窗口把 XWayland glamor 打到 `GL_OUT_OF_MEMORY`（journal 23:44），
  该实例后续所有 SHM 上屏被静默丢弃（xcalc 仍正常）、最小探针
  ShmPutImage→GetImage 仍成功 → 属环境退化，需重启会话复验。
- Xvfb :99 回归：ShmPutImage→GetImage 逐像素一致；resize 段重建整帧
  一致；`input --shot` 非背景采样 25582。

## 2026-12-19 X11 空白/卡死复现修复（补充）

- 现象：Wayland 会话里 X11 壳窗口内容完全空白、进程仍在；VM 复现
  日志 `presenter: ShmPutImage Sync 错误: x11: 回复格式非法: 回复序号
  57 != 55`。
- 根因：X11 Conn 属 UI 线程；IBus worker 后台调用 `ScreenOrigin` →
  `TranslateCoordinates`（reply 请求）与呈现 `Sync` 交叉，回复序号错位，
  呈现链停摆。
- 修复：`Binder` 在 UI 线程缓存窗口屏幕原点（Map/Configure/FocusIn
  刷新），`TextInputHost.OriginFn` 只读缓存；新增 `CaretRefresher`
  在原点变化时重发最近 caret（IBus/fcitx 实现；候选随窗口移动）。
- VM 复测：final30/31 X11+IBus 页面正常渲染，日志无 `回复序号`；
  wmctrl 移动窗口后 `caret loc` 135,556→431,709，候选在窗口新位置下方。
- 单测/探针：`TestRefreshCaret`、X11 探针增 cachedOrigin/RefreshCaret
  静态护栏。

## 2026-12-19 XWayland GL_OOM 空白（环境）

- 反复启动/拖动 X11 大窗口后 journal 出现
  `glamor0: GL error: GL_OUT_OF_MEMORY in glTexSubImage`，此后
  ShmPutImage 被静默丢弃，新 X11 窗口全白（进程正常）。
- 判据：Xvfb `DISPLAY=:99 … --shot` 同一二进制渲染正常（非白 25582）。
- 恢复：`/tmp/wg/restart-xwayland.sh`（按 PID kill Xwayland，GNOME 在
  下一个 X 客户端连入时重拉）；VM 复验首屏/中文候选正常。
- X11 真窗验收建议放在会话早期（同 08 §8/§13.7）。

## 2026-12-19 X11 首帧空白/块状（pixmap 双缓冲，最终方案）

- 现象：反复启动 X11 窗口时页面渲染不及时/不完整，有时全页、有时
  “一块一块”；resize/滚动才补齐。
- 根因确认（GetImage 读回）：XWayland 首屏阶段按请求块静默丢弃
  ShmPutImage/PutImage（窗口 pixmap 仍为背景，无 X 错误、无 GL OOM）。
  直接把一帧拆块写窗口 → 可见半帧/块状；定时 sweep 只是 workaround。
- **推翻重写为服务端 pixmap 双缓冲**：
  1. 帧先写离屏 Pixmap（首帧/重建时核心 PutImage 分块写入，对用户不可见）；
  2. 全帧 GetImage 校验 Pixmap，`diff≠0` 保留 dirty 重试；
  3. 完整后单次 `CopyArea` 原子上屏，并读回校验窗口；失败只重试 CopyArea；
  4. 后续脏区 SHM→Pixmap→CopyArea，屏幕上只出现完整帧；
  5. PutImage 编码按 Xproto 修正（format=2/depth=21/pad 22-23）；
  6. 仅 Expose 后上屏（MapNotify 不等于真正可见）；移除定时 sweep。
- VM 复验：final46 连续 **20 次无交互启动 0 空白 / 0 半空白**
  （f46-1..20.png，appNonwhite 均 1957）；X11 探针改为
  ensurePixmap/CopyArea/pmReady/winReady/drawableDiff 护栏并禁止 sweep。

## 2026-12-19 拖拽 resize 闪白（背景 None + sync counter）

- 现象：真实鼠标拖拽改窗口大小，内容与纯背景交替闪。
- 量化：窗口级 xwd 20ms 连拍，拖拽过程出现 ~15 帧 `ink=763`（纯背景），
  与内容帧（152k→198k）交替；根因是 XWayland 每次 Configure 用
  CWBackPixel 自动刷整窗背景。
- 修复：自绘窗口背景改为 None（`CWBackPixmap=None`，服务器不自动
  清屏），内容完全由 pixmap 双缓冲 CopyArea 提供（成熟框架自绘窗口
  同语义）；另实现 EWMH `_NET_WM_SYNC_REQUEST` XSync 计数器
  （Initialize/CreateCounter/SetCounter，Configure 后新尺寸整帧校验
  通过再 ack；VM mutter/XWayland 实测不发 ClientMessage，属 WM 环境
  边界，不影响正确性）。
- VM 复验：final49 拖拽 140 步 xwd 连拍 **0 纯背景帧**（内容 continuous），
  20 次无交互启动仍 0 空白/0 半空白；探针增 CWBackPixmap +
  sync counter 护栏。
