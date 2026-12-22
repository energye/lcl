# linux-robustness · 进度（2026-12-21）

## 状态：只读审计完成，待方案评审（未改功能代码）

## 已完成的审计证据

- 范围：`platform/x11`、`platform/wayland`、`platform/linux`、
  `platform/freetype`，共 40 个 Go 文件 / 约 19.6k 行。
- 方法：`GOOS=linux go list` 依赖图、`GOOS=linux go vet`、包级变量/
  env/goroutine/timer/`_ =` 全量盘点、最近故障复盘（sync/CSD/IME/
  resize/audit）。
- 关键发现（全文见 `docs/wg-engine/10-LINUX-ARCH-ROBUSTNESS.md`）：
  - S1：Wayland 子对象（xdg_surface/toplevel/fractional/viewport）无
    Destroy、`conn.objs` 不摘除；X11 GC 不释放；App 级 cursor/clipboard
    资源无清理入口；X11 连接丢失无持久原因。
  - S2：进程级 `tiHosts`/`tiPool`/`platformIM`；31 处生产 env 读取
    （init 读取的 trace/通道开关不可按实例注入）；IME 通道选择在
    wayland shell / ime_proxy / fcitx / ibus 重复；CSD 光标/按钮状态分在
    Window/Presenter/csd 三层；Presenter 定时器不可取消且 Close 后可能
    回调。
  - S3：keysymCode/xkbKeycodeOffset 两壳重复；xtest 验收代码在产品包；
    15 个 Linux 探针约 106 处 `strings.Contains`（本轮已因字符串改动
    误挂两只探针）。
  - S1：`dbus.errorMessage` 固定偏移 unsafe（`go vet` 告警
    `possible misuse of unsafe.Pointer`，dbus.go:135）。
  - S2：IME `Stop` 的 `workerWG.Wait()` 无上界；daemon/Xwayland 重启后
    无统一健康状态与重建路径（X11 候选失联事故）。

## 产出

- 审计+方案：`docs/wg-engine/10-LINUX-ARCH-ROBUSTNESS.md`
- 计划：`wg/tasks/linux-robustness/plan.md`
- 任务：`wg/tasks/linux-robustness/task.json`（NEW）

## 下一步（待用户拍板）

1. 评审审计文档与 B1–B5 分批顺序；
2. 确认 B1 起动的第一批范围（协议纯化）与是否合并 B1+B2 一次门禁；
3. 按批实施：每批 targeted tests + VM smoke + 全量门禁 + 单独提交。
## 2026-12-21 B1 实施（协议纯化，行为零变化）

- X11：`platform/x11/proto` 纯解码层（Event 布局 + `SyncRequestCounter`），
  `wire.go` 用类型别名/薄封装接线，`shell_linux.go` sync 分支走纯解码；
  表驱动单测覆盖 ClientMessage/sync（WM_PROTOCOLS+data[2..3]）/
  Configure/PropertyNotify/按键 detail。
- Wayland：`platform/wayland/proto` 核心 opcode 常量表（display/registry/
  compositor/surface/callback/shm/seat/pointer/xdg），`wl.go`/`wire.go`
  全部核心调用改用常量；表驱动测试锁定声明序。
- keysym：新增 `platform/linux/keymap` 共享功能键表；X11 保留数字键盘
  局部扩展、Wayland 保留字母扩表，行为与 final7 一致。
- 探针：注册 `linux-robustness-proto`（纯表单测 + Linux 交叉编译 +
  架构护栏），单跑 PASS。
- VM smoke：B1 产物 X11/Wayland `selftest` 均 EXIT=0，
  clipOK/multiOK=true（/tmp/wg/wg-input-b1 md5
  `170544e5debf02c7d3d5f03b7d36d073`）。
- 延期：xtest/虚拟输入移出产品包需先引入 Conn 原始请求 API，并入 B2
  生命周期批次处理（避免为搬文件扩大产品接口）。

## B1 收口（2026-12-21）

- 集成修正：C17 依赖白名单纳入 `platform/linux/keymap`（x11/wayland 放行 +
  keymap 独立规则）；`x11_xwayland_present` 探针改断言
  `proto.SyncRequestCounter` 与纯解码层字段；均单跑 PASS。
- 门禁：第 1 轮 C17/探针集成失败（已修）；第 2 轮 `audit:input` filled
  聚焦点空（历史单窗偶发）单跑 2/2 PASS、留证
  `gate-b1b.input-flake.log`；第 3 轮 PASS tree=`b2b1a58f`（158 步、
  audits 110/110 含暗色 15/15、无 FAIL/TIMEOUT）。
