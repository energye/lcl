# wayland-shell-ux2 · 进度（2026-12-18）

## 状态

- SPEC_RED：用户四项反馈已导入。
- 实现完成：光标（CSD 边缘+控件语义）、标题栏系统字体、GNOME 显式
  模块走 D-Bus IBus、text-input enter 重发 enable；IBus 会话已按用户
  授权重启 GDM 恢复并实测默认 `wg-input-new` 可切换/中文。
- VERIFIED：tree=e43a3808（探针 wayland-shell-ux2 PASS）。待用户复测
  → 合并全量门禁 → CLOSED。

## 改动

- `wg/platform/wayland/shell_linux.go`
  - `nativeTextInput` 尊重显式输入法模块：`GTK_IM_MODULE`/
    `QT_IM_MODULE`/`XMODIFIERS` 含 ibus/fcitx 时走 D-Bus 后端；
    GNOME 会话（GTK_IM_MODULE=ibus）默认直连 IBus，sway 无显式模块
    仍走 text-input-v3。
  - App 绑定 cursor shape manager；进入时缓存 pointer serial；离开
    /enter 恢复语义光标。
- `wg/platform/wayland/ti_method_linux.go`
  - text-input `enter` 时按当前编辑语义重发 enable/content_type/caret；
    修输入源切换（leave→enter）后原生通道不再失联。
- `wg/platform/wayland/cursor_linux.go`（新增）
  - `wp_cursor_shape_manager_v1`（shape device set_shape）优先；
  - Xcursor 主题解析（Xcur TOC/image chunk、ARGB 预乘像素、hotspot、
    尺寸 24 优先），Yaru/Adwaita/DMZ-White/default 目录；
  - `setCursorKind/applyCursorKind/applyXCursor`；`cursorForEdges`
    （ns/ew/nwse/nesw）。
- `wg/platform/wayland/shm.go`
  - `NewSegmentFormat`（ARGB8888）；`ShmSegment.Close` 显式 destroy
    wl_buffer/pool。
- `wg/platform/wayland/binder_linux.go`
  - `SetCursor` 把 `platform.Cursor` → 语义光标。
- `wg/platform/wayland/csd_linux.go`
  - `drawCSD` 方法化；`drawCSDTitleText` 用 `text.LayoutText` +
    `GlyphMaskBackend` 灰度 AA（1/4px pen），位图仅兜底；
  - `inputEnter/inputMotion` 设置边缘/标题光标；edge 判 8px。
- 测试：`cursor_linux_test.go`（XCursor 解析、kind->shape）；
  `csd_linux_test.go` 标题墨迹断言放宽为“非底色像素”。

## VM 证据（GNOME Wayland 42）

- 标题栏：`Input 输入框 · wg 功能窗 · wayland 壳`（Noto CJK 抗锯齿，
  浅/深主题均正确）；旧 5x7 位图不再使用。
- 光标：悬停色块→`binder: SetCursor 2`/`cursor: xcursor kind=pointer`；
  输入框→`SetCursor 3`/`kind=text`（I-beam 截图）；右边缘→`kind=ew`。
- 输入：默认 `wg-input-new`（GNOME 会话继承 `GTK_IM_MODULE=ibus`）点击
  输入框→`a`；顶栏中文源→Shift→preedit `ni hao`+候选 `1.你好 2.你号…`
  （截图 default-cn4.png）；`WG_IME=ibus` 直连同链路通过。
- 会话：按用户授权临时自动登录重启 GDM 后为全新 Wayland 会话
  （IBus active，输入源 en/中文可选）；`WaylandEnable=true` 保持。
- text-input-v3：输入源切换 leave→enter 重发 enable 修复已落地；
  VM GNOME 42 的 shell-IBus↔mutter 桥接仍不产 preedit（环境边界），
  故 GNOME 会话按显式模块走 D-Bus（08 §13.5）。
