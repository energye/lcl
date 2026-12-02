# ime-platform-service · R0 证据与决策（2026-12-02）

任务：`wg/tasks/ime-platform-service`（状态 NEW，本轮为 R0 决策/根因门）。
本文件是 04-UI §B7.2 / coverage-audit 第一百六十七轮的原始证据摘要。
实验工件（harness/winbare/TSF 原型/overlay）在 `lcl/.shots/r0/`（未跟踪，可重建）。

## 1. 结论

1. **首键停顿可解**：根因是 CUAS 在目标进程/UI 线程内**懒加载微软拼音 TSF 文本服务**
   （模块装载 + 签名校验 + TIP 初始化），同步阻塞 0.38–0.51s。
2. **解法已验证**：启动期 `ITfThreadMgr.Activate + ActivateProfile`
   把初始化前移——TSF 文档模式首键组合 15.8–22.3ms；仅预激活保留 CUAS 首键
   `WM_KEYDOWN` 7–11ms；wg 真窗（overlay 预激活）首键 7–8ms（冷态基线 419–513ms）。
3. **时机契约**（实测）：TSF 文档模式在窗口**显示后、首键前**初始化可用
   （aftershow）；窗口创建中（WM_ACTIVATE 内）或“已建未显”初始化会导致输入法失效；
   “仅预激活不建文档”的 CUAS 保活必须在**首窗创建前**执行。
4. **路由语义**：TSF 聚焦时被输入法消费的键不再到达窗口过程，未消费键
   （F12 等）照常到达——符合“输入法先行、未消费进引擎”。
5. **平台化决策**：Windows = TSF 主路径（Chromium/Edge TSFBridge 模型）+
   IMM32 回退；启动/焦点期预初始化纳入硬验收（口径：按下→组合可见）。

## 2. 冷态基线（真机，Windows 10 19045，微软拼音 HKL 0x08040804）

方法：harness 全局 `WH_KEYBOARD_LL` 钩子 + `SendInput` 注键 + 目标进程内
`GetMessageTime`/WndProc 时间戳（同一墙钟）；CPU 用 `GetProcessTimes` 4ms 采样；
模块用 Toolhelp 快照差分。每试次新进程。

| 目标 | 首键到达窗口 | 目标 CPU（同窗） | 首键时进程内新载 |
|---|---|---|---|
| 纯 Win32（winbare） | 387.8–415.8ms（多试次） | 390–422ms | ManualNewWord、StatisticsModule、CRYPT32/CRYPTSP/MSASN1、Wintrust、cryptnet、gpapi、imagehlp、profapi、rsaenh |
| wg IME 示例 | 419 / 425 / 513ms | 406 / 438 / 562ms | 同上 11 个 |
| 记事本 | 首字上屏 80–92ms | — | 仅 StatisticsModule（ManualNewWord 已预载） |
| 写字板 | 首字上屏 381–434ms | — | — |
| 同进程第二窗首键 | 1.7ms | — | — |
| 同进程回焦首键 | 1.1–2.3ms | — | — |

关键旁证：钩子 `KBDLLHOOKSTRUCT.time` 与目标 `GetMessageTime()` 均等于注入 tick
→ 消息按生成时刻入队，延迟在目标线程取队列/分发前，且是**进程内 CPU**。

## 3. TSF 最小原型（MinGW C++，.shots/r0/tsfproto）

实现：ThreadMgr/DocumentMgr/Context + 最小 ITextStoreACP + store 兼任
ITfContextOwnerCompositionSink + GUID_COMPARTMENT_KEYBOARD_OPENCLOSE=TRUE。

| 模式 | 首键 | 组合可见 | 备注 |
|---|---|---|---|
| 仅 Activate（无文档） | 388–423ms | — | TIP 不加载 |
| Activate+文档+OpenClose（无 Profile 激活） | WM_KEYDOWN 被吞 | comp_start +383ms | 首键仍载 TIP |
| **+ ActivateProfile（startup）** | — | **15.8–22.3ms**（首帧 18–26ms） | 3 连测稳定；首键无 IME DLL 进程内装载 |
| 仅预激活（无文档，CUAS 保留） | **7.3–11.2ms** | ime_start 8–11ms；WM_IME_COMPOSITION ~101–128ms | WM_IME_* 路径不变 |
| firstkey（首键才初始化） | 387–445ms | — | 太晚 |
| 窗口显示后激活（aftershow） | — | 正常 | 组合提交“工” |
| 已建未显时激活（hidden） | 普通键 | 无组合 | 失效 |
| 显示后 Activate 但无文档 | 普通键 | 无组合 | 失效 |

附加：`ITfThreadMgr::Activate` 冷态 195–222ms / 温态 3–7ms；
`ActivateProfile` 0.5–16ms。

## 4. wg 真窗（overlay，无工作区改动）

在 launcher 包 `init()`（任何 LCL 窗口创建前）执行 Activate+ActivateProfile：

| 状态 | 首键 WM_KEYDOWN | 首键组合 | 提交 |
|---|---|---|---|
| 冷态基线 | 419 / 425 / 513ms | ~+100ms（CUAS） | '工' |
| 温态对照（不预激活） | 7.3–10.4ms | ~+100–140ms | '工' |
| 温态预激活 | **7.0–8.0ms** | +102–120ms | '工' |

预激活耗时（温态）~25ms。**注意**：首次 ActivateProfile 后本登录会话内所有新进程
首键变快（~9ms、不再进程内载 IME DLL），无法在会话内还原冷态；
冷态同二进制 A/B 需新登录会话（用户已排除重启，留待自然重登录补测，不阻塞决策）。

## 5. 对 R1/R2 的约束

- 公共契约放 `wg/textinput`，不 import LCL/场景树/平台符号；宿主经不透明接口接入。
- 预初始化属于 Method/宿主启动链：Windows 调 Activate+ActivateProfile；
  仅预激活（CUAS 保活）需宿主 pre-first-window 钩子；TSF 文档模式在首窗显示后接入。
- 销毁按平台契约：Unadvise→Pop(TF_POPF_ALL)→Release→Deactivate。
- 密码框禁用 IME；组合不入撤销栈、提交入栈；坐标只上报 DIP。
- 门禁：headless fake Method 驱动单测/审计；真窗审计 failed=0 不回退。

## 6. 复现（工件在 .shots/r0，未跟踪）

- `bin/harness.exe`：注键/钩子/CPU/模块/文本轮询；`run|multi|diag` 子命令。
- `bin/winbare.exe`：纯 Win32 对照窗。
- `bin/tsfproto.exe`：TSF 最小原型（`--at=startup|firstfocus|firstkey|aftershow|hidden`、
  `--prewarm`、`--tsf=off`、`--log=`）。
- overlay：`overlay/overlay.json` 注入 host/container 追踪与 launcher 预激活；
  构建 `go build -overlay=.shots/r0/overlay/overlay.json -o .shots/r0/bin/wg-ime-pw.exe ./wg/examples/ime`。