- 提交：lcl `46fdd7e`；docs B1 台账 05/10/coverage 222 随 docs 提交。
- 下一步：B2 生命周期（Wayland 子对象 Destroy/conn.objs、X11 FreeGC、
  Presenter 定时器、连接丢失原因、泄漏测试；xtest 移出产品包）。

## 2026-12-21 B2 生命周期（实现）

- Wayland 协议对象：
  - `wl_surface`/`xdg_surface`/`xdg_toplevel`/`wp_fractional_scale_v1`/
    `wp_viewport` 新增 Destroy（发送 destroy 请求 + 从 `conn.objs` 摘除）；
  - `Window.destroyProtocolObjects` 按协议顺序释放 decoration → toplevel →
    xdg_surface → fractional/viewport → surface（应用 Close 与合成器
    closed 两路径幂等）；
  - `FrameRequest.Cancel` 取消未完成帧回调对象；Wayland Presenter Close
    取消 frameReq、置 closed、阻断提交/唤醒/回调重排；
  - `App.releaseCursor` 在事件循环退出时释放 cursor surface 与主题段。
- X11：
  - `Conn.FreeGC`（opcode 60）；Presenter Close 释放 GC/pixmap/SHM（幂等）；
  - Presenter 定时器统一 `afterFunc` 持有，Close 统一 Stop；`postMissed`
    检查 closed；Submit 关闭后拒绝；
  - App.Run 连接丢失/协议错误退出写持久原因（stderr 日志）。
- Wayland App.Run 同样写合成器连接退出原因。
- 探针 `linux-robustness-proto` 增 B2 生命周期护栏（子对象 Destroy/
  conn.objs/帧取消/GC/定时器/退出原因），单跑 PASS。
- VM smoke：B2 产物 X11/Wayland selftest EXIT=0、clipOK/multiOK=true
  （/tmp/wg/wg-input-b2 md5 `8bd5e43b…`）。
- 延期：xtest/虚拟输入移出产品包挪到 B5（先给 Conn 原始请求 API，
  避免在生命周期批次扩大产品接口）。

## B2 收口（2026-12-21）

- 门禁 PASS tree=`b8e3bd83`（158 步、audits 110/110 含暗色 15/15，
  无 FAIL/TIMEOUT）；提交 lcl `a15428b`、docs `70a00f4`。
- VM B2 selftest：X11/Wayland EXIT=0、clipOK/multiOK=true
  （/tmp/wg/wg-input-b2 md5 `8bd5e43b…`）。
- 下一步：B3 IME 每窗 Host / linux.Options 单点 env / 后端选择与健康
  统一 / Stop 超时 / daemon-Xwayland 重启矩阵。

## 2026-12-21 B3 IME 会话/配置/健康（实现）

- `platform/linux/options`：Linux 环境配置单入口（WG_IME/WG_NO_IBUS/
  WG_IME_LEGACY/GTK_IM_MODULE/QT_IM_MODULE/XMODIFIERS/XDG_CURRENT_DESKTOP/
  IBUS_ADDRESS/WG_IBUS_ENGINE/WG_IBUS_KEYBOARD_ENGINE/DISPLAY/
  WAYLAND_DISPLAY/IME trace/WG_NO_FREETYPE）；`ExplicitDBusIMModule`
  与 `DisplayString` 纯函数；单测覆盖优先级/GNOME 作用域。
- `platform/linux/imeutil`：fcitx/ibus 共享 `HostIsWayland`（HostDisplay
  优先、环境回退），删除两后端本地重复实现；单测覆盖 x11/wayland/回退。
- `textinput_linux.go`：进程级 winID→host 全局表替换为 **每 UI 线程
  threadHosts**（refs=附着窗口数；最后窗口 Close 移除线程表）；hubHost
  持有本线程表；Attach/Close 显式注册/注销；新增 Linux host registry
  单测（两窗路由/Close 移除/最后窗口 Stop/线程表清空），VM 交叉编译
  测试二进制 PASS。
- fcitx/ibus：env 读取迁到 options；display/宿主判定走共享 util；
  `Stop` 的 worker 退出加 2s 上界并记录超时原因。
- wayland nativeTextInput / explicitIMModule：走 options 单入口；
  ime_proxy 选择逻辑拆 `selectIMKindWith(opts,current,ibusProbe,fcitxProbe)`
  便于单测；proxy 仍按可用性回退。
- 探针：新增 `linux-robustness-ime`（Options/imeutil 单测 + Linux 包
  host 单测交叉编译 + 架构护栏），单跑 PASS。
