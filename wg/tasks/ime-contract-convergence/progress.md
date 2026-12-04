# ime-contract-convergence 进度（2026-12-04，未提交）

按立项顺序逐项修复（真实输入法=微软拼音，默认 TSF；诊断钩子为环境变量
门控的临时件，提交前清理）：

- **P0-1 失焦结束组合**：`textinput.CommitCompositionIfAny`（可选能力读
  组合串，避免物化全文）；TSF/IMM `Blur` 先提交再清理。
  `TestCommitCompositionIfAny`。
- **P0-2 组合期外部编辑拒绝**：`TextEditor.imeOwned()` 单点收口——
  Paste/Cut/Undo/Redo/Truncate/应用侧 InsertText/DeleteBackward 在组合期
  且非平台编辑时拒绝；右键菜单剪切/粘贴同步禁用；平台编辑放行。
  `TestCompositionOwnsEditingCommands`。
- **P0-3 TSF 组合中布局通知**：`SetCaret` 组合期位置变化（≥1px）即推
  `OnLayoutChange`，候选/组合窗跟随滚动与自动滚屏。真实轨迹可见每次
  store_set 伴随 `tsf_layout_change`。
- **P0-4 WM_CHAR 代理对拼接**：Router 缓冲高代理、低代理拼成增补平面
  rune；孤立代理以 U+FFFD 落定；按键消息前清理。`TestWmCharSurrogatePairing`。
- **P0-5 TSF 提交字符抑制**：`textinput.SuppressQueue` + TSF Method 实现
  `CommitCharSuppressor`（compOnEnd 按提交结果布置，新按键 Clear）；
  `TestSuppressQueue`。
- **P1-6 组合期按键路由上移**：`CompositionState.Composing(winID)`（TSF/
  IMM 实现）+ `Service.Composing`；Binder 在组合中不向控件/快捷键派发
  按键；控件层组合门保留为防御副本。
- **P1-7 换行走字符管线**：`TextKeyHandler` 多行 Enter 不再插文本；
  `Normalizer.printable` 放行 CR/LF（Tab 仍丢弃）；编辑模型把 `\r`
  归一为 `\n`；audit Enter 注入补 WM_CHAR。`TestPrintableAllowsCRLF`、
  更新 `TestIMECompositionOwnsPlainKeys`（KeyDown+CHAR）。
- **P1-8 GetACPFromPoint**：`PointToACPProvider` 契约；Input/TextArea
  安装 客户区点→rune 映射；TSF ScreenToClient→DIP→映射，桩替换为真实换算。
  `TestAdapterPointToACP`、`TestEditorHitTestACPMap`、`TestInputHitTestACPMap`。
- **P2-13 通知重入防护**：store `notifyDepth` 跳过嵌套通知（选区类回调走
  平台编辑抑制不会触发）。
- **P2-14 测试补齐**：上述单测 + 既有编辑通知/组合所有权/抑制队列；
  `go test ./wg/host ./wg/input ./wg/textinput ./wg/widgets` 全绿。

真实输入法证据（本机微软拼音 / 默认 TSF，真实按键 SendInput）：
- 修复前（仅做 OnTextChange 前）：Enter 换行后首字母只到
  `comp_start + get_text_ext 0..1` 即停，后续 i/h/a/o 窗口消息都不到 → 卡死；
- 修复后：Enter 立即 `app_edit`；组合逐键 `n→ni→nih→候选提交→继续 o`
  正常；连续两次 Enter 后再输入正常推进；中文模式下 Enter 由输入法接管
  （不再本地换行，成熟语义）；英文直通 Enter 走字符管线换行（app_edit）。
- 组合期每次插入符变化均伴随 `tsf_layout_change`（P0-3 生效）。

待办：
- 组合中粘贴、组合中失焦提交的真实窗脚本验证（脚本 IME 模式切换受系统
  当前模式影响，需再做确定性控制）；
- 五笔/仓颉/日语 IME 的真实矩阵回归；
- 临时诊断件（WG_IME_TARGET_POINT/ WG_IME_FOCUS / WG_WGMSG_TRACE /
  消息轨迹代码）在提交前移除；文档与任务台账收尾；全量门禁按用户指令执行。

## 真实 IME 场景补充（同日晚，进程内 SendInput 驱动，微软拼音+FORCE_NATIVE）

- **组合中粘贴**：Ctrl+V 期间无任何 app_edit/store 变更（宿主组合门 +
  模型 imeOwned 双层拦截），IME 组合不受影响；随后空格提交、再输入
  新组合正常（`你哈为` → 提交 → `n→ni…`）。
- **组合中失焦**：点击框外触发 `tsf_blur`，预编辑文本落定（模型提交，
  无 TSF 回环通知）；重聚焦后新组合从已提交文本之后继续
  （`你哈o` + 新 `n/ni`），无残留、无卡死。
- **英文直通 Enter**：字符管线换行产生 `app_edit 0..0->1`（可打印
  CR/LF 修复后）；**中文模式 Enter** 由输入法接管、不本地换行（成熟语义）。
- 多 IME 矩阵（五笔/仓颉/日语）：本机语言列表只启用了默认拼音 TIP，
  其余已安装但未加入用户语言列表；需在系统语言设置启用后跑同一
  进程内驱动，暂列为环境阻塞。

## 低风险高价值补项（2026-12-04）

- **MaxLength 模型化**：`TextEditor.MaxLen`（0 不限）统一截断——插入/替换与
  IME 提交同口径；预编辑允许暂超、提交按剩余额度截断；TSF `replaceACP`
  提交后 ACP 终点取真实光标（不再按传入文本长度上报，避免缓存错位）；
  TextArea 移除 onLiteEdited 的事后截断。`TestMaxLenModel`。
- **GetStatus 只读**：`ReadOnlyState` 可选能力（适配器转发 `TextEditor.ReadOnly`），
  TSF `storeGetStatus` 上报 `TS_SD_READONLY`。`TestGetStatusReadOnly`。
- 真实矩阵补充：**用户实测微软五笔通过**；仓颉/日语未测（语言列表未启用，
  环境边界）。
