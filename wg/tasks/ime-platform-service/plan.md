# ime-platform-service · 计划（补档 2026-12-17）

> 状态：NEW（长期任务跨多轮）。本文件补上此前缺失的正式计划；已交付事实以
> `r0-evidence.md` / `r2-progress.md` / 已提交代码为准，未实现项如实列"未完成"。
> 单一参考基准：Chromium/Edge TSF 服务模型（线程级服务/窗口级会话/焦点级文档）。

## 1. 目标（不变，摘自 task.json requirements）

- **定位**：通用文本输入服务而非 widgets.Input 附属——任何具备编辑语义的
  渲染组件（表格单元格、树重命名、自绘编辑器、画布内编辑区、第三方控件）
  仅经公开接口接入；上层平台无感知。
- 公共契约在 `wg/textinput`（Client/Method/Service/Session/EditValue/InputType/
  组合样式/可选能力探测）；宿主解耦（后端不 import LCL；经不透明宿主接口接入）；
  IME 先行键路由（被消费键不进引擎键链）；组合期不产撤销点、提交才入栈；
  Client 坐标仅 DIP 上报、后端负责 DIP→像素与候选跟随。
- 首键停顿硬验收：按下→组合可见，不劣于成熟软件基线（R0 已定位=TSF 懒加载
  0.38–0.51s；解法=启动期预激活，wg 真窗首键 7–8ms 已达标持续回归）。

## 2. 已交付（多轮随主干提交）

| 项 | 内容 | 证据 |
|---|---|---|
| M1–M4 契约与服务 | `wg/textinput`：Service/Session/Client/fake Method；每 UI 线程一服务、每窗一会话、焦点切换只切文档；失焦取消组合；组合/提交/取消；光标矩形（DIP）→候选定位 | wg/textinput/、契约测试（headless fake） |
| Windows 后端 | TSF 主路径（platform/windows/tsf：ITextStoreACP 最小面/GetTextExt 屏幕坐标/AssociateFocus/组合 sink/预激活）+ IMM32 回退后端（imm/）；WG_TEXTINPUT 可强制 A/B | r2-progress.md、platform/windows/textinput_* |
| 宿主迁移 | Input/TextArea/TextEditor 全量走 textinput 会话；WM_IME_/Imm/GCS 旧桥删除（迁移期开关后收口） | 已提交组件轮 |
| 契约收敛轮 | OnTextChange/OnSelectionChange、宿主按键所有权、换行字符管线、失焦提交、提交双通道抑制、代理对、ACP 点、组合布局通知（ime-contract-convergence，已 CLOSED） | 04-UI-INTERACTION §B7、任务台账 |
| 首键性能 | 预激活 in-process 7–8ms；TSF 4.3–6.2ms（温热会话，forced native） | r0/r2 + 性能探针 |
| 真机验证规范 | 真实微软拼音 + 进程内驱动配方（TIP 模式定死 WG_TSF_FORCE_NATIVE、外部驱动校验前台） | docs/04 §B7.2、VM/真机配方 |
| Linux 后端（首期） | IBus D-Bus 客户端（platform/linux/ibus，purego libdbus-1；IME 先行裁决/preedit/commit；X11+Wayland 双壳共用；WG_NO_IBUS A/B） | 任务 linux-ime-ibus；docs/08 §10 |
| Linux 后端（R5 Wayland 原生） | `platform/wayland` 实现 zwp_text_input_v3 客户端（每窗一对象；enable/disable、preedit/commit、cursor_rectangle、surrounding/content_type；done 帧一次性应用+leave 回滚；`WG_IME_LEGACY=1` 回落 D-Bus）；候选定位改协议携带的 surface 局部光标矩形 | 任务 wayland-text-input-v3；docs/08 §12 |

## 3. 未完成 / 剩余里程碑（本轮补档时点，含待核标记）

- **R3 契约补全（Windows）**：display attributes（underline/style 逐区间）与
  surrounding text 可选能力——当前 Client 面按需探测，未实现文档化输出；
  多 TIP 矩阵（微软拼音以外：搜狗/QQ 拼音 SM 场景）与 Win7 IMM 深水回归
  矩阵（Win7 机器可用时段执行）。
- **R4 Linux 后端（已交付首期；2026-12-17 拆分）**：~~GTK 首期~~ →
  **IBus D-Bus 客户端**（独立任务 linux-ime-ibus 已交付）：wg 自有壳不是
  GTK 工具箱应用，按 Chromium/Qt 语义直连 IBus 私有总线（
  `platform/linux/ibus`，purego libdbus-1），X11 与 Wayland 壳共用；
  IME 先行裁决 + preedit/commit 同步排空。GTK GtkIMContext 仅当宿主是
  GTK 工具箱应用（如未来 GTK 嵌入）时才需要，暂无排期。
- **R5 Wayland text-input-v3 后端（已交付，2026-12-17 任务
  wayland-text-input-v3）**：`platform/wayland` 绑定
  zwp_text_input_manager_v3（协议面 get_text_input(每窗一对象)、同帧
  commit、done 帧语义、cursor_rectangle）；合成器侧输入法（sway+fcitx5
  waylandim / GNOME mutter+IBus）负责组合与候选面板；应用不再
  ProcessKeyEvent。`WG_IME_LEGACY=1` 回退现有 D-Bus 后端（A/B）。
  **环境边界**：sway 1.7–1.9 未实现 text_input_rectangle 转发（1.10 起），
  候选面板落位需真 GNOME Wayland（用户停点复验）；协议/帧语义由 VM
  单测与 sway 冒烟覆盖。
- **R6 macOS / iOS / Android 后端**：NSTextInputClient / UITextInput /
  InputConnection（各平台壳体先行后接入；purego 可行性见 backend-split P3
  spike）；本机无真机能力范围内以 headless 契约测试兜底并标注。
- **R7 自绘编辑器样板收口**：canvas-editor 样板"占位组合不落客户端、重建期
  焦点去抖"两项健壮性（r2-progress 遗留）复核并纳入单测+审计。
- **R8 激活/首显响应**：与 project-wg-window-activation 同题——首显冷启动
  0.45–0.5s 定位优化（等待用户精确复现在案，复现后纳入本任务硬验收）。

## 4. 验收口径

- headless fake Method：输入法单测/审计不依赖真实 IME；既有 input/ime 相关
  审计 failed=0 不回退；自绘编辑器样板纳入单测+审计。
- 真机：真实微软拼音（forced native、外部驱动先校验前台）；首键按下→组合
  可见延迟不劣于基线；Windows 之外可用平台真机冒烟、记录到本任务 progress。
- 跨平台交叉编译全绿（windows/linux/darwin/android/ios 四目标 + android/ios
  按当前构图口径）。
- 每轮收口走 wg-gate 全量门禁（110 窗 + 暗色 15 + §6A，Windows 口径），
  探针覆盖改动路径。

## 5. 边界与非目标

- 不做系统输入法本身（不实现 TIP/候选引擎）；只做 embedder 侧接入。
- 不引入 cgo；平台调用仅 platform/**（C17）。
- IME 与壳的分界：壳负责焦点窗口/事件泵/坐标来源；文本输入协议语义在
  Method/Session。
