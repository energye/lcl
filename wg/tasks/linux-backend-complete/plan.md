# linux-backend-complete · 计划

## 目标

以 GTK3/Qt5/Chromium 的 Linux 后端能力为基线，补齐 wg 引擎
`platform/x11`、`platform/wayland` 的桌面级功能，并给出功能矩阵与
VM 完整功能测试。矩阵见 `docs/wg-engine/09-LINUX-BACKEND-MATRIX.md`。

## 架构原则

- 平台契约（`platform.Spec/Window/Services`）优先：先扩接口，再落两壳；
- 剪贴板/键盘/缩放等共享语义分别落在平台层（`platform/linux`）与壳内，
  不让引擎核心感知平台细节；
- 多窗口按“每窗一个 Binder/Presenter + App 级窗口表”路由，事件按
  window/surface 查表，呈现泵遍历全部窗口；
- Wayland 只使用标准协议（wl_data_device_manager v3、wp_fractional_scale_v1、
  wp_viewporter、xdg_activation_v1、xdg_toplevel 状态），X11 只使用
  EWMH/ICCCM/XKB 标准请求；
- 不采用定时 sweep/伪造输入等 workaround。

## 范围

### P0（本轮交付）

1. 平台契约：`WindowState/WindowStateController/TopmostController`；
   `Spec` 增 Fullscreen/AlwaysOnTop/Min/Max 尺寸约束；RawEvent 增 WheelX。
2. X11：
   - EWMH/ICCCM：WM_CLASS/_NET_WM_PID/_NET_WM_WINDOW_TYPE/WM_NORMAL_HINTS/
     _NET_WM_STATE（Max/FULLSCREEN/ABOVE）/WM_CHANGE_STATE（最小化）/
     _NET_ACTIVE_WINDOW；初始 Maximized/Fullscreen；窗口居中；
   - XKB：XKEYBOARD 扩展 + GetMap（KeyTypes/KeySyms）+ 核心组位 +
     PerClientFlags 可检测重复；MappingNotify/XkbMapNotify 重载；
   - 键盘：CapsLock/NumLock/AltGr/死键 Compose（libxkbcommon，GTK 同源）、
     非 Latin-1 文本、US 键位语义键码；
   - 剪贴板：INCR 读/写、TARGETS + UTF8/STRING/TEXT 回退；
   - 多窗口：事件按窗口路由、副窗呈现泵、主窗关闭才退出；
   - 无 MIT-SHM 时 PutImage 回退；Xft.dpi 运行时缩放（DPISink）。
3. Wayland：
   - wl_data_device_manager v3 剪贴板（CLIPBOARD 文本，MIME 协商，pipe 流式）；
   - 多窗口：pointer/keyboard 按 surface 路由、副窗呈现泵、主窗关闭才退出；
   - xdg_toplevel 全屏/最小化/尺寸约束、装饰 configure 回读；
   - xdg_activation_v1 激活；wl_output 多屏 + surface.enter 每窗 scale；
   - wp_fractional_scale_v1 + wp_viewporter 分数缩放 + buffer_scale；
   - wl_pointer axis_value120/axis_discrete/横向轴；keyboard 重复归一；
     seat 级 keymap 缓存（无焦点期到达不丢）。
4. 测试：单测（XKB 级别/组、Compose、横向滚轮）+ live 测试
   （XKB GetMap、Compose）+ `wg-platformtest` 真窗功能工具 + VM 验收。

### 明确不在本轮

- 系统级 DnD（04 §B9 = M5）；原生 popup 子窗（overlay 架构=窗内子树）；
  XIM（GTK4/Qt6 已移除，D-Bus 直连覆盖）；GPU/dmabuf、AT-SPI（M5）；
  PRIMARY selection API（引擎 Clipboard 契约只有文本剪贴板）；
  触摸（需 PointerID 输入契约先行）。
