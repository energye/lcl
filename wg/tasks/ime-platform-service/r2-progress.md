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

## 2026-12-03 R6 收敛（删旧桥 + Input 迁移新契约 + headless fake）

- **删除旧 IME 平台层**：`host.IMEBridge/windowsIME`（`ime*.go` 5 文件）、
  `Container.IME()`、`ui.BuildContext.SetTextEditor`、`input.TextInputConnection`/
  `TextEditor.conn`、`WG_TEXTINPUT=legacy` 回退；`WG_TEXTINPUT` 仅剩 `imm` 一个回退值。
- **控件迁移**：`widgets.Input`/`InputNumber` 改走 `BuildContext.TextInput.Focus/Blur`；
  新增 `Input.Password`（→`InputPassword`）与 `inputType()`（Multiline→`InputMultiline`）。
- **headless**：`Container.FakeIME()`（`textinput.FakeMethod` 服务）；`diag/formtest/
  inputtest/keyselftest`、`contracts/assert_m3` 自检全部从旧桥迁到 fake 服务。
- **契约补充**：`textinput.UTF16Len/UTF16CursorToRune`（UTF-16↔rune 换算下沉）。
- **验证**：
  - 四窗真窗审计（TSF 默认）：ime/input/canvas-editor/multi-window 全部 failed=0；
  - 真窗 TSF 干净试次（extKeys=0）：点击输入框 → `tsf_focus → comp_start →
    store_set "a" → store_set "工" → comp_end "工"`；
  - `wg-diag -inputtest` 22/22、`-keyselftest` 14/14、`-formtest` 7/7；
  - 跨平台：linux/amd64、darwin/arm64 `go build ./wg/...` 通过（bind_other 旧桩已清）。
- 未收口：全量机械门禁与提交；冷态首键 A/B 仍待自然重登录。

## 2026-12-03 用户虚拟机实测（Win7/Win10）：候选定位与缺字

用户报告（Win10 + Win7 双机实测，截图见对话）：① 候选框位置不对——Win10 输入时
左右跳，Win7 完全跑到屏幕底部；② Win7 上大量常用汉字不显示（同一字符标题可见、
正文空白）。

- **候选左右跳（Win10）根因**：TSF 候选窗位置来自 `GetTextExt`，光标矩形此前只在
  帧尾 `renderFrame` 后 `syncIMECaret`；TIP 每键写完组合**立即**查询，拿到上一帧
  旧光标 → 候选先落旧位、帧后再跳新位。修复：`setIMECaretAnchor`（编辑同步回调）
  里立即映射并推送（`syncIMECaretLocked`，TryLock 避开帧内 Build）；`imeCaretLast`
  只在会话存在时记录（顺带修掉"会话晚于锚点建立丢首次定位"）。真窗 trace
  （`WG_TEXTINPUT_TRACE`，n/i/h/a/o）：每个 `store_set` 同微秒内
  `get_text_ext_rect` 即新光标，x 单调 83→91→95→103→111→119。
- **候选落屏幕底部（Win7）根因**：Win7 中文 IME 以 IMM32 为主，TSF 文档拿不到其
  组合，`WM_IME_*` 无人调 `ImmSetCompositionWindow/ImmSetCandidateWindow`，候选窗
  落 IME 默认位置（屏幕底部）。修复：`newPlatformTextInput` 按
  `host.AtLeastWindows10()`（RtlGetVersion，root 包不允许 unsafe）选择——6.x 默认
  IMM32（canvas_ime 同语义摆位），10+ 保持 TSF；新增 `failoverMethod`：TSF
  Start/Attach 失败自动整体切 IMM32。`WG_TEXTINPUT=imm|tsf` 强制不变。
