# wayland-text-input-v3 · 计划

> 状态：NEW（2026-12-17 立项）。归属 ime-platform-service R5。
> 架构拍板：Wayland 壳输入通道=**合成器协议 text-input-v3**（应用↔合成器↔
> 输入法），X11 保持现有 fcitx5/IBus D-Bus 直连；一次解决 Wayland 候选
> 绝对定位缺口（协议携带 surface 局部光标矩形，面板由输入法/合成器贴光标）。

## 1. 目标

- `platform/wayland` 实现 zwp_text_input_v3 客户端：enable/disable、
  commit_string、set_preedit_string（含光标）、set_cursor_rectangle、
  delete_surrounding_text、content_type/surrounding_text；同一帧 commit 生效。
- 新 `textinput.Method/Binding` adapter 桥接既有契约：Focus↔enable、
  SetCaret↔cursor_rectangle、SetComposingRegion↔preedit、
  Commit↔commit_string、周边文本/删除沿用 Provider/Deleter。
- 后端选择语义：Wayland 会话且协议可用→原生通道（默认）；
  `WG_IME_LEGACY=1` 或协议缺失→回落现有 D-Bus 后端（A/B）。
- X11 链路零改动；双通道互斥，不重复消费按键。

## 2. 协议事实（待 T0 定稿记录）

- manager：`zwp_text_input_manager_v3.get_text_input(seat)`（每窗一对象；
  泄漏温床，destroy 纪律）。
- 状态机：enter(surface)→enable→（输入法 popup 就绪后）commit_string/
  preedit/cursor_rect 同帧 commit；leave→disable；serial 幂等。
- 应用侧不再 ProcessKeyEvent：组合串/提交均由合成器侧输入法产生；
  壳只负责文本落库与 preedit 呈现（沿用编辑器 inline composing）。

## 3. 里程碑

- **T0 oracle**：VM 内确认 sway（Ubuntu 22.04 版本）已暴露
  `zwp_text_input_manager_v3` 与 `zwp_input_method_manager_v2`；
  fcitx5 wayland 模块以 IM 身份接入（layershell 候选）；wayland-info
  级别证据 + fcitx5 日志。
- **T1 协议层**：wayland 包内 text_input 对象与事件解码、状态机单测
  （rollback/序列号/跨帧行为用假合成器或纯编解码断言）。
- **T2 Shell 接线**：每窗绑定；Focus/Blur；光标矩形（物理像素）；
  preedit/commit 驱动编辑器；周边文本节流；删除应用。
- **T3 选择与回退**：WG_IME/auto/Legacy 语义；X11 不回归；
  daemon 重启（合成器管理）与壳重连语义复核。
- **T4 VM 验收**：sway headless 下 `input --host=wayland`：nihao+空格→
  `你好` 上屏（trace/截图）、preedit 光标、候选窗贴光标（grim 画面内
  位置断言）、断连/重连路径；可选 GNOME-Wayland 冒烟（GDM
  `WaylandEnable=true` 一次性切换，可回退）验证 IBus/mutter 路径。
- **T5 收口**：探针（协议编解码/cross 编译/契约冒烟）、05/08/
  coverage-audit、verify→全量门禁→close；停真窗复验与提交授权。

## 4. 验收口径

- Wayland 下逐键 preedit（合成器来源）与 commit `你好`；候选窗在
  grim 帧内相对输入框位置正确（不再依赖 X11 原点技巧）。
- X11 现有 D-Bus 全量验收不回归；`WG_IME_LEGACY` A/B 可切且互斥。
- 交叉编译四目标绿；全量门禁 110+15+§6A 不缩减。

## 5. 非目标

- 不改 X11 链路；不做客户端自绘候选面板；fcitx4/搜狗不做；
  ibus/fcitx D-Bus 后端代码保留（X11 与回退使用）。
