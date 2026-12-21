# linux-ime-hot-switch · 计划（2026-12-19）

## 1. 目标

 Linux 单进程运行中，系统在 IBus 与 fcitx 之间切换后，应用**不重启**
即可继续使用当前输入法：组合/上屏/候选/辅助文本/光标定位全部跟随；
行为对齐 gedit（用户基线）。

非目标：
- 不实现客户端候选面板本身（已有 fcitx ClientSideInputPanel）。
- 不改变 IM 内部引擎切换（Super+Space/Ctrl+Space/Shift 已归系统）。
- 不做多窗输入路由（另一任务）。

## 2. 现状与根因（源码事实）

- `platform/linux/linux.go`：`Services.TextInput()` 经 `platformIM()` 的
  `sync.Once` 在进程启动时一次性选择 IBus/fcitx；之后永不重选。
- `platform/linux/textinput_linux.go`：`tiPool` 每 UI 线程共享一个
  `textinput.Service`，其 `Method` 即该固定后端；窗口 Session 的
  `Binding` 由该 Method.Attach 产生，无法在运行中替换。
- `ibus/method.go` 的 `isFcitxCompatAddress` 过滤 fcitx 的 IBus 兼容地址
  （修地址劫持时的防御）。
- VM oracle：gedit 进程 no `GTK_IM_MODULE`（`XMODIFIERS=@im=ibus`、
  `QT_IM_MODULE=ibus`、Wayland 会话），说明它依赖系统 IM 桥接而非
  应用内固定模块；用户实测其在 IBus↔fcitx 间无重启切换可用。

## 3. 方案：可热切换 IME 代理（Method/Binding 双代）

新增 `wg/platform/linux/ime_proxy_linux.go`（package linux）：

- `switchableIM` 实现 `textinput.Method`：
  - 持有当前真实 `Method`（IBus 或 fcitx）、`kind`、host、窗口绑定表；
  - `Start(host)`：启动当前后端；非显式 `WG_IME` 时启动后端监视器；
  - `Attach(winID)`：创建 `imeProxyBinding` 并 Attach 当前后端；
  - `Stop()`：停监视器、Detach 全部绑定、停当前后端；
  - 转发全部可选契约：`KeyFilter`、`CompositionState`、
    `CompositionResetter`、`EngineController`、`PropertyController`、
    `CandidateController`（当前后端不支持时返回安全的空/错误）。
- `imeProxyBinding` 实现 `textinput.Binding`：
  - 持 `inner Binding` 与窗口状态（client/type、focused、caret、surrounding）；
  - Focus/Blur/SetCaret/SetSurroundingText/RefreshCaret/Detach 先记状态再转发；
  - 热切换后 Service/Session 仍持有同一个 proxyBinding，无需重绑会话。

### 后端监视与切换

- 非显式 `WG_IME=ibus|fcitx` 时，monitor goroutine 每 750ms 评估一次：
  - 复用启动选择规则（`XMODIFIERS` 声明 > 可用性）；
  - `ibus.Available()`（地址候选过滤死 daemon/fcitx 假地址）与
    `fcitx.Available()`（会话总线 owner）；
  - 仅当「目标可用且连续 2 拍稳定」才请求切换，避免 daemon 重启抖动；
  - 当前后端不可用而另一后端可用 → 切到可用者；
  - 两者都不可用 → 保持当前后端（其后端自身负责重连），不切。
- 切换在 UI 线程执行（`HostUIA.RunOnUI`）：
  1. `new Method.Start(host)`，先为全部窗口 `Attach` 新 Binding；
  2. 交换 proxyBinding.inner；取消旧 Client 组合（防幽灵 preedit）；
  3. 旧 inner `Blur + Detach`，旧 Method `go Stop()`（绝不阻塞 UI）；
  4. 新 inner 重放状态：`Focus(client,type) → SetCaret → SetSurroundingText
     → RefreshCaret`；
  5. 记录 trace（`ime-switch: ibus -> fcitx` 等）。
- 显式 `WG_IME=ibus|fcitx` 保持固定后端（不自动切，尊重用户/测试配置）；
  `WG_IME=none/WG_NO_IBUS` 仍返回 nil。

### 关键细节

- fcitx 直连 D-Bus 覆盖 X11/Wayland：切换目标明确，不依赖 fcitx 的 IBus
  兼容地址；IBus 地址过滤保持现状。
- 新旧后端并存窗口极短；旧后端 Stop 异步，新后端 Start/Attach 先行，
  按键在 UI 线程内不会跨切换半状态。
- 切换过程可能丢失一次组合串（成熟框架同样取消旧组合）；已提交文本
  与编辑器内容不受影响。
- 监视器只做可用性读取（D-Bus/文件），不触碰 X11 Conn（X11 单线程铁律）。

## 4. 实施步骤

- T0 契约盘点（已完成：Method/Binding/可选接口、pool/service 生命周期）。
- T1 代理类型与状态机 + 控制器转发 + 单测（fake backend）。
- T2 监视器、选择规则、去抖、UI 投递、pending 处理。
- T3 切换编排（Attach 全部→换 inner→旧后端异步 Stop→状态重放）。
- T4 探针：`linux-ime-hot-switch` 静态护栏（proxy/selector/rebind/
  不阻塞 Stop/HostDisplay）+ Linux 交叉编译。
- T5 VM 真窗 A/B：
  - Wayland 壳：IBus 中文→停 IBus/启 fcitx→不重启应用继续 nihao；
    反向 fcitx→IBus；
  - X11 壳：同一矩阵；
  - 候选/上屏/光标定位/emoji 不回归；
  - gedit 同场景对照截图。
- T6 文档：05 Q13、08 §11/§13.7、coverage 轮次、任务 progress。

## 5. 验收

- 应用进程 PID 不变（切换前后同一进程），无需重新聚焦窗口即可继续输入；
- 切换后首键组合走新后端（trace/信号证明），候选与上屏正确；
- 旧后端被停止、无残留候选/组合；无 UI 卡顿（切换不等待 D-Bus Stop）；
- 显式 `WG_IME` 仍固定；无 IM 环境按键原样直通；
- 九任务既有回归与输入专项测试不回归。

## 6. 风险

- fcitx/IBus daemon 启停期间地址文件/owner 抖动 → 两拍去抖 + 仅在
  目标可用时切换。
- 旧后端 Stop 可能阻塞 worker → 后台 goroutine 停止，不阻塞 UI。
- 多窗（若未来启用）需对全部 proxyBinding 重放；当前单窗为主。
- `fcitx.Available()` 打开会话总线有成本 → 750ms 节拍、后端线程执行。