- **Win7 缺字根因**：`IDWriteGlyphRunAnalysis::GetAlphaTextureBounds` 会**按字形**
  返回空 bounds（Skia `SkScalerContext_win_dw.cpp` 注释记录含 `0x80000000` 哨兵；
  Win7 DWrite 1.1 触发、Win10 DWrite 3.x 未触发），空掩版被当空字形缓存 → 永空白。
  修复：Skia 同构三级回退——ClearType 3x1 → ALIASED_1x1（灰度）→ 轮廓回退
  （`GetGlyphRunOutline` + 引擎覆盖率光栅）。`MaskProvider.GlyphMask` 增 `lcd`；
  painter 灰度掩版走单通道混合。实现注记：`IDWriteFontFace` vtable 含
  `IsSymbolFont`（GetGlyphRunOutline=14、GetGlyphIndices=11）；
  `D2D1_BEZIER_SEGMENT` 为 3 点 24 字节；GetGlyphRunOutline 本进程首次调用可能
  S_OK 但无回调（惰性准备），空结果重试。
- **诊断**：`wg-diag -textprobe "<串>"` 逐字形打印物理字体/GID/C-A-O 三级可达性
  （Win7 VM 现场复核入口）。Win10 样例 20 字全 ClearType 可达。
- 验证：`TestOutlineFallback` 10/10；四窗审计 failed=0（含 `WG_TEXTINPUT=imm`
  强制）；全量门禁见收口轮。

## 2026-12-03 用户二次实测：Win7 死锁 + 候选不跟随

- **Win7 崩溃（all goroutines asleep）**：IMM 组合回调（WM_IME_COMPOSITION）里
  `binding.mu` 已持有 → Client.SetComposingRegion 同步编辑 → 控件刷新 →
  会话同步推送 `SetCaret` → 重入同一把锁（Go 互斥量非重入）自死锁；帧 goroutine
  又在等容器锁，运行时报全局死锁。修复：绑定锁只护"组合/补发"状态，**绝不跨
  Client 调用持锁**；`SetCaret/reposition` 只写 UI 线程字段、天然可重入。
  回归用例 `TestSetCaretReentrantDuringComposition`（组合/提交回调内重入
  SetCaret，3s 超时守门）。
- **候选窗位置与跨屏**：IMM 候选窗原用 `y+20` 固定偏移；改为光标矩形下沿 +2px，
  并以 `CFS_EXCLUDE` 排除光标行。`WM_MOVE/WM_SIZE/WM_DPICHANGED` 转发到
  文本服务：IMM 强制重摆组合/候选窗；TSF 经
  `ITextStoreACPSink::OnLayoutChange(TS_LC_CHANGE, vcView)` 通知 TIP 重新
  查询 `GetTextExt`——窗口拖到其它显示器/DPI 缩放后候选窗跟随。
- 探针：新增 `ime-backend-select`（covers `wg/host/winver_*.go`、
  `wg/container_textinput_windows.go`）+ `TestAtLeastWindows10`。
- **审计注入线程亲和（根因修复）**：`--audit` 在后台 goroutine 注入合成事件，
  分发会触达 TSF 文本服务/`ImmSet*`（UI 线程亲和的 COM/Win32）——跨线程裸调
  在真窗 audit 偶发 0xc000041d/0xc0000005（栈：audit.injectDown → Focus →
  tsf.setOpen → comCall）。修复：`Container.PushEvent` 判断线程归属，非 UI
  线程经新增 `Binder.InvokeSync`（私有消息 `wmRequestInvoke`，同步等待）搬回
  UI 线程再分发；窗口不可投递时内联兜底。input 审计连跑 8 次全绿
  （含真实输入干扰轮次）。

## 2026-12-03 用户三测：候选框位置随机错位（TSF GetTextExt 坐标空间）

- 现象（`go run ./examples/input`，Win10）：候选框不在光标正下方——有的页在
  文本框上方，有的在屏幕左侧；重构前（旧 IMEBridge=IMM 直传）位置正确。
- 根因：`ITextStoreACP::GetTextExt` 的 prc 契约是**屏幕坐标**
  （"bounding box, in screen coordinates"）。R2 起我们返回客户区像素，TIP
  把它当屏幕坐标 → 候选窗偏移一个窗口原点，并被 `GetScreenExt`（真屏幕
  矩形）当作越界裁剪贴边 → "文本框上方/屏幕左边"的随机位置。R2 的
  83,376–85,393 数值是客户区口径，当时据此判定"正确"是错误结论（已收回）。
