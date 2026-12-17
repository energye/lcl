# linux-ime-ibus · 计划

> 状态：进行中（T1–T3 完成，待门禁/close）。归属 ime-platform-service R4
> （Linux 首期，2026-12-17 由 GTK 方案改判为 IBus 客户端，依据见 §1）。

## 1. 路径拍板

- wg 的 Linux 壳是自有窗口壳（X11 wire / wl_shm），不是 GTK 工具箱应用：
  `GtkIMContext` 只能挂在 GTK 应用里，对自有壳不适用；
- 成熟 embedder（Chromium ui/linux、Qt）在自有窗口下均直连 **IBus D-Bus
  私有总线**（注册文件 `~/.config/ibus/bus/<machine>-unix-<display>`）；
- 因此 Linux 首期 = `platform/linux/ibus` 纯 Go 客户端（无 cgo，purego
  dlopen libdbus-1）：X11 与 Wayland 两壳共用，不依赖壳协议；
- text-input-v3（sway headless 下无输入法面板支持）仍归 ime-platform-service
  R5；GTK 路径仅未来 GTK 宿主需要，暂无排期。

## 2. 里程碑

- **T0 规格 oracle**（VM 内 python 持久连接探针）：私有总线地址/连接生命周期/
  capabilities→FocusIn→SetEngine 顺序/libpinyin InputMode 直通/信号时序，
  全部实证（见 progress §1）。
- **T1 契约**：`wg/textinput/key.go`：中性 KeyInput/KeyFilter/HostScreen
  （IME 先行；仅依赖 geom，符合 C17）。
- **T2 后端**：`platform/linux/ibus`（dbus.go 纯 Go libdbus 绑定 + method.go
  Method/Binding/KeyFilter/CompositionState）+ `platform/linux` 会话
  （Pool 线程级服务 + 窗口级会话，与 Windows 同构；Services.TextInput 接线；
  `WG_NO_IBUS` A/B）+ 两壳 binder/shell 接线（X11 keysym/修饰位映射与
  TranslateCoordinates 候选定位；Wayland xkb/WinID=surface id，原点缺口）。
- **T3 验收**（VM 真机，两壳）：
  - X11（Xvfb :99 + XTEST）：nihao+空格 → preedit 年→你→你和→你哈→你好，
    CommitText 你好，截图双帧 md5 不同；
  - Wayland（sway headless + wlroots 虚拟键盘）：同一 trace 与提交；
  - A/B：WG_NO_IBUS=1 原始键入落 nihao（后端未消费）；
  - 探针：FilterKey 委派语义 + linux 子树交叉编译；
  - 台账：05-API-ROADMAP（树/依赖表/Q13）、08 手册 §10、coverage-audit。
- **T4 收口**：verify → 全量门禁 → close（停点：用户真窗复验 + 提交授权）。

## 3. 验收口径

- 逐键 `consumed=true`（IME 先行，未消费键才进引擎键链）；
- preedit 串逐键与 IBus oracle 一致；空格提交后字段=你好、"当前内容：你好"；
- typing/commit 两帧截图 md5 不同；A/B 对照组原始键入落 nihao；
- 交叉编译四目标绿；全量门禁 110 窗+暗色 15+§6A 不缩减。

## 4. 非目标 / 缺口

- Wayland text-input-v3 与 GTK 路径（见 §1）；
- Wayland 候选窗定位（wl 无屏幕原点能力；X11 走 TranslateCoordinates）；
- 候选面板显示（验收 daemon 以 `--panel disable` 运行）。
