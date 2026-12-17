# backend-wayland 立项 · Linux Wayland 原生壳（backend-split P3 第一轮）

> 状态：NEW（2026-12-17 立项）。父任务 backend-split 的 P0/P1/P2(X11) 已 CLOSED
> 并提交（lcl 232c312 / 413c7e6 / 4a664a4）。本任务交付 Wayland 最小壳；
> Apple/Android spike 为其后独立轮次。

## 1. 目标与边界

- `wg/platform/wayland`（纯 Go、无 cgo，C17：平台调用仅 platform/**）：
  - 协议面：wl_display 握手/对象 ID 分配、wl_registry 全局枚举、
    wl_compositor/wl_surface、wl_shm/wl_shm_pool（memfd_create+mmap，
    双缓冲）、xdg_wm_base/xdg_surface/xdg_toplevel（configure/ack_configure
    状态机、set_title/app_id、close 请求）、wl_seat + wl_pointer + wl_keyboard
    基础输入；wl_output（逻辑尺寸/scale 观测）。
  - 壳：App/Window/Binder/Presenter 与 X11 壳**同构**（Router/Normalizer/
    Presenter 语义原样；事件循环=poll{wl fd, wake-pipe}；帧驱动=wl_surface
    commit + wl_buffer.release 回调双缓冲闭环；configure→ResizeSink）。
  - 共享 `platform/linux` 服务（FreeType 掩版/UI 字体探测）。
- `platform/default` Linux 会话探测：`WAYLAND_DISPLAY`/`XDG_SESSION_TYPE`
  → wayland 缺省、否则 x11 回落；`--host=wayland` 显式、`--host=x11` 逃生。
- **非目标（本轮如实标注缺口）**：text-input-v3 IME（归 ime-platform-service
  R5，壳只提供基础键流）、wl_data_device 剪贴板（X selections 已在 x11 壳；
  wayland 剪贴板可 T3 后段或下一轮，交付与否在 T2 后按余量拍板）、GPU/DMABUF、
  多输出/分数缩放（S=1 固定，缩放语义下一轮）、光标主题协议 cusor-shape-v1
  （T3 先 wl_cursor 经典 theme，或按拍板换）。
- 验收（对齐 P2 口径）：VM 全自动——wlroots headless 合成器（sway）+
  grim 合成器侧整屏像素证据 + ydotool(uinput) 真实注入；button 静态页
  `--shot`/审计（spec 口径 failed=0）+ app 页审计；Windows 全量门禁口径
  不变（linux/amd64 交叉编译纳入）。

## 2. 大白话：Wayland 壳和 X11 壳的本质区别（决定验收口径）

- **画面**：X11 是"客户端在服务器窗口上画"；Wayland 是"客户端把整窗画面
  放进一块共享内存，交给合成器贴屏"。所以我们每次提交即整窗缓冲
  （wl_shm 双缓冲 + 脏区拷贝进缓冲再 commit），合成器按 vsync/frame 回调。
- **反读**：X11 有 GetImage 可把窗口像素读回来；**Wayland 客户端拿不回屏幕
  像素**。所以"上屏证据"改为从合成器侧取证：headless sway 下用 grim 整屏
  截图（这比 X11 的窗口 GetImage 更接近"真实上屏"）；窗内容证据用我们
  自身上传的 wl_shm 缓冲（等价 Container.Backing）。**此口径变化是第一个
  拍板点。**
- **输入**：键鼠事件合成器主动发给聚焦面；客户端**不能注入**（没有 XTEST
  等价物）。自动化注入走内核 uinput 层（ydotool），合成器再转给客户端——
  比 XTEST 更"真"。
- **窗口几何**：窗口大小由合成器 configure 决定（我们 ack），不是我们说了算；
  无边框/装饰由合成器画。初始尺寸=请求值+configure 回执后布局。

## 3. 里程碑

- **T0 环境**（VM）：apt 装 `sway grim ydotool`（Ubuntu 22.04 均有包）。
  自动化：`WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 sway`，输出
  分辨率命令设定（1280x1024），grim 截整屏。真窗可视化（可选）：nested
  `WLR_BACKENDS=x11 sway` 在现 Xorg 桌面开窗口，用户真键鼠可交互——
  **不需要切换 VM 登录会话**；终极"真 GNOME Wayland 桌面"复验可选一次
  GDM 齿轮切 "Ubuntu on Wayland"，非阻塞项。
- **T1 协议层**：wl_display/registry/对象分配/请求编解码（含 fd 携带）、
  wl_shm 双缓冲、xdg-shell 建窗映射、wl_seat；集成测试：建窗→提交测试
  图案→grim 截屏逐像素校验（合成器侧真值）→PNG。
- **T2 壳**：App/Window/Binder/Presenter（与 x11 同构）；configure/
  close/title；PixelProbe 语义（见拍板点 A）；Presenter 闭环 presenting/
  missed/inputBreath 同值。
- **T3 输入**：wl_keyboard（keymap 解析，见拍板点 B）→ 语义键+RawChar；
  wl_pointer（enter/motion/button/axis→Wheel）；光标（拍板点 C）；
  捕获=合成器隐式 grab（按下自动捕获，Nothing to do）。
- **T4 验收注入**：ydotool 注入 hover/click/wheel/拖拽/键入 + grim 前后
  像素证据（对照 P2 的 XTEST 链）；`wg-xtest` 增加 wayland 模式（capture
  走 grim，注入走 ydotool，find 走 swaymsg tree 或按坐标）。
- **T5 双壳验收**：button --shot/审计（spec failed=0）、app 审计；
  与 x11 数值并排记录（字体同源 FreeType，预期内容级一致，允许合成器
  边缘差异——照片口径以 spec 断言为准）。
- **T6 收口**：探针（covers platform/wayland、default、launcher）、
  08 手册新增 Wayland 段、台账（05-API-ROADMAP C17/包树、coverage-audit）、
  全量门禁、close。

## 4. 风险与拍板点（开工前确认）

- **A. 像素证据口径**：Wayland 无客户端反读 → "上屏"以合成器 grim 截屏
  为准、窗内容以自身上传缓冲为准。建议接受（比 X11 更接近上屏真值）。
- **B. 键盘 keymap**：服务端下发 xkb keymap 字符串。建议 purego dlopen
  libxkbcommon（成熟 C 库；C17 允许 platform/** 用 purego）解析成
  keysym 表；自写 xkb 解析面大且易错，不推荐。
- **C. 光标**：建议先 wl_cursor 经典 theme（读系统 Xcursor 文件，纯 Go
  解析）或复用 cursorfont 内置位图上传；`cursor-shape-v1`（sway 支持、
  免读文件）作为备选——二选一拍板。
- **D. 剪贴板**：wl_data_device 实现成本中等（数据源/接收端双角色 +
  pipe）。建议本轮 T3 之后量力，缺省如实标注"无剪贴板"并在下一轮补
  （IME R5 轮同域）。
- **E. 会话缺省**：wayland 探测成功即缺省（与 plan 一致）；VM 桌面当前
  是 Xorg，不影响 headless 自动化与 nested 真窗。

## 5. VM 验收配方（T0 落 docs/08 新增 §9）

```bash
# 一次性
sudo apt-get install -y sway grim ydotool    # ydotool 需 /dev/uinput（建 uinput 组或 root）

# 自动化会话（每轮重启）
mkdir -p /tmp/wg/xdg && chmod 700 /tmp/wg/xdg
XDG_RUNTIME_DIR=/tmp/wg/xdg WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 \
  WLR_HEADLESS_OUTPUTS=1 setsid nohup sway > /tmp/wg/sway.log 2>&1 < /dev/null &
sleep 1
XDG_RUNTIME_DIR=/tmp/wg/xdg WAYLAND_DISPLAY=wayland-1 swaymsg output HEADLESS-1 resolution 1280x1024
XDG_RUNTIME_DIR=/tmp/wg/xdg WAYLAND_DISPLAY=wayland-1 ./app ...
XDG_RUNTIME_DIR=/tmp/wg/xdg WAYLAND_DISPLAY=wayland-1 grim /tmp/wg/shot.png
```

- 注入：`ydotool mousemove/click/key`（root 或 uinput 权限；先 `ydotoold`）。
- 可视化：`WLR_BACKENDS=x11` 起 sway 于 :1 桌面窗口内（不动登录会话）。
