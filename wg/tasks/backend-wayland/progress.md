# backend-wayland · 进度

## 0. 立项前环境探测（2026-12-17，事实记录）

- VM 桌面会话当前为 **Xorg（loginctl Type=x11，Xorg vt2，GNOME on X11）**；
  `:1` 即该 Xorg 显示。**无需切换登录会话**：自动化用 headless 合成器、
  可视化用 nested 合成器（见 plan §3/§5）。
- 客机未安装 wayland 工具链：`weston/sway/grim/ydotool` 均缺失；apt 可用
  （NAT 出网），T0 一次性安装。
- `/run/user/1000` 无 wayland-0（坐实当前无 Wayland 会话）。
- 结论：T0 可直接开工；若后续要"真 GNOME Wayland 桌面"终极复验，可由
  用户在 GDM 登录界面齿轮切 "Ubuntu on Wayland"（一次性、可回退），
  非本任务阻塞项。

## 1. 里程状态

- T0 环境：待开工（安装清单见 plan §5）。
- T1–T6：未开始。

## 2. T0 环境（2026-12-17 完成）

- 装包：`sway grim ydotool`（apt 一次装好）；`libxkbcommon.so.0`/`libwayland-client.so.0` 已在。
- headless 合成器：`XDG_RUNTIME_DIR=/tmp/wg/xdg WLR_BACKENDS=headless
  WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman sway -c /tmp/wg/sway.conf`
  （config：`output HEADLESS-1 resolution 1280x1024` + `for_window [app_id="wg-int"] floating enable, border none`）。
- grim 合成器侧截图 ✓（1280×1024 PNG）；swaymsg 改分辨率须带 `SWAYSOCK`（不是 WAYLAND_DISPLAY）。
- ydotool 0.1.8 无 ydotoold 也可用（root 直连 /dev/uinput，notice 可忽略）。
- 用户问题定论：**无需切换 VM 登录会话**（venv 桌面=Xorg）；真窗可视化=nested，终极 GNOME Wayland 复验可选。

## 3. T1 协议层（2026-12-17 完成）

- `wg/platform/wayland`：wire.go（socket 连接/对象 ID/请求编解码/**fd 不占线上字
  只走 SCM_RIGHTS**/事件读包/dispatch）、wl.go（registry/compositor/surface/
  shm/pool/buffer/xdg_wm_base/xdg_surface/xdg_toplevel/seat/pointer/keyboard/output）、
  shm.go（/dev/shm 匿名文件 + mmap 双缓冲 XRGB8888）。
- 集成测试 `WG_WAYLAND_INTEGRATION=1`（sway headless + grim 合成器侧真值）**PASS**：
  registry 全局（wl_shm v1/wl_compositor v4/xdg_wm_base v2/wl_seat v7/wl_output v4）→
  建窗 configure/ack → 320×200 测试图案提交 → grim 截图 bbox=(480,412)-(799,611)
  **恰好 320×200**（浮动居中），蓝像素 62400=320×200−40×40 精确，中心/红角色准确。
- 协议铁律（新增，写进 08 手册 §9 候选）：
  ①**fd 参数不占消息字**（fd 只走 SCM_RIGHTS；自造 4 字节占位会让合成器把占位
    读成 size=0——wl_shm invalid size 实证）；
  ②**xdg_surface.get_toplevel=1**（get_popup=2；发反被合成器报
    "invalid arguments for get_popup"）；
  ③头字 = object_id(u32)+opcode(u16)+size(u16 总长)；
  ④字体/键映射待 T3（keymap 走 purego libxkbcommon）。

## 4. T2 壳（2026-12-17 完成）

- `shell_linux.go`（App/Window 与 X11 同构：select{wl fd,pipe}、presenter、
  Binder、PixelProbe=自身上传缓冲）、`binder_linux.go`（pointer/keyboard →
  Router/Normalizer；xkb via purego）、`presenter_linux.go`（staged 双缓冲
  attach/damage_buffer/commit + release 驱动）。
- **五连 `button --shot --host=wayland` EXIT=0**：frames=1 painted=2、
  窗口非白 6968/7500（与 X11 壳逐项一致）。
- 审计（spec 口径）：**button 浅色 failed=0 / 暗色 failed=0 / app failed=0**；
  input 窗 1 案失败=「右键菜单剪切清空文本」——依赖剪贴板（本轮 wl 剪贴板
  缺口，如实标注，非缺陷）。

## 5. T3 输入链（2026-12-17 完成，虚拟输入协议）

- **headless sway 无 libinput 会话/无 uinput**——正确通道 = wlroots 虚拟输入
  扩展：`zwp_virtual_keyboard_v1`（keymap fd + key）与
  `zwlr_virtual_pointer_v1`（motion_absolute/button/axis/frame）。
- `platform/wayland/xtest.go`：VirtualInput（含 xkb 规则名→keymap 下发、
  keysym 反查键码）；wg-xtest `-wl` 模式（move/click/press/release/wheel/
  key/type + grim 截图）。
- 验收（合成器侧 grim 真值，8 张全不同像素证据）：click 浅/深主题整页切换
  ✓；wheel 滚动到演示区 ✓；hover Primary 悬停变色 ✓；input 页 点击聚焦→
  键入 wg123 实时回显→BackSpace ✓；滚动条 press→move→release 拖动滚动 ✓。

## 6. 本轮根修与铁律（Wayland 协议/壳，写进 08 §9.3/9.4）

1. **内存缓冲残留**：Roundtrip 在回调 done 返回时，同批次读入其后的
   configure 留在内存缓冲，而行上已无可读字节——事件泵只按 fd 判可读会
   永久错过（首窗 configure 丢失、30+ 次偶发失败的根因）。泵每拍先清缓冲
   （HasBuffered→DispatchOne），App.Run 同改。
2. **双缓冲选择**：sway/wlroots 在缓冲被新提交替换前**不 release**——
   按"任一在飞即等待"会双缓冲互锁（唯一 buf0 在飞、frame2 起全被拒，
   主题切换后屏幕冻结在旧帧）。选择任一已释放缓冲；两块都被持才等。
3. **首帧 seg 延迟**：首 configure(0,0) 不含尺寸，真实尺寸 configure 在
   合成器 arrange 后才到——presentIfNeeded 惰性 ensureSegment（提交前
   必须有 configure：**未 configure 先 attach=协议错误**）。
4. **fd 不占线上字**（wl_shm create_pool "invalid size" 实证）；xdg_surface.
   get_toplevel=1；SendEvent 无关。虚拟指针请求序：motion=0/motion_absolute
   =1/button=2/axis=3/frame=4（5 是 axis_source）。
5. sway headless 的初始 configure 依赖合成器 arrange 周期：验收脚本固定
   `sway -c` 配置（`for_window [app_id="wg-window"] floating enable,
   border none` + 输出分辨率）；换配置必须重启 sway（旧进程 conf 不变）。
6. 无客户端反读：上屏证据=grim 合成器整屏；窗内容=自身上传缓冲（PixelProbe）。

## 7. 缺口（如实标注，下轮）

- wl_data_device 剪贴板（input 审计「菜单剪切」1 案依赖）。
- 光标：指针形状未接（合成器默认箭头；cursor-shape-v1 或 wl_cursor 主题）。
- 分数缩放/多输出；IBus/text-input-v3（归 ime-platform-service R5）。
