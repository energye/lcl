# linux-ime-ibus-fix · 计划（反馈任务，2026-12-18）

> 来源：用户真窗实测反馈（input 示例 + X11 + IBus 1.5.26 libpinyin）。
> 归属：Input/IME（linux-ime-ibus 后续修复轮）。

## 1. 复现结论（VM 实测）

1. **Ctrl+Space 不切换**：按键到达 `ibus.Method.FilterKey` 且
   `ProcessKeyEvent` 返回 consumed=false，daemon 不做任何切换（我们的
   直接 D-Bus 客户端没有 panel 全局触发器；引擎本身也不处理 Ctrl+Space）。
2. **Shift 切英文正常**：trace `UpdateProperty InputMode 英文` 后
   `key consumed=false`，raw 字母落盘；Shift 再按回到中文。
3. **Super+Space 后输入断流、窗口像卡死**：GNOME 把全局引擎切到
   `xkb:us::eng`；窗口收到 FocusOut（输入法源切换弹层），X11/Wayland
   壳的 `BlurFocus()` 把**引擎焦点整个清掉**；FocusIn 不恢复 → 后续
   按键不进入 IME/文本、鼠标点击落到空焦点（用户观感=卡死）。
   现有 JS 侧还出现 `Set global engine failed: 操作被取消`（环境侧，
   但不应导致客户端断流）。
4. **应用内无候选弹窗**：同一会话 gedit 候选弹窗正常（GNOME 面板
   工作）；本客户端有内联 preedit、↓+空格可选候选，但面板不显示候选。
   需查 `SetCursorLocation` 上报值与面板信号链路。
5. **回声隐患**：`GlobalEngineChanged` 回调内回写 `SetEngine` 同一引擎。

## 2. 修复设计

- **焦点保持（X11+Wayland）**：窗口 FocusOut 不再 `BlurFocus()` 清引擎
  焦点；只取消 IME 组合（Client.CancelComposing）并保留 textinput 会话
  焦点；FocusIn 无需恢复动作，输入立即可用。窗口失活/输入法源切换不再
  “卡死”。
- **Ctrl+Space 触发器**：`FilterKey` 识别 Control+Space（按下/抬起都消费；
  按住其他修饰符时不拦截）：
  - 当前引擎有 InputMode 属性（libpinyin 等）→ `PropertyActivate("InputMode",0)`
    切中/英（等价 Shift，英文可直打）；
  - 无 InputMode（键盘引擎）→ `SetGlobalEngine(最近 IME 或 WG_IBUS_ENGINE
    或 libpinyin)` 切回中文输入法。
- **跟随全局引擎**：Focus 不再无条件对上下文 `SetEngine`（仅
  `WG_IBUS_ENGINE` 显式指定时强制）；`GlobalEngineChanged` 只更新本地
  状态（m.eng/props/surround 失效、重新等属性注册），不回写 SetEngine。
  Super+Space/GNOME 源切换后，本应用与面板/其他应用保持一致。
- **候选窗**：先加 `SetCursorLocation` 诊断打印，实测上报坐标与面板
  行为；按结果修正（坐标/能力位/信号时序），目标=应用内候选弹窗可见且
  可鼠标/键盘选择；若为面板侧限制，必须给出机制级解释与替代（键盘选择）
  并同步 docs。
- **回归**：X11 fcitx/IBus 现有脚本、Wayland text-input-v3 冒烟、单测、
  探针、全量门禁；文档 08/05/coverage 同步。

## 3. 验收

- Ctrl+Space 1 次→英文（raw），再 1 次→中文（preedit/候选）；Shift 同。
- Super+Space 切英文/中文后，应用内直接可打；与 gedit 一致。
- 失焦（Alt-Tab/源切换）返回后不用重新点击即可继续输入；组合取消无残留。
- 应用内候选弹窗：输入 nihao 出现候选，↑↓/数字/空格与鼠标均可选择；
  退化时必须有书面根因与替代路径。
- X11/Wayland 双壳验证；fcitx 路径不回归；全量门禁 PASS。

## 4. 非目标

- 不改 X11/Wayland 壳以外的平台；不引入 cgo；不做客户端自绘候选面板
  （面板应属 IBus 面板/GNOME Shell；本任务只保证协议侧触发面板正确显示）。