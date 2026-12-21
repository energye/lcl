# wayland-shell-freeze · 计划（2026-12-18）

> 来源：用户 GNOME Wayland 手测：窗口有时整窗卡死（点击/键入/重绘全停）。
> 归属：Host/Shell＋Input/IME 传输层。要求按成熟框架重写，不打补丁。

## 1. 已确认根因（源码）

1. `Container.FrameOnce` 持 `c.mu` 调 `syncIMECaretLocked()` →
   `Session.SetCaret/SyncSurrounding` → IBus/fcitx `SetCursorLocation`/
   `SetSurroundingText` 同步 D-Bus `Call`（`dbus.go` 超时 3s）。
2. 按键 `Binder.key` → `Method.FilterKey` → `ProcessKeyEvent` 同步 D-Bus
   （3s），preedit 回调再触发 SetCaret → 每键可叠加多次 3s。
3. `dbus_bus_register` 无超时（libdbus 默认 ~25s）；daemon 重启/地址残留时
   首键可冻结数十秒。
4. Wayland 读 socket 无超时（`wire.go readOne`）、Start/configure 主线程
   Roundtrip/忙等（3s）；Presenter 双 buffer busy 等待可挂住呈现。
5. `InvokeSync` 无超时；跨线程同步等待 UI 线程时若 UI 在 D-Bus 中会互锁。

## 2. 重写架构（对齐 GTK3/Qt/Chromium）

- **IME 传输层改为异步 actor**：每个 Method 一个专属 goroutine 持有
  D-Bus 连接与对象生命周期；UI 线程只投递意图（Focus/Caret/Surrounding/
  Key/Property），不发起任何同步调用。
- **按键语义对齐 GTK IBus 模块**：IME 激活时 UI 侧乐观消费按键
  （`FilterKey` 立即返回 true），`ProcessKeyEvent` 在 worker 异步执行；
  引擎不消费时经 `ForwardKeyEvent` 信号把原键注入应用键链。键盘引擎
  状态直接放行。禁止 UI 等待 ProcessKeyEvent 回复。
- **Caret/Surrounding 合并投递**：worker 侧合并最新值（旧值可丢），
  按帧/限频下发，不进入容器锁。
- **连接生命周期**：connect/register/CreateInputContext/SetCapabilities
  全带超时与指数退避；daemon 断连自动重建并回放 Focus/Caps/Caret。
- **事件循环防护**：Wayland fd 读超时、Roundtrip 超时；帧呈现等待改为
  非阻塞状态机（busy 缓冲下跳过并请求下一帧，不 spin 等 release）。
- **看门狗**：主循环心跳超过阈值 dump goroutine 栈＋trace 并退出保护，
  供 VM 压测取证；正常路径零开销。

## 3. 实施步骤

- T0 复现与基线：VM GNOME Wayland 运行 input，脚本化连续输入/切换/
  拖动/最小化/daemon 重启，记录当前卡死停顿与 pprof 栈。
- T1 `platform/linux/dbus`：Call 支持上下文超时、注册超时；
  增加 worker 化所需的连接所有权约束（单 goroutine）。
- T2 IBus Method 异步化：命令队列、按键乐观消费+ForwardKey 注入、
  caret/surrounding 合并、重连回放；删除 UI 线程上的全部 `.Call`。
- T3 fcitx Method 异步化：同上，保留现有能力位/周边文本语义。
- T4 引擎接线：`Container.syncIMECaretLocked` 只投递、不等待；
  `Binder.key` 不再同步等 IME 回复；`InvokeSync` 增加超时/降级。
- T5 Wayland 壳：readOne deadline、Roundtrip 超时、presenter busy 非阻塞。
- T6 单测/探针：异步状态机、超时、重连、ForwardKey、锁内无 D-Bus
  静态护栏；`gateprobes` 注册 `wayland-shell-freeze`。
- T7 VM 压测：每场景 ≥20 轮，UI 停顿 <200ms；watchdog 无触发；
  daemon 重启 5 次输入自恢复。

## 4. 验收

- 连续输入/切换/拖动/最小化恢复/daemon 重启各 20 轮无卡死、无死锁。
- 任意时刻 `FrameOnce` 与容器锁内无跨进程调用（静态/动态证据）。
- x11/win32 既有 IME 路径不回归；全量门禁 PASS。

## 5. 非目标

- 不改输入协议语义本身（切换/候选归 wayland-ime-switch/candidate）。
- 不引入 cgo；不替换 libdbus 依赖。
