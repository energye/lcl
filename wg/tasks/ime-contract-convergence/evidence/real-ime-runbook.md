# 真实 IME 复测 Runbook（2026-12-04）

目的：在真实窗口、真实系统输入法（默认微软拼音 TSF）下复测组合/提交/失焦/粘贴。
驱动源码：`imescript_windows.go.txt`（进程内 SendInput，应用自持前台）；
`drive_external.ps1.txt` 为外部 PowerShell 版本（受前台锁/模式影响，备用）。

环境变量（临时诊断钩子，已从主线移除；复测时按源码重新接入）：
- `WG_IME_TARGET_POINT=<file>`：挂载后把首个 textarea 屏幕中心+HWND 写出
- `WG_IME_FOCUS=1`：应用自置前台并用合成点击聚焦文本框
- `WG_IME_SCRIPT=paste|blur|enterfirst`：进程内真实按键场景
- `WG_IME_MARK=<file>`：场景时间标记
- `WG_TEXTINPUT_TRACE=<file>`：TSF 轨迹（tsf_focus/app_edit/store_set/...）
- `WG_WGMSG_TRACE=<file>`：按键/IME 窗口消息轨迹
- `WG_TSF_FORCE_NATIVE=1`：TSF 转换隔间强制中文（模式确定性）

步骤：
1. 启动 `go run ./wg/examples/textarea`（带上述 env）。
2. 等待目标文件写出；场景自动执行；读取 mark 与两份轨迹。
3. 判定：
   - 卡死回归：Enter 后首字母出现后不再有 store_set/按键消息；
   - 正常：组合逐键 store_set（n→ni→nih…）、comp_end、后续组合继续；
   - 粘贴：组合期无 app_edit；失焦：tsf_blur 后新组合从已提交文本之后开始。
4. 其它输入法（五笔/仓颉/日语）：先在系统语言设置启用对应 TIP，再跑同一步骤；
   若需固定模式，用该输入法自带中英切换（不依赖 Shift 假设）。

注意：外部 PowerShell 驱动必须先校验前台为被测窗口再发键，否则立即中止，
避免把真实按键打进其它应用。
