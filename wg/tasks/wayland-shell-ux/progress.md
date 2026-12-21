# wayland-shell-ux · 进度（2026-12-18）

## 状态

- SPEC_RED：用户反馈已导入（feedback.json）。
- 实现完成：待 VM 复验收口后 verify → 合并全量门禁 → CLOSED。

## 改动

- `wg/platform/wayland/shell_linux.go`
  - `nativeTextInput`：`WG_IME`/`WG_IME_LEGACY` 显式分流 D-Bus 后端。
  - 装饰协商：`zxdg_decoration_manager_v1` → server_side（csdH=0）；
    GNOME 无管理器 → csdTitleH=30 自绘。
  - 去掉启动 min/max 固化；首帧缓冲定尺寸。
  - `applyConfigure`：客户区=surface−csdH；`set_window_geometry`；最大化态
    同步 presenter；标题栏文字跟随 SetTitle。
  - 指针事件走 `Window.input*`（CSD 标题栏/边缘/客户区分流）。
- `wg/platform/wayland/csd_linux.go`（新增）
  - zxdg_toplevel_decoration 封装；标题条绘制（5x7 位图 2×、按钮、主题色）；
    `csdEdges`（6px 四边/角，xdg resize_edge 位）；按钮命中/双击判定；
    拖动 `Move`、缩放 `Resize`、最小化/最大化/关闭；主题色推导。
- `wg/platform/wayland/wl.go`
  - xdg_toplevel：Maximized 状态解析；SetMaximized/UnsetMaximized/
    SetMinimized/Move/Resize。
- `wg/platform/wayland/presenter_linux.go`
  - `pending [2]geom.Rect` 每缓冲累计脏区（修整页闪）；
  - CSD：staged=surface 尺寸、内容 y+titleH、标题条绘制、主题/标题/
    最大化态重绘；seg 与 staged 尺寸不一致时跳过呈现。
- `wg/platform/wayland/shm.go`
  - `ShmSegment.Close` 显式 destroy wl_buffer/pool 并从分发表摘除
    （resize 每步重建段不泄漏）。
- `wg/platform/wayland/binder_linux.go` / `ti_method_linux.go`
  - text-input caret 矩形 +CSD y 偏移（SetCaretOffset）。
- 测试：`csd_linux_test.go`（csdEdges/按钮/绘制/Submit 偏移）、
  `presenter_damage_linux_test.go`（每缓冲脏区）。
- 探针：`wg/internal/gate/probes/wayland_shell_ux_test.go`。

## VM 真窗证据（GNOME Wayland 42）

- 标题栏：`input - wg - wayland`，—/□/× 可见；深色主题标题条随主题变深。
- 拖动：标题栏 (500,92)→(600,192) → 窗口 (102,77)→(202,177)。
- 最大化/还原：按钮点击→整屏，按钮字形 ▣；再点→1000×630（保留缩放后尺寸）。
- 边缘 resize：右边缘 900→1000；trace configure 991/995/1000，客户区
  1000×600，整帧无黑块。
- 关闭：按钮→进程退出（pgrep 无 wg-input-new）。
- 滚动：40 档滚轮连续 6 帧截图无空白/整页闪。
- 单测（客机）：CSD/脏区/ti3 用例全 PASS（`/tmp/wg/test-wayland.log`）。

## 环境边界

- IBus daemon 在本轮早前被 fcitx5 的 IBus 兼容地址文件冒充（
  “current session already has an ibus-daemon”）；已按 PID 停 fcitx5、
  清 stale `-unix-0` 并 `systemctl --user restart
  org.freedesktop.IBus.session.GNOME` 恢复。gnome-shell 的 IBus 上下文
  需重新登录会话后完全恢复（preedit 出字留待用户复测）。
- sway/wlroots（有 zxdg_decoration）走 server_side，CSD 不启用。