- 修复：`storeGetTextExt` 返回 `ClientToScreen` 换算后的屏幕矩形（trace 增加
  origin 字段）；IMM 路径不变（ImmSet* 直接吃客户区坐标，canvas_ime 已验证）。
- 回归：真窗 trace 校验 rect=client+origin；候选实际位置待用户复测确认。

## 2026-12-03 用户四测（Win10 通过；Win7 双份上屏 + 字体混排）

- **Win7 "nihao"→"你好你好"**：IMM 上屏语义与基线不符。canvas_ime（Win7 验证
  过的方案）从不用 `GCS_RESULTSTR` 插入文本——上屏只走系统补发的 `WM_CHAR`
  流。我们此前"提交结果串 + 抑制补发 WM_CHAR"在 Win7 原生 IME 上会出现提交
  与补发并存（时序/END 差异），于是双份。修复：结果串只观测并撤预编辑；
  结果与组合串同帧到达时跳过 COMPSTR；`end` 仅负责取消路径。单测改为参考
  流程（重复结果串不产生文本）；CUAS 真窗 trace：`result "你哈"` 后下段组合
  从 `"你哈o"` 续起（证明 WM_CHAR 已入模型、无抑制参与）。
- **Win7 字体样式混杂**：Win7 中文系统 SPI 族名为本地化写法（如"微软雅黑"）
  或没有 UI 变体，`Microsoft YaHei UI` 解析失败 → 拉丁用 Segoe UI、CJK 逐字
  回退到其它字体，一行混排。修复：`text` 默认回退链在 Segoe 前加入
  `Microsoft YaHei` / `微软雅黑` 别名，保证命中雅黑本体（自带拉丁字形）。

## 2026-12-03 收尾轮：IMM 密码禁用 + 冷态 A/B 配方 + 任务台账

- **IMM 密码禁用（契约修复）**：`imm.binding.Focus` 对 `InputPassword`
  调 `ImmAssociateContext(hwnd, 0)` 摘除输入法上下文，记录旧 HIMC；
  切回普通类型/`Blur`/`Detach` 用旧句柄还原（`imeOff/savedHimc`）。
  此前只忽略组合串——Win7 原生 IME 仍会吞键并以中文上屏。回归用例
  `TestSensitiveDisablesIME`（摘除一次、重复聚焦不重复、失焦还原）；
  canvas-editor 密码段审计（TSF 与 `WG_TEXTINPUT=imm`）failed=0。
- **冷态首键 A/B 配方（数据 BLOCKED-ON-SESSION）**：launcher 与
  multi-window 新增 `WG_NO_PREWARM=1` 关闭启动期预激活（同二进制 A/B）。
  步骤：① 全新登录会话（一次 ActivateProfile 会预热整个会话，重启本机被
  用户排除）；② 构建一次二进制；③ fresh logon 后**第一个**试次设
  `WG_NO_PREWARM=1` 跑 `harness run -keys "n,i,h,a,o"`（冷态基线，预期
  首键 0.39–0.51s）；④ 正常试次（默认预激活，预期 4–8ms）；⑤ 记录
  `WG_TEXTINPUT_TRACE` 的首个 `store_set`/`get_text_ext` 时间戳。
  当前会话已被预热，冷态数据不可得——状态阻塞于环境，不阻塞功能。
- **任务台账（形式闭环）**：新建反馈任务 `ime-win7-win10-fixes`
  （human-feedback，SPEC_RED），regression 状态 PASS（修复摘要入
  actual），探针注册 `ime-contracts`（`go test ./wg/textinput/...`）并
  关联 `text-cache`、`ime-backend-select`，`task verify` 见 probe-report。
  `close` 需当前 staged 树门禁 PASS（按命令纪律等授权后执行）。
- 遗留：多行文本/范围选择并入 TextArea 虚拟化项目（见 04 §B7.4 第 7 项
  与 05 Q12）。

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
