# ime-platform-service · R2 进度（2026-12-02，未提交）

## 已落地

- `wg/textinput/tsf`：Go 版 TSF 后端（Windows）
  - COM 基建：Go 对象首字段 vtable + `syscall.NewCallback` 方法表（29 项 ITextStoreACP）；
  - 线程级 `Method`（Service 池保证每 UI 线程一个）：`ITfThreadMgr` CoCreate+Activate、
    键盘打开隔间、线程级销毁；
  - 每窗口 `binding`：DocumentMgr+Context+TextStore、组合 sink（ITfSource 建议失败时
    由 store 的 QI 兜底）、`AssociateFocus/SetFocus` 跟焦点；
  - 最小 `ITextStoreACP`：GetText/SetText/InsertTextAtSelection/GetSelection/
    SetSelection/GetTextExt（DIP→px）/GetScreenExt/GetWnd/锁与 sink 通知；
  - 组合语义：`OnStartComposition` 置组合态，TIP 写入映射 `SetComposingRegion`，
    `OnEndComposition` 提交；无关字符补发抑制不适用（TSF 不合成 WM_CHAR）。
- 宿主：`WG_TEXTINPUT=tsf` 选用 TSF；默认仍是 IMM（`legacy` 回退旧桥）。
- C17 规则登记 `textinput/tsf`；非 Windows 空桩。

## 关键结论（本轮实测）

1. **`ITfThreadMgr::AssociateFocus` 的 `ppdimPrev` 不能传 NULL**：传非空指针后
   E_INVALIDARG 消失、返回 S_OK。这是 R0 C++ 原型里一直失败的根因。
2. 组合 sink 在 CreateContext 期间由框架 QI store；必须在 CreateContext **之前**
   把 sink 挂到 store（否则 QI 落空，后续 ITfSource AdviseSink 返回 0x80040202）。
3. 真窗验证（WG_TEXTINPUT=tsf，微软拼音中文模式、会话温热）：
   `comp_start → store_set "a"(文本 a) → store_set "工"(文本 工) → comp_end "工"`；
   首键→组合可见 **3.6 / 5.1ms**（两次试次）；英文直通模式首键到达 2.7–3.2ms。
4. **IME 中/英模式是进程/上下文变量**：英文模式下按键直通（WM_KEYDOWN+WM_CHAR，无组合）；
   Shift 轻按可切中文（TIP 处理）。测试脚本必须先确定模式，否则结果不可比。
5. 中文首组合若发生在 TIP 未初始化的文档上，仍可能付 ~150–200ms 懒加载
   （C++ 原型启动即聚焦文档时 19.3ms）。**启动期"预热聚焦"尚未稳定落地**：
   曾试 Attach 即聚焦（无 Client）与占位 Client，均因英文模式混淆未定论；
   占位 Client 会在无编辑焦点时吞键，已撤回。

## 2026-12-02 补充（R2b 续）

- Input 节点实测矩形（headless 1080x1100）：(72,369.4)-(492,401.4)，harness 点击
  (220,380) 在框内——"点击未命中输入框"不是坐标问题，剩余 flake 来自焦点时序与
  IME 中/英模式。
- 发现 `GUID_COMPARTMENT_KEYBOARD_INPUTMODE_CONVERSION = {CCF05DD8-4A87-11D7-A6E2-00065B84435C}`
  （TF_CONVERSIONMODE_NATIVE=1）；已加 env 门控 `WG_TSF_FORCE_NATIVE=1` 在 Focus 时设置
  上下文隔间。实测：部分进程生效（组合正常），部分进程仍直通——该隔间对微软拼音
  的生效时机/对象（上下文 vs 线程管理器）尚需确认。
- Shift 轻按在同一进程内可靠切中文（g11 两试次 combo 3.6/5.1ms）；跨进程模式不持久
  （每进程默认英文直通）。
- 结论：TSF 组合链路本身稳定；阻塞项是"进程起始中文模式 + TIP 预热"的确定性。
  下一步优先：① 在真实窗体显示后、首键前做"占位 Client 临时聚焦 + 定时失焦"预热
  （用 WM_TIMER，经 Binder 转发）；② 用同进程 Shift 作为测试前置，分离模式变量；
  ③ 确认 conversion 隔间在 TSF 的生效路径（必要时改线程管理器对象）。

## 下一步实验（按序）

1. 模式确定：测试前用 Shift 把 IME 切到中文并验证（可通过连续两进程：进程 A shift，
   进程 B "a,space" 应为组合）；之后所有延迟对比都在中文模式。
2. 启动预热：在窗口显示后、用户首键前，用**占位 Client + 临时聚焦**让 TIP 初始化，
   随后 `SetFocus(NULL)`（无编辑焦点时不吞键）；编辑控件聚焦时再 `SetFocus(doc)`。
   度量：新进程首键（不先按 Shift）→ 组合可见应 ≤ 20–30ms。
3. 候选定位：GetTextExt 使用 Client 光标矩形（已验证调用面）；真机观察候选窗跟随。
4. 密码：`Focus(Sensitive)` 不聚焦文档；验证按键直通与无组合。
5. 多窗口：两个 LCL 窗体共享线程 Service；窗口间焦点切换（AssociateFocus 已修复）。
6. A/B：tsf vs imm 的首键/组合/提交对比；审计 failed=0 后把默认切到 tsf。

## 复现

```bash
go build -overlay=.shots/r0/overlay/overlay-trace.json -o .shots/r0/bin/wg-ime-tsf.exe ./wg/examples/ime
WG_TEXTINPUT=tsf WG_TEXTINPUT_TRACE=results/tsf.log \
  .shots/r0/bin/harness.exe run -app tsf -exe .shots/r0/bin/wg-ime-tsf.exe \
  -title "wg 功能窗" -trials 2 -keys "shift,a,space" -keyGap 300 \
  -settle 1500 -wait 1500 -click "220,380" -traceEnv WG_R0_TRACE -out results/tsf.json
```

注意：F1 连发（非注入、flags=0）是环境噪声（间歇出现，IMM 对照也被污染）；
出现时先复跑，别把队列延迟算进引擎。
