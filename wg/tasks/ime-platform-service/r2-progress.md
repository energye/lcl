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

## 2026-12-03 补充（模式确定 + 首键延迟达标）

- 转换模式隔间在**上下文与线程管理器同时设置**后稳定生效：`WG_TSF_FORCE_NATIVE=1`
  三试次 `ctx/tm` 各步 hr=0，ime 示例 3/3 完整组合
  （`comp_start → set "a" → set "工" → comp_end "工"`）。
- 首键→组合可见（ime 示例，forced native，会话温热）：**4.3 / 5.3 / 4.9ms**；
  按键被 TSF 消费（无 WM_KEYDOWN/WM_CHAR）。
- canvas-editor 样板：点击命中编辑器后出现 TIP 的**布局占位空格**（comp " " → 清除），
  且有焦点 churn（rebuild 期 Focus/Blur 反复）；其中一进程组合成功（'a' 约 +6ms），
  另一进程首键被占位组合吞掉。样板接入需处理：占位组合不落客户端、重建期焦点去抖。
- 结论：TSF 组合主链路与首键延迟已达标；剩余是**样板接入的焦点/占位健壮性**、
  候选窗数值验证、密码/多窗口与默认切换。

## 2026-12-03 补充（候选定位 + 默认切换）

- GetTextExt 数值核对：组合期返回 `83,376–85,393`（光标 client 像素），提交“工”后
  变 `90,376–92,393`；与 Input 节点（72,369–492,401）内光标位置一致。候选面板本身
  位于 TextInputHost 的全屏 CoreWindow 内，无法用顶层窗口矩形单独核对（截图不可用）。
- TSF 下审计：ime/input/canvas-editor 均 `failed=0`（input 首跑一次 exit 2、复跑
  failed=0，判为审计 flake，需全量门禁轮复核）。
- **默认后端已切到 TSF**：`WG_TEXTINPUT=imm` 回退 IMM32，`legacy` 回退旧桥。
  默认路径 + `WG_TSF_FORCE_NATIVE=1` 真窗两试次 `comp_start→set "a"→set "工"→comp_end "工"`。
- 未收口：canvas-editor 样板的占位组合/焦点 churn 健壮性；密码与多窗口真窗验收；
  全量门禁（wg-gate run）待提交轮执行。

## 2026-12-03 多窗口实测（共享服务成立，焦点时序待修）

- 给 `examples/multi-window` 主窗/交互副窗各加了一个 Input，并在真实窗启动前调用
  `textinput.Prewarm`；harness `multi` 扩展 `click:x:y` 与动态按标题查找窗口。
- 结果：进程内**只有 1 次 `tsf_start`**（线程级共享服务成立），启动即有 2 个
  `tsf_attach`（主窗 + 动画副窗各一个 Session）。
- 问题：主窗输入框的 `tsf_focus` 出现在首键注入之后约 2ms，随后 `tsf_blur`；
  点击坐标经 headless 探针核对（输入框 0,443–420,475 / 开窗按钮 0,489–198,521）无误。
  开窗按钮点击未创建副窗（`focus:交互副窗 not-found`）。
  判断：多窗示例的指针/焦点处理与该页的 rebuild 时序有问题（点击事件到聚焦延迟
  ~380ms、FocusIn 后紧接 FocusOut），非 TSF 后端本身。
- 下一步：给引擎焦点链加临时追踪（FocusIn/Out 来源、指针事件时间），定位非 doc.Page
  页面上的点击→聚焦延迟与 blur；然后重跑多窗脚本（两窗输入、跨窗焦点切换）。

## 2026-12-03 焦点语义修复 + 多窗/密码验收通过

- **引擎修复（基座语义）**：控件重建换新场景节点时用 `Dispatcher.ReplaceFocus`
  静默更新投递目标——重建不是焦点变化，不发 FocusOut/FocusIn。此前
  `controlBase.bind` 用 `SetFocus(newNode)` 导致每次重建都 FocusOut→FocusIn，
  切断了 TSF 组合/模式（自建页面点击后 7ms 抖动、按键被占位组合吞掉）。
  新增单测 `TestReplaceFocusDoesNotEmitEvents`；canvas-editor 样板同步改用。
- **多窗口验收通过**（multi-window 示例 + 主/副窗输入框）：进程内 1 次
  `tsf_start`、3 个 `tsf_attach`（主窗/动画副窗/动态交互副窗）；主窗组合
  "a"→"工"，跨窗 `tsf_blur` 后副窗组合 "b"→"了"；两窗串行组合无残留。
  注意：示例所有窗口 PoScreenCenter 会叠窗，测试点击需避开叠区（主窗输入框
  改点 x=100）。
- **密码验收通过**：canvas-editor 增加密码编辑器（InputPassword + • 掩码，
  新增 spec 段"密码输入：IME 禁用直通"）。真窗实测 `tsf_focus sensitive=true`、
  不聚焦文档、无组合，按键 +3ms 直通（WM_KEYDOWN 65/CHAR 97）。
- 审计（默认 TSF）：canvas-editor（pages=2）failed=0、ime failed=0、input failed=0。
- harness 增加外部按键污染标记（非注入键 → trial.externalKeys），用户真实键盘
  输入不再污染判定（本轮 extKeys=0）。
- 未收口：全量机械门禁（wg-gate run）与提交；冷态首键 A/B 仍待自然重登录。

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
