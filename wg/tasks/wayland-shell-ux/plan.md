# wayland-shell-ux · 计划（反馈任务，2026-12-18）

> 来源：用户在 VM GNOME Wayland 会话实测 input --host=wayland：
> ①WG_IME=fcitx 时好时坏/切不了中文；②窗口无装饰、无法鼠标缩放；
> ③切换主题/滚动/点清空时整页闪，重复操作又闪。归属 Host/Shell
> （Wayland 壳：输入通道选择、CSD、呈现脏区）。

## 1. 复现与根因

### 1.1 fcitx 显式选择被原生通道覆盖
- `waylandServices.TextInput()` 总是优先 `nativeTextInput()`；GNOME
  Wayland 的合成器 IM 只有 IBus（mutter 无 input-method-v2，外部 fcitx
  无法经 text-input-v3 接管），于是 `WG_IME=fcitx` 被 text-input-v3
  吞掉→“有时能输入/有时完全无作用”。
- 修复：`nativeTextInput` 在 `WG_IME` 非空或 `WG_IME_LEGACY=1` 时返回
  nil，显式选择一律走 `platform/linux` 的 D-Bus 后端（IBus/fcitx5），
  与 GTK/Qt 的 `GTK_IM_MODULE` 显式选择同义。

### 1.2 无装饰/无法鼠标缩放
- mutter 42 不提供 `zxdg_decoration_manager_v1`（GNOME 无服务端装饰）；
  P3 壳未实现 CSD → 无标题栏、无缩放把手。
- 启动时用 `min=max=目标尺寸` 固定首帧；`max_size` 的清零要等下一次
  commit 生效，GNOME 在此期间把窗口当作不可缩放（拖边 resize 被忽略，
  实测 trace：`xdg_toplevel.resize` 已发送但无 configure 回应）。
- 修复（用户拍板“完整自绘标题栏”）：
  - 去掉启动 min/max 固化；初始尺寸=首帧缓冲尺寸（xdg-shell 语义）。
  - `csd_linux.go`：zxdg_decoration 协商（有服务端装饰→CSD 高度 0；
    GNOME→30px 自绘条）；5x7 位图标题文字（2×）、最小化/最大化/关闭
    按钮、底部分隔线、主题底色跟随。
  - 指针路由：标题栏拖动 `xdg_toplevel.move`、双击最大化/还原、四边
    6px `xdg_toplevel.resize`（resize_edge 位）、关闭按钮同 WM_DELETE。
  - `applyConfigure` 减 CSD 高度得客户区，并 `set_window_geometry`
    全 surface（mutter 的 resize 命中依据）。
  - text-input 光标矩形 y+CSD 偏移（候选定位 surface 坐标）。
- 保留用户拍板：Ctrl+Space 归系统（不做应用内抓键）。

### 1.3 整页闪帧（双缓冲脏区账本）
- 双缓冲只上传“本帧脏区”：落后一帧的缓冲缺失中间变更，复用时整页
  回到旧内容→用户“全闪一下、重复几次才稳、再操作又闪”。
- 修复：`pending [2]geom.Rect` 每缓冲累计自上次上传以来的脏区
  （`addPendingDamage`/`claimPendingDamage`），`ensureSegment` 重置整帧；
  单测 `TestPendingDamagePerBuffer` 锁定。

### 1.4 CSD 呈现接线
- `Presenter.SetChrome(titleH,title)`：staged 尺寸=surface（client+titleH），
  引擎帧写入 y=titleH 起；`chromeDirty`（首次/主题/最大化态/标题变化）
  时 `drawCSD` 重绘标题条并入脏区；seg 与 staged 尺寸不一致时跳过呈现，
  等新帧提交，避免跨尺寸拷贝。
- 主题切换：`SetResizePresent` 背景变化置 `chromeDirty`，标题条随主题
  重绘（浅色→深色已 VM 截图验证）。

## 2. 验证

- VM GNOME Wayland（Ubuntu on Wayland，mutter 42）真窗：
  - 标题栏可见（浅/深主题均正确），“—/□/×”按钮命中；
  - 标题栏拖动：窗口 (102,77)→(202,177)（+100,+100）精确跟随；
  - 双击/按钮最大化→整屏；再点还原 1000×630；最大化字形变 ▣；
  - 右边缘拖拽 resize：trace configure 900→991→995→1000，客户区
    同步 1000×600，内容 1:1 铺满；底/左/角同一 csdEdges 路径；
  - 关闭按钮：进程退出（同 WM_DELETE）。
  - 滚动：连续 6 张屏幕真值均无空白/整页闪帧；滚动后内容正确。
  - 输入：CSD 偏移后点击输入框可输入 ASCII（“wg”）；text-input trace
    caret 矩形含 +30 offset、enable/done 帧正常（IBus daemon 重启后
    的 preedit 需重新登录会话，属 VM 环境边界，见 08 §12）。
- 单元测试（VM linux）：`TestCSDEdges/TestCSDButtonAt/TestDrawCSD/
  TestPresenterSubmitCSDOffset/TestPendingDamagePerBuffer` 全 PASS。
- 门禁探针 `wayland-shell-ux`：交叉编译 wayland+input+wg-xtest+测试，
  静态护栏（WG_IME 分流/CSD 请求/脏区账本/无 min-max 固化/window_geometry）。
- 全量门禁与 linux-ime-ibus-fix、x11-resize-present 合并一次跑。

## 3. 非目标 / 已知边界

- 不实现 wl 剪贴板、指针形状（resize 光标）、分数缩放（沿用 P3 缺口）。
- sway 等有 zxdg_decoration 的合成器走 server_side，不画 CSD。
- GNOME Wayland 的 text-input-v3 IM 由合成器决定（IBus）；fcitx 需
  `WG_IME=fcitx` 显式走 D-Bus 直连。
