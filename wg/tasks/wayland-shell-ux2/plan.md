# wayland-shell-ux2 · 计划（反馈任务，2026-12-18）

> 来源：用户 GNOME Wayland 手测四项：①默认启动不能切换输入法/只能英文；
> ②窗口边框无方向 resize 鼠标；③标题栏文字锯齿位图；④控件悬停光标
> 不变成手型/I 型。归属 Host/Shell（Wayland 壳）。

## 1. 输入法（IBus）恢复

- 复现：同会话 gedit 亦只能输入 ASCII；`ibus engine=libpinyin`、
  `switch-input-source=<Control>space` 均正常，但输入法 preedit 为空。
- 根因一（会话）：此前排查 fcitx 时重启过 `ibus-daemon`；
  gnome-shell/mutter 的 text-input-v3 IM context 在 daemon 退出后不会
  热重连（应用侧仍收到 enter/enable/done，但 done 帧无 preedit/commit）。
- 根因二（代码）：原生 text-input-v3 客户端只在引擎 Focus 时发
  `enable`；GNOME 切换输入源会发 `text_input.leave→enter`，未重发
  enable → 输入法从此失联。
- 根因三（会话模块选择）：GNOME 会话显式设置
  `GTK_IM_MODULE=ibus/QT_IM_MODULE=ibus/XMODIFIERS=@im=ibus`；成熟
  框架按模块选择输入法后端。原生 text-input-v3 不应覆盖显式模块。
- 修复：
  - `nativeTextInput` 增加 `explicitIMModule()`：GTK/QT/XMODIFIERS
    显式 ibus/fcitx 时走 `platform/linux` D-Bus 后端（GNOME=ibus；
    sway 未设显式模块仍走 text-input-v3）。
  - `nativeBinding` 在 text-input `enter` 时按当前编辑语义重发
    enable/content_type/caret（源切换/焦点回归恢复组合）。
  - VM 侧如需恢复 text-input-v3 路径，重新登录会话即可；本次已按
    用户授权临时自动登录重启 GDM 验证。
- 证据：默认 `wg-input-new`（从 GNOME 终端继承 GTK_IM_MODULE=ibus）
  直连 IBus：点击输入框→`a`；顶栏切中文（Ubuntu 中文输入源）→Shift
  →`ni hao` 预编辑 + 候选 1.你好…；`WG_IME=ibus` 直连同样通过。

## 2. CSD 边缘 resize 光标

- `platform/wayland/cursor_linux.go`：
  - 优先 `wp_cursor_shape_manager_v1`（合成器原生形状/缩放）；
  - 缺失（本 VM mutter 42）→ 解析系统 Xcursor 主题文件
    （Yaru/Adwaita/…，Xcur TOC/image chunk），`wl_shm` ARGB8888 光标
    surface + `wl_pointer.set_cursor`（hotspot 用文件 xhot/yhot）。
- CSD 指针路由：进入/移动到标题栏/6→8px 四边/角时切
  `cursorForEdges`（ns/ew/nwse/nesw），离开恢复箭头。
- `ShmSegment` 增 `NewSegmentFormat`（光标必须 ARGB8888，XRGB 会让
  透明底变黑框）。

## 3. 标题栏系统字体

- 去掉 5x7 位图主路径；`drawCSDTitleText` 用 `text.DefaultFont(13)`
  （Binder 下发的系统 UI 字体，VM=Noto Sans CJK SC）+ 平台
  `GlyphMaskBackend` 灰度抗锯齿掩版逐字形混合（1/4px 亚像素 pen）。
- 保留位图仅作字体后端缺失时的兜底；标题栏仍 30px，文字垂直居中、
  右侧按钮区避让，主题 fg/bg 同步。
- 证据：VM 截图标题 `Input 输入框 · wg 功能窗 · wayland 壳` 平滑；
  单测 `TestDrawCSD` 校验文字区域有墨迹。

## 4. 控件语义光标

- `Binder.SetCursor` 接 `platform.Cursor` → `cursorKind`：
  Arrow/Pointer/Text/Crosshair/Move/ResizeEW/NS/NotAllowed；由 App
  统一下发 shape/Xcursor。
- 验证：VM 悬停色块→`SetCursor 2 (pointer)`；输入框→`SetCursor 3 (text)`
  （trace + 截图 I-beam）；禁用→NotAllowed 由引擎语义单测覆盖。
- 既有引擎 `TestProbeCursorSemantics` 保持全控件矩阵；Wayland 只负责
  把语义落到 wl_pointer。

## 5. 验证与门禁

- 新增单测：`TestLoadXCursor`（synthetic Xcur）、`TestCursorKindMapping`、
  `TestDrawCSD` 文字墨迹；VM linux 全 PASS。
- 探针 `wayland-shell-ux2`：交叉编译 + 静态护栏（cursor 文件/
  ARGB/SetCursor/标题字体/CSD 边缘）。
- 真窗：标题/光标/缩放/关闭/滚动/主题；IBus 恢复由重新登录会话验证。
- 全量门禁与 3 个既有任务合并一次跑（提交授权后）。
