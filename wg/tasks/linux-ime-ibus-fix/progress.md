# linux-ime-ibus-fix · 进度（2026-12-18）

## 1. 复现与定论（VM X11 + IBus 1.5.26 libpinyin）

- Ctrl+Space：直连客户端没有面板全局抓键，键到 `FilterKey` 但引擎不切换。
- Shift：引擎 `UpdateProperty InputMode 英文/中文`，raw 英文/中文组合均正常。
- Super+Space：GNOME 全局引擎切 `xkb:us::eng`；窗口 `FocusOut` 触发 X11 壳
  `BlurFocus()` 清引擎焦点、`FocusIn` 不恢复 → 后续按键/鼠标断流（观感卡死）；
  另见 `GlobalEngineChanged` 回调回写 `SetEngine`（回声）。
- 候选窗/顶栏指示：应用内无候选；同会话 gedit 正常。IBus daemon 路由规则
  （ibus inputcontext.c）：客户端带 `LOOKUP_TABLE(1<<2)`/`AUXILIARY(1<<1)`/
  `PROPERTY(1<<4)` 时对应信号只发客户端，面板拿不到 → 候选窗消失、
  顶栏中英/输入法指示不同步。GTK3/Qt 的客户端能力位只有
  `PREEDIT|FOCUS|SURROUNDING`，候选/属性全归面板。

## 2. 修复实现（对齐 GTK3/Qt/IBus 面板语义）

- `textinput`：新增 `CompositionResetter` + `Service.ResetComposition()`。
- IBus：
  - 能力位= `PREEDIT|FOCUS|SURROUNDING`（不带 AUX/LOOKUP/PROPERTY）；
  - Focus 默认**跟随系统全局引擎**（GetGlobalEngine 镜像）；`WG_IBUS_ENGINE`
    显式才强制；Focus 下发 `ContentType (uu)`（number/phone/url/email）；
  - 切换热键归系统：GNOME `switch-input-source` 绑 `<Control>space`
    （顶栏随系统输入源同步）；应用内兜底触发器=切**全局引擎** IME↔键盘
    （按下/抬起消费，Alt/Super 放行）；Shift 走引擎 InputMode 切中/英；
  - `GlobalEngineChanged` 只镜像（m.eng/lastIME/lastKeyboard），不回写
    `SetEngine`；
  - `UpdatePreeditText` 解析 IBusText 下划线属性（rune 偏移）→
    `CompositionStyle.Clauses`（细/双/low），游标照旧；
  - `Toggle()` 复用触发器；CandidateClicked 保留（无候选时空操作）。
- X11 壳：FocusOut 只 `ResetComposition`（不再 `BlurFocus`）+释放指针捕获；
  引擎焦点保留，回焦直接继续输入。
- fcitx：补 `ResetComposition`（FocusOut→FocusIn 回放 + 客户端组合兜底）。
- dbus：新增 `ContentTypeValue` 变体 `(uu)` 编码（Properties.Set）。

## 3. VM 真窗验收（X11 + GNOME Shell 面板）

- **顶栏同步**：系统 Ctrl+Space → 顶栏 `zh`（汉语源）/再切回；Shift →
  顶栏 `中↔英`；应用跟随 GlobalEngineChanged（raw abc / 中文 preedit）。
- **候选弹窗**：输入 nihao 出现贴光标候选（1.你好 2.你号 3.你 4.尼 5.呢，
  辅助 `ni hao`，clauses=1）；数字 2→你号；鼠标点选→你好；↑↓/空格可用。
- Super+Space/Alt-Tab：窗口失焦只复位组合、焦点保留；回切不点输入框直接
  输 m→preedit 名。
- 证据：H:/Temp/wg-vm/{al-start,al-ctrl1,al-shift,al-sys,al-xkb,al-back2,
  final-vis,w1-popup,w4}.png、ibus-align.log/ibus-final.log。

## 4. 回归

- fx-ibus.sh：独立 daemon（固定 `unix:path=/tmp/wg/ibus-99.sock`，不加 -r，
  不碰桌面会话 daemon）；探测键判中英模式（英文则 Shift 切中文）；三段：
  中文 preedit+Commit → Ctrl+Space→英文 abc → Ctrl+Space→IME。XT1=0，
  桌面 GNOME daemon PID 全程存活。
- 事故与修复：首版脚本 `-r` 曾替换/杀掉桌面会话 daemon（地址文件被清空，
  即用户所述“ibus 没启动成功”一类现象）；已 `systemctl --user restart
  org.freedesktop.IBus.session.GNOME` 恢复，并改为独立地址 daemon。
- fcitx fx-x11.sh XT1–XT4 全 0；Wayland ti3 冒烟 XT=0；IBus live 探针 PASS
  （Ctrl+Space 全局引擎 libpinyin→xkb:us::eng→libpinyin）；单测 4 项 PASS。

## 5. 深入对齐审计结论（IBus / fcitx vs 成熟框架）

- IBus 已对齐：能力位（GTK3/Qt 同口径）、引擎跟随/全局切换、热键系统侧、
  preedit 文本/游标/下划线分段、commit/hide/delete/surrounding、ForwardKey、
  Reset、候选/辅助/属性面板化、ContentType、daemon 重启重建。
- 已知差异/余项：应用内兜底切引擎不改变 GNOME 输入源（顶栏以系统切换为准，
  文档已注明）；PropertyController 默认空（属性 UI 归面板）；
  页/候选导航由面板处理（IBus 客户端 API 无翻页）；fcitx 的 Ctrl+Space
  依赖 fcitx 全局热键（Wayland 无仿 text-input 的全局抓键时需另配）。
- 测试/环境：fx-ibus 独立 daemon；桌面 IBus 用 systemctl 重启，禁宽 pkill。

## 6. 收口

- [x] 代码/单测/探针实现；文档 05/08/coverage 同步（待最终 tree 数字）。
- [ ] task verify → 全量门禁 → close（等用户复测确认后执行）。
- [ ] 停用户真窗复验与提交授权（未授权不提交）。