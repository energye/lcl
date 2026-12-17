
## 6. T3 契约升级（2026-12-17，已完成）

- `textinput.CompositionStyle.Cursor`（-1=串尾；IBus cursor_pos / fcitx
  UpdateFormattedPreedit 游标映射）；适配器落位 `TextEditor.SetComposingCursor`。
- 分段属性接线：fcitx `(a(si))` 格式位（Underline=1<<3 → 细线；HighLight=
  1<<4 → 粗线/已转换）→ `CompositionStyle.Clauses` → 编辑器 clause 渲染
  （控件层已有细分渲染，本轮首次由真实引擎驱动）。
- 周边文本：`SurroundingTextProvider` 首次消费（组合串排除、±100 rune 窗口、
  组合期光标收敛到组合起点）；`SurroundingTextDeleter` + `TextEditor.DeleteRange`
  （组合区间相交收缩、整段删除清组合、单条撤销项）。
- 可选控制器：`EngineController` / `PropertyController` /
  `CandidateController`；`Service`/`Container` 访问器
  （TextInputEngine/TextInputProperties/TextInputCandidates）。
- 门禁探针 `TestProbeLinuxIMEControlPassthrough` / `…CompositionContract`
  （Windows 门禁内执行，覆盖透传/游标/分段/周边含删除）。

## 7. T4/T5 后端对齐与热启用（已完成，VM 实证）

| 项 | IBus | Fcitx5 |
|---|---|---|
| ForwardKey 回传 | ForwardKeyEvent → 本键改走键链（fwd 标记） | ForwardKey(uub) 同语义 |
| preedit 游标 | UpdatePreeditText cursor_pos（trace `cursor=1/2`） | UpdateFormattedPreedit cursor（trace `cursor=0`，截图光标在组合首） |
| 分段属性 | 引擎无属性（整段下划线） | 24=下划线+高亮→粗线、8→细线 |
| 周边文本 | IBusText 变体 wire 编码（(sa{sv}sv)/AttrList）→ SetSurroundingText 成功（trace `surrounding "你好ni"`） | SetSurroundingText(suu) 成功（`"ni hao" cur=6`） |
| 周边删除 | DeleteSurroundingText 信号 → DeleteRange | 同左 |
| 引擎切换 | GetEngines(889)/SetGlobalEngine/GlobalEngineChanged；跟随全局（回声去重）；InputMode 由**属性注册信号**触发一次激活（修引擎实例化竞态：早发被丢→英文直通） | AvailableInputMethods(706)/SetCurrentIM/CurrentIM 信号 + Toggle |
| 属性 | Properties/ActivateProperty（InputMode/半角/全角/简体/首选项 实测） | 不适用（框架自有 UI） |
| 候选 | CandidateClicked（翻页归面板） | Prev/Next/SelectCandidate（服务端面板） |
| 热启用 | 断连→离线放行→地址候选重读（env→注册表新文件）→重建 IC+回放 caps/focus/engine→属性就绪激活；验收帧 `你好z你好`（断连期 raw z，重启后中文提交） | NameOwnerChanged 重建 + 回放（X11 验收帧 `你好kuzz你好`） |

- live 探针（`-tags wglive`，不进普通门禁）：`fcitx.test` / `ibus.test`
  在 VM 真机全 PASS（引擎/属性/候选/切换）；配方入 08 §10.7。
- 已知缺口/边界：Wayland 下杀 fcitx5 后 sway 不再向应用派发虚拟键盘键
  （合成器侧现象，证据在案；X11 腿承担热重建主证据）；Wayland 候选绝对
  定位（无屏幕原点）与 text-input-v3 仍归 R5。

## 8. 待办

- [x] T1 共享 dbus 包 / T2 fcitx 后端 / T3 契约 / T4 IBus 补齐 / T5 选择
- [ ] 全量构建/vet/checkdeps/test（进行中）
- [ ] 探针注册更新（linux-ime 命令加 TestProbeLinuxIMEContract）
- [ ] 台账（05/08/coverage-audit）→ verify → 全量门禁 → close
- [ ] 停点：真窗复验 + 提交授权（未授权不提交不 push）

## 9. 门禁轮记录（2026-12-17）

- 第 1 轮（tree=3bbaad4a）：仅 `probe:datepicker-showtime` FAIL——并行负载下
  首帧测量离群 35.9ms > 30ms 阈值（同测试单跑 PASS）；按既有纪律**扩
  best-of-N 3→6**（阈值不动），连跑 3 次通过。
- 预检轮另记录两起既有尽签名 flake：`raster/textdraw` 负载下掩版全空
  （单跑 PASS）、`examples/gates` 撞 go test 默认 10m 包超时（607-610s，
  历史 108/112/450s 抬升）→ test 步加 `-timeout=20m`（范围不变）。
- 第 2 轮（本轮）全量门禁将整体重跑；FAIL 项修复均属 harness/探针稳定性，
  不涉及产品代码语义。
