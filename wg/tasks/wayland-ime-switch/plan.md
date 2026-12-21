# wayland-ime-switch · 计划（2026-12-18）

> 来源：用户 GNOME Wayland 手测：输入法不能随意切换，某些时候切换失败。
> 归属：Input/IME。要求对齐 GTK3/Qt 成熟语义，必要时重写控制器。

## 1. 根因（源码）

1. 应用层 `consumeTrigger`（Ctrl+Space）→ `SetGlobalEngine`＋上下文
   `SetEngine`，与 GNOME 的输入源切换（Super+Space/系统绑定）重复，
   互相覆盖；GNOME 顶栏指示与应用引擎状态可能分叉。
2. Wayland 壳未接 `wl_keyboard enter/leave`，D-Bus 路径拿不到焦点
   变化 → 失焦不 Reset、切回不自愈；`Session.Focus` 同 client/type
   早退使重点击无法重建。
3. 引擎回退硬编码 `libpinyin`；`lastIME/lastKeyboard` 冷态为空。
4. fcitx 仅在 `WG_IME` 显式时 Activate；经 `XMODIFIERS`/活探测选中
   的路径不激活 → 看似“切了没反应”。
5. 原生 text-input-v3 无应用内触发器（正确，归合成器）；但两套后端
   在会话中的选择条件不透明，用户无法预期当前走哪条。

## 2. 重写架构

- 新增统一的 **InputMethodController**（平台无关语义）：
  - 后端选择：Wayland 会话按成熟框架规则——显式 `WG_IME` 最优先；
    否则 GNOME 显式 IBus 模块走 D-Bus IBus；无显式模块且合成器提供
    text-input-v3 → 原生；否则活探测 fcitx/IBus。选择结果写 trace/UI。
  - 切换语义：**Wayland 下切换权归系统/合成器**。应用不再主动
    `SetGlobalEngine`；只跟随 `GlobalEngineChanged`/输入源变化镜像。
    Ctrl+Space 不再由应用拦截（除非用户显式开启 legacy 抓键）。
  - 焦点语义：`wl_keyboard enter/leave`→FocusIn/FocusOut；失焦只
    Reset 组合，不清引擎；回焦按当前编辑语义重发 enable/focus/caret。
  - 引擎状态：以 daemon 全局引擎为唯一真值，冷态查询 `ListEngines/
    GetGlobalEngine`；不硬编码引擎名，`WG_IBUS_ENGINE` 仅覆盖。
  - fcitx：任何激活路径都经 Controller1 Activate + IC CurrentIM 跟随。
  - daemon 重启：地址候选重连、重建 IC、回放 Caps/Focus/引擎/Caret。
- X11 保留“无面板时的应用内兜底触发器”，与 Wayland 显式区分。

## 3. 实施步骤

- T0 VM 复现矩阵：Super+Space、系统绑定 Ctrl+Space、Shift、fcitx
  显式/探测、Alt+Tab、daemon 重启；与 gedit 对照记录。
- T1 控制器接口与状态机（后端选择/引擎镜像/焦点/切换策略）。
- T2 IBus 路径：删除应用全局切换；GlobalEngine 跟随；重连回放；
  失焦 Reset；`Session.Focus` 自愈。
- T3 fcitx 路径：激活/引擎跟随/Wayland 焦点。
- T4 Wayland 壳：`wl_keyboard enter/leave` 接线（与 CSD 活动态共用）。
- T5 单测/探针 `wayland-ime-switch`：切换 20/20、无回声、无重复
  toggle、焦点自愈。
- T6 VM 验收：GNOME Wayland（IBus）与 sway（text-input-v3/fcitx）双环境。

## 4. 验收

- 20 次连续切换全部成功，顶栏与文档/候选状态一致；与 gedit 行为一致。
- Alt+Tab/输入源切换后无需重点击；Shift 中英切换正常。
- daemon 重启后自动恢复；fcitx 显式与 XMODIFIERS 路径均可用。
- X11/Win32 IME 既有行为不回归；全量门禁 PASS。

## 5. 非目标

- 不实现客户端自绘候选/属性面板（归面板/合成器）。
- 不改变 IBus/fcitx 协议能力位口径（已对齐）。
