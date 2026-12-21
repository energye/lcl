# wayland-csd-rewrite · 计划（2026-12-18）

> 来源：用户 GNOME Wayland 手测：窗口边框/标题栏实现不完整、残次品。
> 归属：Host/Shell（Wayland CSD）。用户拍板：按 GTK3/GNOME 完整清单
> 重写，不打补丁。

## 1. 现状与结构问题

- `csd_linux.go` 直接在 staged BGRX 像素缓冲手绘 30px 标题条：无控件
  树、无矢量图标、无状态机；按钮按下即执行、无 hover/pressed/移出取消；
  标题字体虽已用系统字体，但字号/颜色/间距硬编码。
- `shell_linux.go` 只解析 maximized；`activated/tiled/fullscreen` 缺失；
  `wl_keyboard enter/leave` 未接 → 无活动/非活动态。
- `presenter_linux.go` 维护第二条像素路径（titleH 偏移+chromeDirty），
  与引擎场景树分裂；HiDPI scale 恒 1，无 viewporter/fractional scale。
- 缺 show_window_menu、input/opaque region、圆角/阴影约定、键盘可达性。

## 2. 重写架构

- **平台 CSD 状态机重写**（窗口装饰与 xdg_toplevel 状态同源，必须留在
  Wayland 平台层；不引入第二套场景树/像素路径）：
  - `Window` 状态机：active / hoverButton / pressButton / maximized /
    tiled / fullscreen；`wl_keyboard enter/leave` 与 xdg configure 状态
    统一驱动 `Presenter.SetChromeState`。
  - 标题：系统 UI 字体 + 平台字形掩版（灰度 AA），超长省略；
    活动/非活动两套标题条/前景色。
  - 按钮：最小化/最大化(还原)/关闭，系统字体矢量字形（─/□/▣/×），
    hover/pressed 背景、释放且同按钮才执行、移出取消。
  - 命中：四边 8px、四角 12px；最大化/全屏禁用 resize。
  - 窗口菜单：右键标题栏 `xdg_toplevel.show_window_menu`。
  - xdg_toplevel：maximized/fullscreen/activated/tiled 全量解析，
    set_window_geometry 保持整 surface。
- 主题：颜色/字号从现有 theme token 推导；后续接完整 token。
- 剩余清单（圆角/阴影/HiDPI/键盘可达性）在 progress 中跟踪。

## 3. 实施步骤

- T0 GTK3 CSD 基准：gedit 标题栏截图/几何/状态矩阵（活动/非活动/
  hover/最大化/全屏/窄窗/HiDPI）。
- T1 `widgets.TitleBar` + 场景组合；单测布局/命中/状态。
- T2 `platform.WindowState/ToplevelController` 契约与三壳接线。
- T3 Wayland 协议补齐（state/show_window_menu/input-opaque/scale）。
- T4 Presenter 单场景树改造，删除手绘像素路径。
- T5 VM 真窗矩阵（GNOME Wayland + sway server_side 对照）。
- T6 探针 `wayland-csd-rewrite` + 全量回归（含 IME caret 偏移/多窗）。

## 4. 验收（12 项完整清单）

1. 控件树构建，不再手绘像素条；
2. 标题系统字体/CJK/省略/深浅主题/活动态颜色；
3. 三按钮矢量图标+hover/pressed/disabled+移出取消+命中区；
4. 活动/非活动态由 wl_keyboard enter/leave 驱动；
5. 拖动 move、双击最大化/还原（可配置间隔/阈值）；
6. 四边/四角 resize 命中（角更大）、方向光标、最大化/全屏禁用；
7. maximized/tiled/fullscreen/activated 完整状态机，全屏无标题条；
8. 圆角/边框/阴影按 GNOME 规则（ARGB+input/opaque region）；
9. 右键标题栏 show_window_menu；
10. F10/菜单键窗口菜单、Tab/Space/Enter 按钮可达；
11. HiDPI/fractional scale（buffer scale/viewporter/光标同步）；
12. 多窗独立状态、标题条局部 damage、帧耗达标。

## 5. 非目标

- 不实现服务端装饰（sway 等有 zxdg_decoration 时仍 server_side）。
- snap/tile 动画归合成器；客户端只保证状态正确。