- VM：B3 双壳 selftest EXIT=0、clipOK/multiOK=true；X11 fcitx 候选
  基本链路（B3 产物）出现 325×34 候选窗；fcitx 杀重启后的二次候选
  验证受 VM 注入环境失准（基线 final7 同样点不进应用）未完成，真实
  daemon 重启矩阵留 B5 收口执行（后端重连代码本轮未改）。

## B3 收口（2026-12-22）

- 门禁 PASS tree=`2b1c3838`（158 步、audits 110/110 含暗色 15/15，
  无 FAIL/TIMEOUT；前两轮为既有 form/input 单窗偶发与全树 build 步超时，
  单跑复核后零改动重跑）；提交 lcl `d5d08d7`、docs `0b09214`。
- VM host registry 单测（linux-b3.test）PASS；B3 双壳 selftest
  EXIT=0、clipOK/multiOK=true；X11 fcitx 候选基本链路 325×34。
- 下一步：B4 CSD/输入/呈现状态机（chrome.State 单测、presenter
  chrome/candidates 拆分、两壳共享语义工具）。

## 2026-12-22 B4 CSD/输入/呈现状态机（实现）

- 新增 `platform/wayland/chrome` 纯状态机：Edges（8 向边/12px 角）、
  ButtonAt（30px 右排按钮）、Hit（边缘优先于标题栏按钮）、
  State/Snapshot（active/hover/press/tiled/fullscreen/edge）；单测覆盖
  8 方向/角、按钮、边缘与标题栏优先级、press 释放/edge/snapshot。
- Wayland Window：`active/hoverBtn/pressBtn/tiled/fullscreen/edgeHover`
  分散字段替换为 `cs chrome.State`；pointer enter/motion/leave/button
  统一走 `chrome.Hit`/`SetHover`/`PressUp`/`SetEdge`；applyClientCursor
  /restoreClientCursor 使用状态机 edge。
- Presenter：`active/hover/press/tiled/fullscreen` 替换为
  `chromeState chrome.Snapshot`，绘制只消费快照；chrome 重绘路径不变。
- csd_linux.go 的 csdEdges/csdButtonAt 降为 chrome 薄封装；绘制签名保持
  `csdButtonKind` 别名（chrome.Button），行为不变。
- 探针：新增 `linux-robustness-chrome`（chrome 单测 + Wayland 交叉编译 +
  壳/绘制接线护栏），单跑 PASS。
- VM smoke：B4 产物 X11/Wayland selftest EXIT=0、clipOK/multiOK=true
  （/tmp/wg/wg-input-b4 md5 `c111acaa…`）。

## B4 收口（2026-12-22）

- 门禁 PASS tree=`638b225d`（158 步、audits 110/110 含暗色 15/15，
  无 FAIL/TIMEOUT；前几轮 mention/input 模板与 darwin 交叉编译 OOM
  均已单跑复核/环境修复后零改动重跑）；提交 lcl `63488e9`、
  docs `83ee459`。
- B4 产物双壳 selftest EXIT=0、clipOK/multiOK=true
  （/tmp/wg/wg-input-b4 md5 `c111acaa…`）。
- 下一步：B5 最终收口（探针行为化、-race、xtest 移出产品包、
  真机 IME daemon 重启/CSD 像素/泄漏矩阵、全量门禁）。

## 2026-12-22 B5 探针/测试硬化（实现）

- xtest 验收工具退出产品包：`wg/cmd/wg-xtest`、`platform/x11/xtest.go`、
  `platform/wayland/xtest.go` 统一 `//go:build linux && wgxtest`；相关
  探针构建同步 `-tags wgxtest`；默认 Linux 全树构建不再含注入代码。
- 新增 `linux-robustness-final` 探针：纯包 `-race`（x11/proto、
  wayland/proto、wayland/chrome、linux/options、linux/imeutil、
  linux/keymap）+ 默认 Linux 全树构建 + wgxtest 构建 + 标签护栏；
  tree `d87190e8` 四探针全 PASS（final 123.9s）。
- VM B5（Ubuntu 22.04.3 GNOME Wayland）：双壳 selftest EXIT=0、
  clipOK/multiOK=true；fcitx5 候选 325×34，键入 nihao→候选→点击提交
  “你好是”；fcitx5 杀 PID 9761→source env.sh 重启 PID 10207→候选
  325×34 重建；Wayland CSD 关闭按钮 hover 像素 204→188、移出恢复 204。

## B5 收口（2026-12-22）

- 门禁 PASS tree=`3ce8fdcd`（158 步、audits 110/110 含暗色 15/15，
  无 FAIL/TIMEOUT）；任务 `linux-robustness` CLOSED。
- 验收证据：`wg/tasks/linux-robustness/probe-report.json`、
  `H:/Temp/wg-vm/b5-vm-matrix.txt`。
