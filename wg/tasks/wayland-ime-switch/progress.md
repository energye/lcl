# wayland-ime-switch · 进度（2026-12-18）

## 状态

- SPEC_RED：用户反馈已导入。
- 实现：
  - Wayland 下应用不再抢 Ctrl+Space（切换权归系统/合成器；
    `FilterKey` 仅在非 Wayland 保留 X11 兜底触发器）。
  - `textinput.Service.WindowKeyboard` + Wayland `wl_keyboard
    enter/leave`：窗口失焦只 Reset 组合、保留引擎焦点；回焦重发
    Focus（自愈）。
  - IBus 过滤 fcitx5 伪造的 `fcitx_random_string` 地址，并校验注册
    文件 PID 确为 ibus-daemon（死 daemon/被 fcitx 覆盖的文件跳过）。
  - 后端选择按可用性回退：会话声明 `@im=ibus` 但 IBus 地址不可用、
    fcitx 在运行 → 选 fcitx（反之亦然）；X11 不带 WG_IME 也能用上
    正在运行的 fcitx。
  - fcitx 任何选中路径（WG_IME/XMODIFIERS/活探测）在 IC 建立后
    **只 Activate 一次**（每连接/IC）；后续 Focus（含同一应用内换
    输入框）不再重激活——否则会把用户已切到的英文模式重置回默认
    中文。daemon 重启/新 IC 时重置并在下次 Focus 激活一次。
  - 默认 IME 不再硬编码 libpinyin：优先 WG_IBUS_ENGINE → 引擎缓存中
    第一个非键盘引擎。
- 探针：`wayland-ime-switch` PASS（交叉编译 + 语义护栏）。

## VM 证据（GNOME Wayland，switch-input-source=[Super,Control]+space）

- Super+Space：`ibus engine` libpinyin→xkb:us::eng→libpinyin；
  应用 `GlobalEngineChanged` 两次跟随。
- Ctrl+Space：同样 libpinyin→xkb:us::eng→libpinyin。
- Alt+Tab 焦点：`wlkey: focus active=false/true` → `ibus: focus win=10`
  重放，回焦继续输入。

## 2026-12-19 输入整体回归收敛（补充）

- IBus 不再每次 Focus 重写 `SetEngine`（会重置 libpinyin 的 Shift 英文
  模式）：默认跟随全局引擎，仅 `WG_IBUS_ENGINE` 显式强制应用一次；
  实测重启应用后模式保持（consumed=true）。
- fcitx `activated` 从 Method 全局改为每 IC：新 IC/daemon 重启 FocusIn
  后激活一次，多窗/重连不直通英文。
- IBus Blur 仅在本窗失焦且无其它窗口接替时 FocusOut（共享 InputContext
  不被后台 Detach 打掉）；控制器连接在 worker 内重读。
- live：IBus engines=889、fcitx engines=706 PASS；详见 docs/08 §13.7。
