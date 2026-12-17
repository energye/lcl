# wayland-text-input-v3 · 进度

## 0. 立项（2026-12-17）

- 架构拍板：Wayland 输入通道改走合成器协议（text-input-v3），X11 保持
  D-Bus；候选定位缺口由协议解决；`WG_IME_LEGACY=1` 可回退。
- GDM 登录页无 Wayland 选项的原因（用户观察答疑）：`/etc/gdm3/custom.conf`
  `WaylandEnable=false`（会话文件 ubuntu-wayland.desktop 存在、GPU=vmwgfx
  可支持）；可按需改 true+restart gdm3 做 GNOME 冒烟，不影响 sway 自动化。

## 1. T0 oracle（完成）

- [x] sway 1.7 全局实证（自写 registry dump 临时探针）：zwp_text_input_manager_v3 v1、zwp_input_method_manager_v2 v1、zwlr_layer_shell_v1 v4、wl_seat v7
- [x] fcitx5 具备 libwayland.so（wayland 通道）+ libwaylandim.so（input-method-v2 IM 后端）
- [x] 组合/提交/光标矩形时序随 T1/T2 客户端实现实证（见 §4）
- 备注：VM 无 wayland-info（wayland-utils 包不可得）；用 wg 自身 wire 的临时 registry 探针替代（已删源，二进制 /h/Temp/wg-vm/ti3probe）。

## 2. T1 协议层（完成）

- `wg/platform/wayland/textinput_v3_linux.go`：
  - `TextInputManager`（registry 绑定 zwp_text_input_manager_v3）；
  - `TextInputV3`：set_surrounding_text/set_text_change_cause/
    set_content_type/set_cursor_rectangle/commit/enable/disable/destroy；
    事件 enter/leave/preedit_string/commit_string/delete_surrounding_text/done。
- **根因 1（首测）**：`get_text_input` 参数顺序违反 XML（new_id 必须先行、
  seat 在后）。首次 VM 冒烟应用启动即退出：
  `invalid arguments for zwp_text_input_manager_v3@8.get_text_input`。
- **根因 2（二次）**：request opcode 整表按“功能描述序”猜错。XML 声明序为
  destroy=0、enable=1、disable=2、set_surrounding_text=3、
  set_text_change_cause=4、set_content_type=5、set_cursor_rectangle=6、
  commit=7；错位表现为 `wl_display.error obj=1 code=1 invalid arguments for
  zwp_text_input_v3@13.set_surrounding_text`。已按 XML 整表修正并加单测。
- `wg/platform/wayland/ti_method_linux.go`：nativeIM/nativeBinding
  （textinput.Method/Binding 适配）——done 前缓冲、done 一次性应用
  （删除→提交→preedit）、leave 回滚、密码 Disable、SetCaret→cursor_rectangle、
  SurroundingText rune↔byte 换算、Detach 销毁 TI。
- 单测 `textinput_v3_linux_test.go`（VM Linux 执行，全 PASS）：请求 opcode/
  参数逐字节、事件解码（allow-null）、done 前缓冲、跨帧、leave 回滚、
  serial 重复/回退照常应用（GTK 语义）、字节/rune 换算。

## 3. T2 Shell 接线（完成）

- `wg/platform/wayland/shell_linux.go`：App 增 tiMgr/tiIM；ensure 绑定
  zwp_text_input_manager_v3；`waylandServices.TextInput` 原生优先、
  `WG_IME_LEGACY=1` 或协议缺失回落 D-Bus。
- `wg/platform/wayland/wire.go`：dispatch 增 TextInputManager/TextInputV3。
- 每窗一 TI 对象（winID=wl_surface 对象号）；Focus/Blur↔enable/disable；
  SetCaret→set_cursor_rectangle+commit；SetSurroundingText（密码/未聚焦跳过）。

## 4. T4 VM 验收（sway headless，2026-12-17）

- 冒烟脚本 `ti3-smoke.sh`：sway headless 1280×1024 + 无 servicedir 私有总线
  + fcitx5(waylandim) + `input --host=wayland`；click→Ctrl+Space→nihao→space。
