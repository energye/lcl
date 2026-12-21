# wayland-ime-candidate · 计划（2026-12-18）

> 来源：用户 GNOME Wayland 手测：输入法候选框位置不正确。
> 归属：Input/IME 候选定位链路。要求按 GTK Wayland 语义实现。

## 1. 根因（源码）

1. IBus D-Bus 路径 `pushCaret` 把客户区物理像素直接作为
   `SetCursorLocation` 的屏幕坐标；Wayland 无窗口屏幕原点
   （`hubHost.ScreenOrigin=false`），整体偏移。
2. CSD 30px 标题条未计入 surface 局部坐标 → 候选窗整体上移。
3. `Method.caret` 为全局单值，多窗时后一次 `SetCaret` 覆盖前窗。
4. daemon 断线重连后不回放 caret/焦点，候选停在旧位置或隐藏。
5. fcitx `SetCursorRect` 未按 Wayland/CSD 语义校准（需 VM 实测确认
   是窗口局部还是屏幕坐标）。

## 2. 重写架构（对齐 GTK3 ibusimcontext.c）

- 在 `platform/linux/dbus` 增加 `SetCursorLocationRelative` 方法调用
  （IBus 1.5.26 已含，bus/inputcontext.c 确认；GTK Wayland 分支即用
  此方法，坐标=窗口内相对坐标）。
- 坐标契约：`Binding.SetCaret` 收到客户区物理像素 → 加 CSD 高度
  （surface 局部）→ Wayland 调 `SetCursorLocationRelative`；
  X11 保持 `SetCursorLocation`（屏幕绝对坐标）。
- caret 按 binding（窗口）存储，只有当前 focused binding 的 caret
  生效；Focus 切换时重放对应窗口 caret。
- caret 更新合并限频（与 freeze 任务共用 worker），组合期逐键不
  风暴式 D-Bus。
- 重连/FocusIn/引擎切换后回放 caret + 周边文本。
- fcitx：按 VM 实测确定 SetCursorRect 是否需要 CSD 偏移；必要时
  增加 SetCursorRectV2（浮点缩放）。

## 3. 实施步骤

- T0 VM 实测基线：记录 IBus `SetCursorLocation` 实际坐标与候选框
  像素位置（gdbus 监听 + 截图/面板几何），确认偏移量。
- T1 dbus 封装支持相对坐标方法；单测 wire 参数。
- T2 IBus 路径：相对坐标+CSD 偏移+每窗 caret+重连回放。
- T3 fcitx 路径：坐标语义校准（V2 缩放）。
- T4 多窗/多屏/DPR 缩放矩阵单测与探针 `wayland-ime-candidate`。
- T5 VM 验收：窗口移动/最大化/CSD/多窗，与 gedit 并排比对。

## 4. 验收

- 候选框贴当前光标下方（与 gedit 误差 ≤1 字符高），任意窗口位置
  不偏移；CSD/最大化/多窗/daemon 重连均正确。
- X11 路径不回归（绝对坐标仍正确）；全量门禁 PASS。

## 5. 非目标

- IBus Wayland 候选仍由 IBus 面板/GNOME Shell 绘制（客户端不接管）。
- X11 候选交给 fcitx 自身 UI（不做客户端面板）。
