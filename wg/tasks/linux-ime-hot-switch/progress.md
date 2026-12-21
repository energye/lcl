# linux-ime-hot-switch · 进度（2026-12-19）

## 状态

- SPEC_RED：用户反馈已导入（gedit 基线：IBus↔fcitx 无重启切换）。
- 实现（可热切换代理，`wg/platform/linux/ime_proxy_linux.go`）：
  - `switchableIM` 实现 textinput.Method：持有当前真实 IBus/fcitx
    Method、窗口代理表与选择器；转发 KeyFilter/CompositionState/
    CompositionResetter/EngineController/PropertyController/
    CandidateController。
  - `imeSwitchBinding` 实现 Binding/SurroundingTexter/CaretRefresher：
    记录 client/type、focused、caret、surrounding；切换时只替换 inner，
    Service/Session 持有的代理对象不变。
  - 后端选择：`selectIMKind` 复用 WG_IME/XMODIFIERS/可用性规则；
    `ibus.DaemonAlive()` 实际探测私有总线连通（区分残留地址文件），
    `fcitx.Available()` 会话总线 owner。
  - monitor（750ms，非显式 WG_IME）：目标可用且连续 2 拍稳定才切换；
    当前后端不可用而另一后端可用 → 切换；两者都不可用保持当前并由
    后端自身重连。
  - 切换在 UI 线程执行：新后端 Start+Attach 全部窗口 → 换 inner →
    旧 inner Blur/Detach + 旧 Method `go Stop()`（不阻塞 UI）→
    重放 Focus/SetCaret/SetSurroundingText/RefreshCaret；取消旧组合串。
  - `WG_IME=ibus|fcitx` 显式固定后端，不自动切换（尊重测试/强制配置）；
    `WG_IME=none/WG_NO_IBUS` 仍关闭 IM。
  - `platform/linux/linux.go` platformIM 改接入 newIMEHotSwitch。
- 单测：`wg/platform/linux/ime_proxy_linux_test.go`
  - 切换重放（Focus/Caret/Surrounding）、代理对象不变、后续键转发新后端、
    旧后端异步 Stop；
  - 新后端 Attach 失败回滚保留旧后端。
- 探针：`linux-ime-hot-switch` PASS（交叉编译 + 静态护栏：
  proxy/selector/DaemonAlive/HostUIA/异步 Stop/RefreshCaret）。

## VM A/B（同一进程，不重启）

| 场景 | 证据 |
|---|---|
| Wayland IBus→fcitx | 停 IBus、启 fcitx 后日志 `ime-switch: backend ibus -> fcitx（1 窗）`；fcitx `CurrentIM=pinyin`、`UpdateClientSideUI` 7 候选、按键 consumed=true；输入 `nihao` 候选正常 |
| Wayland fcitx→IBus | `ime-switch: backend fcitx -> ibus（1 窗）`；应用 PID 不变（12530）；IBus accepted；Shift 后 preedit `你哈→你好` |
| X11 IBus→fcitx | `ime-switch: backend ibus -> fcitx（1 窗）`；fcitx 按键 consumed 序列；X11 窗口页面正常、fcitx 候选贴光标（screen-x11-hot-b.png） |
| X11 fcitx→IBus | `ime-switch: backend fcitx -> ibus（1 窗）`；IBus 按键到达；同一进程 |
| 显式 WG_IME | 仍固定单后端（不自动切换），与测试/强制配置语义一致 |

## 已知边界

- 启动器/测试脚本若设置 `WG_IME=...`，代理视为显式固定；热切换验收需
  不带该变量启动。
- IBus daemon 重启后引擎 InputMode 回到默认（英文）；切到中文仍需系统
  Shift/输入源操作，与 IBus 自身一致。
- 两个 daemon 同时在线且 XMODIFIERS 声明 IBus 时保持 IBus（不因 fcitx
  新启动而抢占）；系统真正切换（停 IBus 或地址被 fcitx 接管）才切换。
- 旧组合串在切换时取消（不提交）；已上屏文本不受影响。
- 多窗输入仍受 Wayland/X11 主窗分发限制（另一任务）。

## 待办

- 用户复测后五任务+本任务统一门禁 → close → 提交授权。
- docs/05 Q13、08 §13.8、coverage 第 217 轮已同步。

## 部署与复测口径

- VM `/tmp/wg/wg-input-final2` = final49
  （md5 `2133c7a4c6a5706b1b1b7b5047198896`，热切换代理 + X11 pixmap
  双缓冲 + 背景 None），当前为 X11 壳窗口（无 WG_IME，初始 IBus）。
- 用户切换脚本：`/tmp/wg/switch-fcitx.sh`（停 IBus/启 fcitx）与
  `/tmp/wg/switch-ibus.sh`（停 fcitx/恢复 IBus）；应用同一 PID 自动跟随。
- 也可 `/tmp/wg/run-x11-hot.sh` 走 X11 壳同矩阵。