- 文本链路（PASS）：wg 日志
  `ti3: enter` → `ti3: enable` → 逐键
  `frame preedit="n"→"ni"→"ni h"→"ni ha"→"ni hao"` → space 帧
  `commit="你好"` + 后续 `preedit=""`；截图 tp-typing 内联 `ni hao`、
  tp-commit 字段 `你好` + “当前内容：你好”（两帧不同）。
- A/B（PASS）：`WG_IME_LEGACY=1` 时无任何 ti3 轨迹，回落 fcitx5 D-Bus
  （trace `UpdateFormattedPreedit` 逐键 + `CommitString [你好]`）。
- X11 双后端回归（PASS）：`fx-x11.sh` XT1–XT4 全 0（fcitx 组合/提交/引擎切换/
  daemon 重启 `你好kuzz你好`）；`fx-ibus.sh` XT1=0（IBus 逐键 consumed、
  preedit 年→你→你和→你哈→你好、CommitText 你好）。
- **候选窗定位（环境缺口，如实标注）**：sway 1.7–1.9 不转发
  text_input_rectangle——`sway/input/text_input.c` `relay_send_im_state`
  只有 `// TODO: pass intent, display popup size`；1.7/1.8/1.9 全树
  `send_text_input_rectangle` 0 命中，1.10 才实现。fcitx5 侧已创建
  `zwp_input_popup_surface_v2` 并 attach 候选缓冲（`WAYLAND_DEBUG=1` 见
  `get_input_popup_surface` + buffer commit），但无 rectangle → 面板不落位。
  这是合成器版本缺口，不是客户端协议错误；客户端 set_cursor_rectangle 的
  x/y/w/h 由单测按字节断言。
- **GNOME-Wayland 实测（用户授权切 GDM 一次，验证后已还原 Xorg/原配置）**：
  mutter 42 接纳客户端 text-input-v3（日志 `ti3: enter→enable→caret`、
  done 帧齐全），证明协议接线在 mutter 下有效；但该 VM 的 gnome-shell 42
  连不上 IBus（会话进程缺 `WAYLAND_DISPLAY`/`IBUS_ADDRESS`，
  `Unable to connect to ibus: 给定的地址为空`；尝试 environment.d 补环境、
  固定地址 IBus、linger 与系统级 daemon 均撞 shell 启动竞态：
  `没有那个文件或目录` / `连接被拒绝`），IBus 组合与候选弹层在本 VM
  无法出图。候选贴光标的最终像素证据留**真实 GNOME Wayland 机器**复验
  （mutter 源码 cursor_rectangle→clutter_input_focus_set_cursor_location
  已核）；测试机已还原 `WaylandEnable=false` 与 yanghy Xorg 会话。

## 5. T3/T5（完成）

- [x] 选择与回退：WG_IME_LEGACY A/B（见 §4）。
- [x] 台账（05 C17/Q13、08 §12、coverage-audit 第 210 轮、ime-platform-service R5）。
- [x] 探针 wayland-textinput3（交叉编译 wayland+input + 单测编译；verify PASS 26.9s）。
- [x] task verify（tree=0170fc48）→ 全量门禁 **PASS tree=53fac1eb**（241 步全
  PASS、audits=110/110 含暗色 15/15）→ task close CLOSED → close 后
  `check --tree=09df77f8` PASS（仅任务证据漂移）。
- 首轮门禁同 tree 唯一失败 `audit:menu`（键盘焦点 InfoBg 0.000，win32 壳、
  与 Wayland 改动无关）：单跑 4 连 failed=0 留证（menu-audit-1..4.log），
  零改动整轮重跑 PASS。
- [ ] 停点：用户真窗复验（GNOME-Wayland 候选定位在 VM 内因 gnome-shell↔IBus
  环境缺口无法出图，已如实记录，留真实 GNOME 机器复验）+ 提交授权
  （未授权不提交、不 push）。
